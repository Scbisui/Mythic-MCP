//go:build integration && e2e
// +build integration,e2e

package integration

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/nbaertsch/Mythic-MCP/pkg/server"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
	"github.com/stretchr/testify/require"
)

// Global request ID counter
var requestCounter int64

// MCPTestSetup provides E2E test infrastructure
type MCPTestSetup struct {
	T      *testing.T
	Ctx    context.Context
	Cancel context.CancelFunc

	// MCP server components
	MCPServer    *server.Server
	MCPTransport *testTransport

	// Mythic SDK client (for verification)
	MythicClient *mythic.Client

	// Authentication details resolved from the authenticated identity (whoami).
	AuthMode              string // "token_only" or "password"
	AuthenticatedUsername string
	OperationID           int
	OperationName         string

	// Cleanup functions
	cleanupFuncs []func()
}

const (
	e2eAuthModeTokenOnly = "token_only"
	e2eAuthModePassword  = "password"
)

// testTransport is an in-memory transport for testing (MCP SDK v1.2.0 compatible)
type testTransport struct {
	conn *testConnection
}

// testConnection implements mcp.Connection for testing
type testConnection struct {
	serverToClient chan jsonrpc.Message
	clientToServer chan jsonrpc.Message
	closed         bool
}

// newTestTransport creates a new test transport
func newTestTransport() *testTransport {
	return &testTransport{
		conn: &testConnection{
			serverToClient: make(chan jsonrpc.Message, 10),
			clientToServer: make(chan jsonrpc.Message, 10),
		},
	}
}

// Connect implements mcp.Transport interface (v1.2.0)
func (t *testTransport) Connect(ctx context.Context) (mcp.Connection, error) {
	return t.conn, nil
}

// Read implements mcp.Connection interface
func (c *testConnection) Read(ctx context.Context) (jsonrpc.Message, error) {
	if c.closed {
		return nil, fmt.Errorf("connection closed")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case msg, ok := <-c.clientToServer:
		if !ok {
			return nil, fmt.Errorf("connection closed")
		}
		return msg, nil
	}
}

// Write implements mcp.Connection interface
func (c *testConnection) Write(ctx context.Context, msg jsonrpc.Message) error {
	if c.closed {
		return fmt.Errorf("connection closed")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case c.serverToClient <- msg:
		return nil
	}
}

// Close implements mcp.Connection interface
func (c *testConnection) Close() error {
	if !c.closed {
		c.closed = true
		close(c.serverToClient)
		close(c.clientToServer)
	}
	return nil
}

// SessionID implements mcp.Connection interface
func (c *testConnection) SessionID() string {
	return "test-session"
}

// Helper methods for testing

// SendMessage sends a message from client to server (for testing)
func (t *testTransport) SendMessage(msg jsonrpc.Message) {
	t.conn.clientToServer <- msg
}

// ReceiveMessage receives a message from server to client (for testing)
func (t *testTransport) ReceiveMessage() (jsonrpc.Message, bool) {
	msg, ok := <-t.conn.serverToClient
	return msg, ok
}

// Close closes the transport
func (t *testTransport) Close() error {
	return t.conn.Close()
}

var (
	sharedE2ESetupMu sync.Mutex
	sharedE2ESetup   *MCPTestSetup
)

// SetupSharedE2ETest returns a process-wide MCP session shared by E2E tests
// that do not mutate authentication state. It avoids a password-mode Login per
// test while preserving isolated sessions for auth/login/logout/refresh tests.
// Tests using this helper must not call mythic_login, mythic_logout, or
// mythic_refresh_token and must not run in parallel.
func SetupSharedE2ETest(t *testing.T) *MCPTestSetup {
	t.Helper()

	sharedE2ESetupMu.Lock()
	defer sharedE2ESetupMu.Unlock()
	if sharedE2ESetup == nil {
		sharedE2ESetup = setupE2ETest(t, false)
	}
	return sharedE2ESetup
}

func cleanupSharedE2ESetup() {
	sharedE2ESetupMu.Lock()
	defer sharedE2ESetupMu.Unlock()
	if sharedE2ESetup != nil {
		sharedE2ESetup.Cleanup()
		sharedE2ESetup = nil
	}
}

// SetupE2ETest creates an isolated complete E2E test environment.
//
// Authentication mode is selected by environment:
//   - MYTHIC_API_TOKEN set (trimmed, non-empty): token-only mode; no
//     MYTHIC_USERNAME/MYTHIC_PASSWORD is required and no password login is
//     performed. The token is validated via whoami (GetMe).
//   - otherwise: username/password mode using MYTHIC_USERNAME (default
//     mythic_admin) and MYTHIC_PASSWORD, authenticated via SDK Login.
//
// In both modes SetupE2ETest validates the authenticated identity and resolves
// its current operation via whoami as the test fixture operation. Tests never
// switch operations and ignore rows from other accessible operations; the MCP
// server does not enforce or filter operations locally.
func SetupE2ETest(t *testing.T) *MCPTestSetup {
	t.Helper()
	return setupE2ETest(t, true)
}

func setupE2ETest(t *testing.T, registerCleanup bool) *MCPTestSetup {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())

	// Get Mythic connection settings from environment.
	mythicURL := getEnvOrDefault("MYTHIC_URL", "https://127.0.0.1:7443")
	apiToken := strings.TrimSpace(os.Getenv("MYTHIC_API_TOKEN"))

	var (
		cfg          *config.Config
		mythicClient *mythic.Client
		authMode     string
		identity     string
		err          error
	)

	if apiToken != "" {
		authMode = e2eAuthModeTokenOnly
		identity = "API token identity"

		cfg = &config.Config{
			MythicURL:     mythicURL,
			APIToken:      apiToken,
			SSL:           true,
			SkipTLSVerify: true,
			LogLevel:      "error", // Quiet during tests
			Timeout:       30 * time.Second,
		}

		// Create Mythic SDK client for verification. An API-token client is
		// authenticated at construction time; EnsureAuthenticated is a no-op
		// and the GetMe/whoami call below validates the token against Mythic.
		mythicClient, err = mythic.NewClient(&mythic.Config{
			ServerURL:     cfg.MythicURL,
			APIToken:      apiToken,
			SSL:           cfg.SSL,
			SkipTLSVerify: cfg.SkipTLSVerify,
			Timeout:       cfg.Timeout,
		})
		require.NoError(t, err, "Failed to create Mythic client")
		require.True(t, mythicClient.IsAuthenticated(), "API token client should start authenticated")
		require.NoError(t, mythicClient.EnsureAuthenticated(ctx), "Failed to initialize API token authentication")
	} else {
		authMode = e2eAuthModePassword
		mythicUsername := getEnvOrDefault("MYTHIC_USERNAME", "mythic_admin")
		mythicPassword := os.Getenv("MYTHIC_PASSWORD")
		identity = mythicUsername

		// E2E tests in password mode require real Mythic credentials.
		require.NotEmpty(t, mythicPassword,
			"MYTHIC_PASSWORD not set - E2E tests require MYTHIC_API_TOKEN or username/password credentials for a running Mythic instance")

		cfg = &config.Config{
			MythicURL:     mythicURL,
			Username:      mythicUsername,
			Password:      mythicPassword,
			SSL:           true,
			SkipTLSVerify: true,
			LogLevel:      "error", // Quiet during tests
			Timeout:       30 * time.Second,
		}

		// Create Mythic SDK client for verification
		mythicClient, err = mythic.NewClient(&mythic.Config{
			ServerURL:     cfg.MythicURL,
			Username:      cfg.Username,
			Password:      cfg.Password,
			SSL:           cfg.SSL,
			SkipTLSVerify: cfg.SkipTLSVerify,
			Timeout:       cfg.Timeout,
		})
		require.NoError(t, err, "Failed to create Mythic client")

		// Authenticate Mythic client for verification
		err = mythicClient.Login(ctx)
		require.NoError(t, err, "Failed to authenticate with Mythic")
	}

	// Resolve the authenticated identity's current operation as the test
	// fixture operation. Tests never switch operations; Mythic permissions and
	// token binding govern operation access.
	me, err := mythicClient.GetMe(ctx)
	require.NoError(t, err, "Failed to query current Mythic user/operation")
	require.NotNil(t, me.CurrentOperation,
		"Current Mythic operation is not set for %s; select an operation before running E2E tests",
		identity)
	require.NotZero(t, me.CurrentOperation.ID,
		"Current Mythic operation for %s must have a positive ID", identity)

	setup := newMCPTestSetupWithCleanup(t, ctx, cancel, cfg, registerCleanup)
	setup.MythicClient = mythicClient
	setup.AuthMode = authMode
	setup.AuthenticatedUsername = me.Username
	setup.OperationID = me.CurrentOperation.ID
	setup.OperationName = me.CurrentOperation.Name

	// Non-secret evidence line so logs clearly show which auth mode was used.
	t.Logf("E2E auth_mode=%s operation_id=%d operation=%s username=%s",
		setup.AuthMode, setup.OperationID, setup.OperationName, setup.AuthenticatedUsername)
	return setup
}

// SetupTokenOnlyMCPServer starts an MCP test server configured with only an
// API token (no username/password). The current operation is resolved by the
// tools/server from the authenticated token identity.
func SetupTokenOnlyMCPServer(t *testing.T, token string) *MCPTestSetup {
	t.Helper()
	require.NotEmpty(t, token, "API token is required")

	mythicURL := getEnvOrDefault("MYTHIC_URL", "https://127.0.0.1:7443")
	cfg := &config.Config{
		MythicURL:     mythicURL,
		APIToken:      token,
		SSL:           true,
		SkipTLSVerify: true,
		LogLevel:      "error",
		Timeout:       30 * time.Second,
	}
	ctx, cancel := context.WithCancel(context.Background())
	return newMCPTestSetup(t, ctx, cancel, cfg)
}

func newMCPTestSetup(t *testing.T, ctx context.Context, cancel context.CancelFunc, cfg *config.Config) *MCPTestSetup {
	t.Helper()
	return newMCPTestSetupWithCleanup(t, ctx, cancel, cfg, true)
}

func newMCPTestSetupWithCleanup(t *testing.T, ctx context.Context, cancel context.CancelFunc, cfg *config.Config, registerCleanup bool) *MCPTestSetup {
	t.Helper()

	// Create MCP server
	mcpServer, err := server.NewServer(cfg)
	require.NoError(t, err, "Failed to create MCP server")

	// Create test transport
	transport := newTestTransport()

	// Start MCP server in background
	go func() {
		_ = mcpServer.Run(ctx, transport)
	}()

	// Wait a moment for server to initialize
	time.Sleep(100 * time.Millisecond)

	setup := &MCPTestSetup{
		T:            t,
		Ctx:          ctx,
		Cancel:       cancel,
		MCPServer:    mcpServer,
		MCPTransport: transport,
		cleanupFuncs: []func(){},
	}
	if strings.TrimSpace(cfg.APIToken) != "" {
		setup.AuthMode = e2eAuthModeTokenOnly
	} else {
		setup.AuthMode = e2eAuthModePassword
	}

	// Register cleanup for isolated sessions; shared sessions are cleaned up
	// by TestMain after the full package run.
	if registerCleanup {
		t.Cleanup(setup.Cleanup)
	}

	// Perform MCP initialization handshake
	if err := setup.initializeMCPSession(); err != nil {
		require.NoError(t, err, "Failed to initialize MCP session")
	}

	return setup
}

func e2eStrictMode() bool {
	return os.Getenv("E2E_STRICT") == "1"
}

// e2eTokenMode reports whether E2E tests should run in API-token-only mode.
func e2eTokenMode() bool {
	return strings.TrimSpace(os.Getenv("MYTHIC_API_TOKEN")) != ""
}

// e2eUsername returns the configured Mythic username using the same default
// as SetupE2ETest so auth tests and setup agree on the account identity.
// This is used by password-mode tests; token mode should compare against
// setup.AuthenticatedUsername from the authenticated token identity instead.
func e2eUsername() string {
	return getEnvOrDefault("MYTHIC_USERNAME", "mythic_admin")
}

// requireItemsWithOperationID verifies every returned map row exposes a
// positive operation_id and records operation_id metadata. Unfiltered list
// tools may return rows from multiple operations the session can access, so
// this helper does not require every row to match the test operation.
func requireItemsWithOperationID(t *testing.T, tool string, items []interface{}, operationID int, context string) {
	t.Helper()
	mapRows := 0
	matching := 0
	for i, raw := range items {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		mapRows++
		opVal, present := m["operation_id"]
		require.Truef(t, present, "%s: %s row %d is missing operation_id", tool, context, i)
		rowOperationID := mapInt(m, "operation_id")
		require.NotZerof(t, rowOperationID, "%s: %s row %d has an invalid operation_id: %v", tool, context, i, opVal)
		if rowOperationID == operationID {
			matching++
		}
	}
	logEvidence(t, tool, "operation_context", context,
		"rows_checked", mapRows,
		"matching_operation_rows", matching,
		"session_operation_id", operationID)
}

// requireRowsWithOperationID is the list-response counterpart to
// requireItemsWithOperationID.
func requireRowsWithOperationID(t *testing.T, tool string, items []interface{}, operationID int, context string) bool {
	t.Helper()
	requireItemsWithOperationID(t, tool, items, operationID, context)
	return true
}

// requireItemsInOperation asserts every returned map row exposes the expected
// operation_id. Use for operation-scoped calls (explicit operation_id, or
// lookups scoped by a callback/task/host belonging to the test operation).
func requireItemsInOperation(t *testing.T, tool string, items []interface{}, operationID int, context string) {
	t.Helper()
	require.NotZero(t, operationID, "%s: test operation ID must be known", tool)
	mapRows := 0
	for i, raw := range items {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		mapRows++
		opVal, present := m["operation_id"]
		require.Truef(t, present, "%s: %s row %d is missing operation_id", tool, context, i)
		require.Equalf(t, operationID, mapInt(m, "operation_id"),
			"%s: %s row %d operation_id=%v must equal test operation %d", tool, context, i, opVal, operationID)
	}
	if len(items) > 0 {
		require.NotZero(t, mapRows, "%s: %s returned no map rows", tool, context)
	}
	logEvidence(t, tool, "scoping_context", context,
		"scoping_checked_rows", mapRows,
		"scoping_operation_id", operationID)
}

// requireRowsInOperation is the list-response counterpart to
// requireItemsInOperation.
func requireRowsInOperation(t *testing.T, tool string, items []interface{}, operationID int, context string) bool {
	t.Helper()
	requireItemsInOperation(t, tool, items, operationID, context)
	return true
}

// firstItemForOperation returns the first returned row whose operation_id
// matches the test operation, or nil when no such row is present.
func firstItemForOperation(items []interface{}, operationID int) map[string]interface{} {
	for _, raw := range items {
		m, ok := raw.(map[string]interface{})
		if ok && mapInt(m, "operation_id") == operationID {
			return m
		}
	}
	return nil
}

// requireCallbackInOperation asserts a selected callback belongs to the test
// operation before using it for narrower test actions. This keeps test actions
// inside the configured test operation; it does not assert server behavior.
func requireCallbackInOperation(t *testing.T, cb *types.Callback, operationID int) {
	t.Helper()
	require.NotNil(t, cb)
	require.Equal(t, operationID, cb.OperationID,
		"callback %d must belong to test operation %d", cb.DisplayID, operationID)
}

var keylogLimitationReasons = []string{
	"keylog_requires_root",
	"keylog_command_not_loaded",
	"loaded_commands_error",
}

var screenshotLimitationReasons = []string{
	"screenshot_command_not_loaded",
	"loaded_commands_error",
}

// requireKeylogCapabilityLimitation ensures an empty keylog result is explained
// by a recognized capability limitation. When keylog capability is available
// the test must assert real data instead; strict mode treats available
// capability with no rows as a failure while non-strict logs it explicitly.
func requireKeylogCapabilityLimitation(t *testing.T, capability string, available bool) {
	t.Helper()
	if available {
		if e2eStrictMode() {
			t.Fatalf("keylog capability is available (%s) but no keylog rows were returned", capability)
		}
		return
	}
	require.Contains(t, keylogLimitationReasons, capability,
		"empty keylog result must report a recognized capability limitation")
}

// requireScreenshotCapabilityLimitation is the screenshot counterpart to
// requireKeylogCapabilityLimitation.
func requireScreenshotCapabilityLimitation(t *testing.T, capability string, available bool) {
	t.Helper()
	if available {
		if e2eStrictMode() {
			t.Fatalf("screenshot capability is available (%s) but no screenshot rows were returned", capability)
		}
		return
	}
	require.Contains(t, screenshotLimitationReasons, capability,
		"empty screenshot result must report a recognized capability limitation")
}

// e2eSeedMarker matches tools/e2e_seed_real_callback so tests can prefer the
// reusable callbacks/payloads created by the seed tool.
const e2eSeedMarker = "E2E seed payload"

var (
	evidenceBearerRe = regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9._~+/=-]+`)
	evidenceTokenRe  = regexp.MustCompile(`\bmtk_[A-Za-z0-9._~+/=-]+`)
)

// sanitizeEvidenceText makes an arbitrary string safe to print in EVIDENCE
// output: single line, no environment secrets/tokens, bounded length.
func sanitizeEvidenceText(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	for _, envKey := range []string{"MYTHIC_PASSWORD", "MYTHIC_API_TOKEN"} {
		if secret := os.Getenv(envKey); secret != "" {
			s = strings.ReplaceAll(s, secret, "[REDACTED]")
		}
	}
	s = evidenceBearerRe.ReplaceAllString(s, "Bearer [REDACTED]")
	s = evidenceTokenRe.ReplaceAllString(s, "[REDACTED_TOKEN]")
	const maxLen = 260
	if len(s) > maxLen {
		s = s[:maxLen-3] + "..."
	}
	return s
}

func formatEvidenceValue(v interface{}) string {
	switch val := v.(type) {
	case nil:
		return "null"
	case string:
		return strconv.Quote(sanitizeEvidenceText(val))
	case bool, int, int64, float64, float32:
		return fmt.Sprint(val)
	default:
		data, err := json.Marshal(redactSensitiveData(val))
		if err != nil {
			return strconv.Quote(sanitizeEvidenceText(fmt.Sprint(val)))
		}
		return sanitizeEvidenceText(string(data))
	}
}

// logEvidence prints one grep-friendly EVIDENCE line for the current test:
//
//	EVIDENCE test=TestE2E_X tool=mythic_x key=value ...
//
// Keys are supplied as alternating key/value arguments. Sensitive keys are
// masked with the same rules used for debug output, and candidate secret
// values are scrubbed defensively.
func logEvidence(t *testing.T, tool string, fields ...any) {
	t.Helper()
	var b strings.Builder
	b.WriteString("EVIDENCE test=")
	b.WriteString(t.Name())
	if tool != "" {
		b.WriteString(" tool=")
		b.WriteString(tool)
	}
	for i := 0; i+1 < len(fields); i += 2 {
		key := fmt.Sprint(fields[i])
		value := fields[i+1]
		if isSensitiveKey(key) {
			value = "[REDACTED]"
		}
		b.WriteByte(' ')
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(formatEvidenceValue(value))
	}
	t.Log(b.String())
}

// classifyMCPError maps an error message into a coarse error class so error
// handling tests can assert the expected failure mode as well as log it.
func classifyMCPError(err error) string {
	if err == nil {
		return "none"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "permission denied") || strings.Contains(msg, "missing_scope") ||
		strings.Contains(msg, "insufficient_scope") || strings.Contains(msg, "does not have the required scope"):
		return "permission_denied"
	case strings.Contains(msg, "api token authentication is configured"):
		return "auth_mode"
	case strings.Contains(msg, "not found") || strings.Contains(msg, "http 404") || strings.Contains(msg, "status 404"):
		return "not_found"
	case strings.Contains(msg, "invalid input") || strings.Contains(msg, "invalid params") ||
		strings.Contains(msg, "missing properties") || strings.Contains(msg, "unexpected additional properties") ||
		strings.Contains(msg, "unsupported") || strings.Contains(msg, "is required") ||
		strings.Contains(msg, "must be") || strings.Contains(msg, "base64"):
		return "validation"
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "timed out"):
		return "timeout"
	case strings.Contains(msg, "task failed"):
		return "task_failed"
	case strings.Contains(msg, "authentication failed") || strings.Contains(msg, "invalid credentials"):
		return "auth"
	case strings.Contains(msg, "not authenticated"):
		return "not_authenticated"
	case strings.Contains(msg, "operation failed"):
		return "operation_failed"
	default:
		return "error"
	}
}

// requireToolError asserts that a tool call failed, logs the sanitized error
// text and class, and optionally asserts the expected class.
func requireToolError(t *testing.T, tool string, err error, wantClass string) {
	t.Helper()
	require.Error(t, err, "%s should fail", tool)
	class := classifyMCPError(err)
	logEvidence(t, tool, "error_class", class, "error", err.Error())
	if wantClass != "" {
		require.Equal(t, wantClass, class, "%s returned unexpected error class: %v", tool, err)
	}
}

// assertToolError is the non-fatal variant used by legacy error tests that
// aggregate multiple assertions in one function.
func assertToolError(t *testing.T, tool string, err error, wantClass string) {
	t.Helper()
	assertErr := requireErrorNoFail(t, err)
	if !assertErr {
		logEvidence(t, tool, "error_class", "none", "error", "<nil>")
		return
	}
	class := classifyMCPError(err)
	logEvidence(t, tool, "error_class", class, "error", err.Error())
	if wantClass != "" {
		require.Equal(t, wantClass, class, "%s returned unexpected error class: %v", tool, err)
	}
}

func requireErrorNoFail(t *testing.T, err error) bool {
	t.Helper()
	if err == nil {
		t.Errorf("expected an error but call succeeded")
		return false
	}
	return true
}

// Map/list helpers operating on normalized CallMCPTool results.

func requireMetadataMap(t *testing.T, result map[string]interface{}, context string) map[string]interface{} {
	t.Helper()
	require.NotNil(t, result, "%s: nil result", context)
	meta, ok := result["metadata"].(map[string]interface{})
	require.Truef(t, ok, "%s: expected metadata object, got %T", context, result["metadata"])
	return meta
}

func requireContentList(t *testing.T, result map[string]interface{}, context string) []interface{} {
	t.Helper()
	require.NotNil(t, result, "%s: nil result", context)
	items, ok := result["content"].([]interface{})
	require.Truef(t, ok, "%s: expected content array, got %T", context, result["content"])
	return items
}

func mapGet(m map[string]interface{}, key string) interface{} {
	if m == nil {
		return nil
	}
	return m[key]
}

func mapString(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func mapInt(m map[string]interface{}, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return 0
}

func mapBool(m map[string]interface{}, key string) bool {
	if m == nil {
		return false
	}
	b, _ := m[key].(bool)
	return b
}

func mapSlice(m map[string]interface{}, key string) []interface{} {
	if m == nil {
		return nil
	}
	s, _ := m[key].([]interface{})
	return s
}

func itemMap(items []interface{}, index int) map[string]interface{} {
	if index < 0 || index >= len(items) {
		return nil
	}
	m, _ := items[index].(map[string]interface{})
	return m
}

func listContainsIntField(items []interface{}, key string, id int) bool {
	for _, item := range items {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if mapInt(m, key) == id {
			return true
		}
	}
	return false
}

func listContainsStringField(items []interface{}, key string, want string) bool {
	for _, item := range items {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if mapString(m, key) == want {
			return true
		}
	}
	return false
}

func responseTextPreview(result map[string]interface{}) string {
	if result == nil {
		return ""
	}
	if content, ok := result["mcp_content"].([]interface{}); ok && len(content) > 0 {
		if first, ok := content[0].(map[string]interface{}); ok {
			return mapString(first, "text")
		}
	}
	return ""
}

func decodeBase64Len(s string) int {
	cleaned := strings.ReplaceAll(strings.ReplaceAll(s, "\n", ""), "\r", "")
	data, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		return 0
	}
	return len(data)
}

// verifiedOperation returns the authenticated user's current operation as
// resolved from whoami; SetupE2ETest also resolves it as the test fixture
// operation. This is test-side selection metadata, not server enforcement.
func verifiedOperation(t *testing.T, setup *MCPTestSetup) (int, string) {
	t.Helper()
	me, err := setup.MythicClient.GetMe(setup.Ctx)
	require.NoError(t, err)
	if me.CurrentOperation == nil || me.CurrentOperation.ID <= 0 {
		if e2eStrictMode() {
			require.FailNow(t, "No current operation set")
		}
		return 0, ""
	}
	return me.CurrentOperation.ID, me.CurrentOperation.Name
}

func requireCurrentOperationIDOrReturn(t *testing.T, setup *MCPTestSetup) (int, bool) {
	me, err := setup.MythicClient.GetMe(setup.Ctx)
	require.NoError(t, err)
	if me.CurrentOperation == nil {
		if e2eStrictMode() {
			require.FailNow(t, "No current operation set")
		}
		logEvidence(t, "", "operation_set", false, "behavior", "negative_path")
		return 0, false
	}
	return me.CurrentOperation.ID, true
}

func callbackHasSeedMarker(cb *types.Callback) bool {
	if cb == nil {
		return false
	}
	if strings.Contains(cb.Description, e2eSeedMarker) {
		return true
	}
	if cb.Payload != nil && strings.Contains(cb.Payload.Description, e2eSeedMarker) {
		return true
	}
	return false
}

// sortCallbacksForTest filters raw SDK callbacks to the test operation and
// orders them deterministically: seeded callbacks first, then active, then
// newest display ID first. Rows from other operations that Mythic may return
// are ignored so tests never act outside the configured test operation.
func sortCallbacksForTest(t *testing.T, callbacks []*types.Callback, operationID int) []*types.Callback {
	t.Helper()
	require.NotZero(t, operationID, "test operation ID must be known before selecting callbacks")
	filtered := make([]*types.Callback, 0, len(callbacks))
	for _, cb := range callbacks {
		if cb == nil || cb.OperationID != operationID {
			continue
		}
		filtered = append(filtered, cb)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		mi, mj := callbackHasSeedMarker(filtered[i]), callbackHasSeedMarker(filtered[j])
		if mi != mj {
			return mi
		}
		if filtered[i].Active != filtered[j].Active {
			return filtered[i].Active
		}
		return filtered[i].DisplayID > filtered[j].DisplayID
	})
	return filtered
}

func requireCallbacksOrReturn(t *testing.T, setup *MCPTestSetup, min int) ([]*types.Callback, bool) {
	cbs, err := setup.MythicClient.GetAllCallbacks(setup.Ctx)
	require.NoError(t, err)
	opID, _ := verifiedOperation(t, setup)
	cbs = sortCallbacksForTest(t, cbs, opID)
	if len(cbs) < min {
		if e2eStrictMode() {
			require.FailNow(t, "Not enough callbacks", "need=%d have=%d", min, len(cbs))
		}
		logEvidence(t, "select_callbacks", "need", min, "have", len(cbs), "behavior", "negative_path")
		return nil, false
	}
	return cbs, true
}

func requireActiveCallbacksOrReturn(t *testing.T, setup *MCPTestSetup, min int) ([]*types.Callback, bool) {
	cbs, err := setup.MythicClient.GetAllActiveCallbacks(setup.Ctx)
	require.NoError(t, err)
	opID, _ := verifiedOperation(t, setup)
	cbs = sortCallbacksForTest(t, cbs, opID)
	if len(cbs) < min {
		if e2eStrictMode() {
			require.FailNow(t, "Not enough active callbacks", "need=%d have=%d", min, len(cbs))
		}
		logEvidence(t, "select_active_callbacks", "need", min, "have", len(cbs), "behavior", "negative_path")
		return nil, false
	}
	return cbs, true
}

// requireSeededPayloadOrReturn selects a reusable successful payload in the
// test operation, preferring the seed payload marker. Rows from other
// operations that Mythic may return are ignored so tests never act outside
// the configured test operation.
func requireSeededPayloadOrReturn(t *testing.T, setup *MCPTestSetup) (*types.Payload, bool) {
	t.Helper()
	opID, _ := verifiedOperation(t, setup)
	require.NotZero(t, opID, "test operation ID must be known before selecting payloads")
	payloads, err := setup.MythicClient.GetPayloads(setup.Ctx)
	require.NoError(t, err)

	candidates := make([]*types.Payload, 0, len(payloads))
	for _, p := range payloads {
		if p == nil || p.OperationID != opID {
			continue
		}
		if p.Deleted {
			continue
		}
		candidates = append(candidates, p)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		mi := strings.Contains(candidates[i].Description, e2eSeedMarker)
		mj := strings.Contains(candidates[j].Description, e2eSeedMarker)
		if mi != mj {
			return mi
		}
		si := candidates[i].BuildPhase == "success"
		sj := candidates[j].BuildPhase == "success"
		if si != sj {
			return si
		}
		return candidates[i].ID > candidates[j].ID
	})
	if len(candidates) == 0 {
		if e2eStrictMode() {
			require.FailNow(t, "No payloads available in operation")
		}
		logEvidence(t, "select_payload", "count", 0, "behavior", "negative_path")
		return nil, false
	}
	return candidates[0], true
}

// selectSeededCallback returns the deterministic preferred active callback.
func selectSeededCallback(t *testing.T, setup *MCPTestSetup) *types.Callback {
	t.Helper()
	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok || len(cbs) == 0 {
		return nil
	}
	return cbs[0]
}

// selectCallbackWithProcesses returns an active callback that already has
// process records, falling back to the preferred active callback.
func selectCallbackWithProcesses(t *testing.T, setup *MCPTestSetup) (*types.Callback, int) {
	t.Helper()
	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok || len(cbs) == 0 {
		return nil, 0
	}
	for _, cb := range cbs {
		procs, err := setup.MythicClient.GetProcessesByCallback(setup.Ctx, cb.ID)
		if err == nil && len(procs) > 0 {
			return cb, len(procs)
		}
	}
	return cbs[0], 0
}

// ensureTaskOnCallback returns an existing task or issues a cheap `ps` task on
// the callback and waits for it to complete.
func ensureTaskOnCallback(t *testing.T, setup *MCPTestSetup, cb *types.Callback) *mythic.Task {
	t.Helper()
	tasks, err := setup.MythicClient.GetTasksForCallback(setup.Ctx, cb.DisplayID, 10)
	require.NoError(t, err)
	if len(tasks) > 0 {
		return preferTask(tasks)
	}
	res, err := setup.CallMCPTool("mythic_issue_task", map[string]interface{}{
		"callback_id": cb.DisplayID,
		"command":     "ps",
		"params":      "",
	})
	require.NoError(t, err)
	meta := requireMetadataMap(t, res, "issue_task")
	taskID := mapInt(meta, "display_id")
	require.NotZero(t, taskID, "issued task should have a display_id")
	_, err = setup.CallMCPTool("mythic_wait_for_task", map[string]interface{}{
		"task_id": taskID,
		"timeout": 60,
	})
	require.NoError(t, err)
	task, err := setup.MythicClient.GetTask(setup.Ctx, taskID)
	require.NoError(t, err)
	return task
}

func preferTask(tasks []*mythic.Task) *mythic.Task {
	for _, task := range tasks {
		if task != nil && task.ResponseCount > 0 && (task.Completed || task.Status == "success") {
			return task
		}
	}
	for _, task := range tasks {
		if task != nil && (task.Completed || task.Status == "success") {
			return task
		}
	}
	return tasks[0]
}

// selectCallbackWithTasks returns an active callback and a completed task on it.
func selectCallbackWithTasks(t *testing.T, setup *MCPTestSetup) (*types.Callback, *mythic.Task) {
	t.Helper()
	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok || len(cbs) == 0 {
		return nil, nil
	}
	for _, cb := range cbs {
		tasks, err := setup.MythicClient.GetTasksForCallback(setup.Ctx, cb.DisplayID, 20)
		if err == nil && len(tasks) > 0 {
			return cb, preferTask(tasks)
		}
	}
	cb := cbs[0]
	return cb, ensureTaskOnCallback(t, setup, cb)
}

// selectCallbackWithResponses returns an active callback and a task that has
// response output (issuing ps if necessary).
func selectCallbackWithResponses(t *testing.T, setup *MCPTestSetup) (*types.Callback, *mythic.Task) {
	t.Helper()
	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok || len(cbs) == 0 {
		return nil, nil
	}
	for _, cb := range cbs {
		tasks, err := setup.MythicClient.GetTasksForCallback(setup.Ctx, cb.DisplayID, 20)
		if err != nil {
			continue
		}
		for _, task := range tasks {
			if task != nil && task.ResponseCount > 0 {
				return cb, task
			}
		}
	}
	cb := cbs[0]
	return cb, ensureTaskOnCallback(t, setup, cb)
}

// selectCallbackWithScreenshots returns the first active callback that has a
// screenshot, otherwise the preferred active callback and false.
func selectCallbackWithScreenshots(t *testing.T, setup *MCPTestSetup) (*types.Callback, bool) {
	t.Helper()
	cbs, ok := requireActiveCallbacksOrReturn(t, setup, 1)
	if !ok || len(cbs) == 0 {
		return nil, false
	}
	for _, cb := range cbs {
		screens, err := setup.MythicClient.GetScreenshots(setup.Ctx, cb.ID, 10)
		if err == nil && len(screens) > 0 {
			return cb, true
		}
	}
	return cbs[0], false
}

// screenshotCapability reports whether the callback currently has a screenshot
// command loaded, returning an explicit capability reason otherwise.
func screenshotCapability(t *testing.T, setup *MCPTestSetup, cb *types.Callback) (string, bool) {
	t.Helper()
	loaded, err := setup.MythicClient.GetLoadedCommands(setup.Ctx, cb.ID)
	if err != nil {
		return "loaded_commands_error", false
	}
	for _, lc := range loaded {
		if lc == nil || lc.Command == nil {
			continue
		}
		name := strings.ToLower(lc.Command.Cmd)
		if name == "screencapture" || name == "screenshot" {
			return "command_loaded:" + name, true
		}
	}
	return "screenshot_command_not_loaded", false
}

// keylogCapability reports whether keylogging can plausibly succeed for the
// callback (command loaded and running as root on Linux).
func keylogCapability(t *testing.T, setup *MCPTestSetup, cb *types.Callback) (string, bool) {
	t.Helper()
	loaded, err := setup.MythicClient.GetLoadedCommands(setup.Ctx, cb.ID)
	if err != nil {
		return "loaded_commands_error", false
	}
	found := false
	for _, lc := range loaded {
		if lc != nil && lc.Command != nil && strings.EqualFold(lc.Command.Cmd, "keylog") {
			found = true
			break
		}
	}
	if !found {
		return "keylog_command_not_loaded", false
	}
	if strings.Contains(strings.ToLower(cb.OS), "linux") && cb.User != "root" {
		return "keylog_requires_root", false
	}
	return "keylog_command_loaded", true
}

// Cleanup runs all registered cleanup functions
func (s *MCPTestSetup) Cleanup() {
	// Cancel context
	if s.Cancel != nil {
		s.Cancel()
	}

	// Run cleanup functions in reverse order
	for i := len(s.cleanupFuncs) - 1; i >= 0; i-- {
		s.cleanupFuncs[i]()
	}

	// Close clients
	if s.MythicClient != nil {
		s.MythicClient.Close()
	}

	if s.MCPServer != nil {
		s.MCPServer.Close()
	}

	if s.MCPTransport != nil {
		s.MCPTransport.Close()
	}
}

// CallMCPTool executes an MCP tool and returns result
func (s *MCPTestSetup) CallMCPTool(toolName string, args map[string]interface{}) (map[string]interface{}, error) {
	// Create unique request ID using atomic counter
	requestID := atomic.AddInt64(&requestCounter, 1)

	// Create tool call request
	request := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      requestID,
		"method":  "tools/call",
		"params": map[string]interface{}{
			"name":      toolName,
			"arguments": args,
		},
	}

	requestData, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Decode to JSON-RPC message
	requestMsg, err := jsonrpc.DecodeMessage(requestData)
	if err != nil {
		return nil, fmt.Errorf("failed to decode request message: %w", err)
	}

	// Send request
	s.MCPTransport.SendMessage(requestMsg)

	// Expected ID is what we sent
	expectedID := requestID

	// Wait for response with matching ID (loop to skip notifications)
	timeout := time.After(120 * time.Second)
	for {
		select {
		case <-timeout:
			return nil, fmt.Errorf("timeout waiting for MCP response")
		default:
			responseMsg, ok := s.MCPTransport.ReceiveMessage()
			if !ok {
				return nil, fmt.Errorf("transport closed")
			}

			// Check message type - skip requests (notifications)
			if req, isRequest := responseMsg.(*jsonrpc.Request); isRequest {
				if os.Getenv("E2E_DEBUG") == "1" {
					fmt.Printf("DEBUG: Skipping notification: %s\n", req.Method)
				}
				continue // Skip notifications, wait for actual response
			}

			// Must be a response at this point
			resp, isResponse := responseMsg.(*jsonrpc.Response)
			if !isResponse {
				if os.Getenv("E2E_DEBUG") == "1" {
					fmt.Printf("DEBUG: Unknown message type: %T\n", responseMsg)
				}
				continue
			}

			if os.Getenv("E2E_DEBUG") == "1" {
				fmt.Printf("DEBUG: Resp ID: %v (type %T), Expected ID: %d\\n", resp.ID.Raw(), resp.ID.Raw(), expectedID)
			}
			// Check if this response matches our request ID using ID.Raw()
			if !resp.ID.IsValid() {
				if os.Getenv("E2E_DEBUG") == "1" {
					fmt.Printf("DEBUG: Response has invalid/nil ID\n")
				}
				continue
			}

			responseID, ok := resp.ID.Raw().(int64)
			if !ok {
				// Try float64 (from JSON unmarshaling)
				if f, isFloat := resp.ID.Raw().(float64); isFloat {
					responseID = int64(f)
				} else {
					if os.Getenv("E2E_DEBUG") == "1" {
						fmt.Printf("DEBUG: Response ID is not int64: %T = %v\n", resp.ID.Raw(), resp.ID.Raw())
					}
					continue
				}
			}

			if responseID != expectedID {
				if os.Getenv("E2E_DEBUG") == "1" {
					fmt.Printf("DEBUG: Skipping response with mismatched ID: %v != %v\\n", responseID, expectedID)
				}
				continue // Not our response, keep waiting
			}

			// This is our response!
			if os.Getenv("E2E_DEBUG") == "1" {
				fmt.Printf("DEBUG: Found matching response for expected ID %d\\n", expectedID)
			}

			// Check for error in response
			if resp.Error != nil {
				return nil, fmt.Errorf("MCP error: %v", resp.Error)
			}

			// Extract result from Response
			if resp.Result == nil {
				// No result - return empty map
				return map[string]interface{}{}, nil
			}

			// Unmarshal the Result (json.RawMessage) into a map
			var result map[string]interface{}
			if err := json.Unmarshal(resp.Result, &result); err != nil {
				// Result is not a map - try to handle as raw value
				if os.Getenv("E2E_DEBUG") == "1" {
					fmt.Printf("DEBUG: Result is not a JSON object: %s\n", redactRawJSON(resp.Result))
				}
				return map[string]interface{}{"result": string(resp.Result)}, nil
			}

			// Extract structured content (domain objects) from MCP response
			// The MCP SDK puts the second return value in "structuredContent" field
			var normalizedResult = make(map[string]interface{})

			// Copy structuredContent as "metadata" and normalize "content" for test compatibility.
			// For list envelopes produced by wrapList ("items" + "count"), expose content
			// as the underlying items array because many tests expect []interface{}.
			if structuredContent, ok := result["structuredContent"]; ok {
				normalizedResult["metadata"] = structuredContent

				if scMap, isMap := structuredContent.(map[string]interface{}); isMap {
					if items, hasItems := scMap["items"]; hasItems {
						normalizedResult["content"] = items
					} else {
						normalizedResult["content"] = structuredContent
					}
				} else {
					normalizedResult["content"] = structuredContent
				}
			}

			// Also copy MCP Content array (text content) as mcp_content for reference
			if content, ok := result["content"]; ok {
				normalizedResult["mcp_content"] = content

				// If we don't have structured content, use content field
				if _, hasStructured := normalizedResult["content"]; !hasStructured {
					normalizedResult["content"] = content
				}
			}

			// Copy isError field
			if isError, ok := result["isError"]; ok {
				normalizedResult["isError"] = isError
			}

			// Copy _meta if present (for backward compatibility)
			if meta, ok := result["_meta"]; ok {
				normalizedResult["_meta"] = meta
			}

			// If normalized result is empty, return original result
			if len(normalizedResult) == 0 {
				if os.Getenv("E2E_DEBUG") == "1" {
					fmt.Printf("DEBUG: Normalized result is empty, returning original result\n\n")
				}
				return result, nil
			}

			// Surface MCP tool-level errors as Go errors so tests can assert on err.
			if isErrorRaw, ok := normalizedResult["isError"]; ok {
				if isError, ok := isErrorRaw.(bool); ok && isError {
					if content, ok := normalizedResult["content"].([]interface{}); ok && len(content) > 0 {
						if first, ok := content[0].(map[string]interface{}); ok {
							if text, ok := first["text"].(string); ok && text != "" {
								return nil, fmt.Errorf("%s", text)
							}
						}
					}

					if mcpContent, ok := normalizedResult["mcp_content"].([]interface{}); ok && len(mcpContent) > 0 {
						if first, ok := mcpContent[0].(map[string]interface{}); ok {
							if text, ok := first["text"].(string); ok && text != "" {
								return nil, fmt.Errorf("%s", text)
							}
						}
					}

					return nil, fmt.Errorf("MCP tool returned isError=true")
				}
				if isError, ok := isErrorRaw.(float64); ok && isError != 0 {
					return nil, fmt.Errorf("MCP tool returned isError=true")
				}
				if isError, ok := isErrorRaw.(string); ok && isError == "true" {
					return nil, fmt.Errorf("MCP tool returned isError=true")
				}
				if isError, ok := isErrorRaw.(string); ok && isError == "1" {
					return nil, fmt.Errorf("MCP tool returned isError=true")
				}
			}

			// Debug: Print normalized result (with sensitive fields redacted)
			if os.Getenv("E2E_DEBUG") == "1" {
				normalizedData := redactSensitiveJSON(normalizedResult)
				fmt.Printf("DEBUG: Normalized result for %s:\n%s\n", toolName, normalizedData)
				if content, ok := normalizedResult["content"]; ok {
					fmt.Printf("DEBUG: content field type: %T\n", content)
				}
				fmt.Printf("=================================================\n\n")
			}

			return normalizedResult, nil
		}
	}
}

// isSensitiveKey reports whether a JSON/map key holds a secret that must not
// be written to debug logs.
func isSensitiveKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	switch k {
	case "token_value", "tokenvalue", "access_token", "refresh_token",
		"password", "api_token", "secret", "authorization", "cookie",
		"credential", "credential_text", "credential_value":
		return true
	}
	if strings.Contains(k, "password") || strings.Contains(k, "secret") ||
		strings.Contains(k, "authorization") || strings.Contains(k, "cookie") {
		return true
	}
	return strings.HasSuffix(k, "_token") || k == "token"
}

// redactSensitiveData returns a deep copy of value with sensitive fields
// masked and secret values scrubbed from any embedded text (for example the
// human-readable mcp_content text produced by tool handlers). It never mutates
// the input.
func redactSensitiveData(value interface{}) interface{} {
	seen := map[string]bool{}
	collectSensitiveStrings(value, seen)
	secrets := make([]string, 0, len(seen))
	for s := range seen {
		secrets = append(secrets, s)
	}
	// Replace longer secrets first so overlapping values are fully masked.
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	return redactValueWithSecrets(value, secrets)
}

func collectSensitiveStrings(value interface{}, out map[string]bool) {
	switch v := value.(type) {
	case map[string]interface{}:
		for k, item := range v {
			if isSensitiveKey(k) {
				if s, ok := item.(string); ok && s != "" {
					out[s] = true
				}
				continue
			}
			collectSensitiveStrings(item, out)
		}
	case []interface{}:
		for _, item := range v {
			collectSensitiveStrings(item, out)
		}
	case map[string]string:
		for k, item := range v {
			if isSensitiveKey(k) && item != "" {
				out[item] = true
			}
		}
	}
}

func scrubSecrets(s string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" && strings.Contains(s, secret) {
			s = strings.ReplaceAll(s, secret, "[REDACTED]")
		}
	}
	return s
}

func redactValueWithSecrets(value interface{}, secrets []string) interface{} {
	switch v := value.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(v))
		for k, item := range v {
			if isSensitiveKey(k) {
				out[k] = "[REDACTED]"
			} else {
				out[k] = redactValueWithSecrets(item, secrets)
			}
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(v))
		for i, item := range v {
			out[i] = redactValueWithSecrets(item, secrets)
		}
		return out
	case map[string]string:
		out := make(map[string]string, len(v))
		for k, item := range v {
			if isSensitiveKey(k) {
				out[k] = "[REDACTED]"
			} else {
				out[k] = scrubSecrets(item, secrets)
			}
		}
		return out
	case string:
		return scrubSecrets(v, secrets)
	default:
		return value
	}
}

// redactSensitiveJSON marshals value after recursively redacting sensitive keys.
func redactSensitiveJSON(value interface{}) string {
	data, err := json.MarshalIndent(redactSensitiveData(value), "", "  ")
	if err != nil {
		return "[unable to marshal redacted result]"
	}
	return string(data)
}

// redactRawJSON redacts arbitrary raw JSON bytes before debug logging.
func redactRawJSON(raw []byte) string {
	var value interface{}
	if err := json.Unmarshal(raw, &value); err != nil {
		return fmt.Sprintf("<non-JSON result omitted, %d bytes>", len(raw))
	}
	data, err := json.Marshal(redactSensitiveData(value))
	if err != nil {
		return "[unable to marshal redacted result]"
	}
	return string(data)
}

// getEnvOrDefault returns environment variable or default value
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// chooseTestPayloadTypeAndOS picks an installed payload type that supports the
// http C2 profile and the test host OS (preferring Poseidon then Apollo).
func chooseTestPayloadTypeAndOS(t *testing.T, setup *MCPTestSetup) (string, string, *types.PayloadType) {
	t.Helper()
	payloadTypes, err := setup.MythicClient.GetPayloadTypes(setup.Ctx)
	require.NoError(t, err)

	available := map[string]*types.PayloadType{}
	for _, pt := range payloadTypes {
		if pt == nil || pt.Deleted || pt.Name == "" {
			continue
		}
		available[strings.ToLower(pt.Name)] = pt
	}

	supported := map[string][]string{}
	const q = `query TestPayloadSupportedOS {
		payloadtype(where: {deleted: {_eq: false}}) {
			name
			supported_os
		}
	}`
	if res, qerr := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, q, nil); qerr == nil {
		if rows, ok := res["payloadtype"].([]interface{}); ok {
			for _, row := range rows {
				m, ok := row.(map[string]interface{})
				if !ok {
					continue
				}
				name, _ := m["name"].(string)
				if name == "" {
					continue
				}
				rawOS := m["supported_os"]
				var osList []string
				switch v := rawOS.(type) {
				case []interface{}:
					for _, item := range v {
						if s, ok := item.(string); ok {
							osList = append(osList, s)
						}
					}
				case string:
					_ = json.Unmarshal([]byte(v), &osList)
				}
				supported[strings.ToLower(name)] = osList
			}
		}
	}

	desiredOS := "Linux"
	for _, preferred := range []struct {
		name string
		os   string
	}{{"poseidon", "Linux"}, {"apollo", "Windows"}} {
		pt := available[preferred.name]
		if pt == nil {
			continue
		}
		supportsHTTP := false
		for _, c2 := range pt.SupportedC2Profiles {
			if strings.EqualFold(c2, "http") {
				supportsHTTP = true
				break
			}
		}
		if !supportsHTTP {
			continue
		}
		if osList := supported[preferred.name]; len(osList) > 0 && !containsFold(osList, preferred.os) {
			// Try another OS declared by the type if the preferred host OS is unavailable.
			if len(osList) > 0 {
				return preferred.name, osList[0], pt
			}
			continue
		}
		return preferred.name, preferred.os, pt
	}
	for name, pt := range available {
		supportsHTTP := false
		for _, c2 := range pt.SupportedC2Profiles {
			if strings.EqualFold(c2, "http") {
				supportsHTTP = true
				break
			}
		}
		if !supportsHTTP {
			continue
		}
		osName := desiredOS
		if osList := supported[name]; len(osList) > 0 {
			osName = osList[0]
		}
		return pt.Name, osName, pt
	}
	if e2eStrictMode() {
		require.FailNow(t, "no installed payload type supports the http C2 profile")
	}
	return "", "", nil
}

func containsFold(items []string, want string) bool {
	for _, item := range items {
		if strings.EqualFold(strings.TrimSpace(item), want) {
			return true
		}
	}
	return false
}

// buildParamsForPayloadType coerces stored build parameter defaults into the
// JSON types expected by Mythic's payload_create action.
func buildParamsForPayloadType(t *testing.T, setup *MCPTestSetup, payloadTypeID int) map[string]interface{} {
	t.Helper()
	params, err := setup.MythicClient.GetBuildParametersByPayloadType(setup.Ctx, payloadTypeID)
	require.NoError(t, err)
	values := make(map[string]interface{}, len(params))
	for _, p := range params {
		if p == nil {
			continue
		}
		if v, ok := testBuildParameterValue(p); ok {
			values[p.Name] = v
		}
	}
	return values
}

func testBuildParameterValue(p *types.BuildParameterType) (interface{}, bool) {
	paramType := strings.ToLower(strings.TrimSpace(p.ParameterType))
	if def := strings.TrimSpace(p.DefaultValue); def != "" {
		switch paramType {
		case "array", "choosemultiple", "filemultiple":
			var arr []interface{}
			if err := json.Unmarshal([]byte(def), &arr); err == nil {
				return arr, true
			}
			return nil, false
		case "typedarray":
			var arr [][]interface{}
			if err := json.Unmarshal([]byte(def), &arr); err == nil {
				return arr, true
			}
			return nil, false
		case "boolean":
			return strings.EqualFold(def, "true") || def == "1", true
		case "number":
			if n, err := strconv.Atoi(def); err == nil {
				return n, true
			}
			if f, err := strconv.ParseFloat(def, 64); err == nil {
				return f, true
			}
			return nil, false
		case "dictionary":
			var dict map[string]interface{}
			if err := json.Unmarshal([]byte(def), &dict); err == nil {
				return dict, true
			}
			return def, true
		default:
			return p.DefaultValue, true
		}
	}
	if !p.Required {
		return nil, false
	}
	switch {
	case paramType == "chooseone" || paramType == "chooseonecustom":
		if p.Choices != "" {
			var choices []string
			if err := json.Unmarshal([]byte(p.Choices), &choices); err == nil && len(choices) > 0 {
				return choices[0], true
			}
		}
		return nil, false
	case paramType == "boolean" || strings.Contains(strings.ToLower(p.Name), "debug"):
		return false, true
	case paramType == "number":
		return 0, true
	case strings.Contains(strings.ToLower(p.Name), "arch"):
		return "x64", true
	default:
		return nil, false
	}
}

func testPayloadCreateArgs(t *testing.T, setup *MCPTestSetup, description, filename string) (map[string]interface{}, string, string) {
	t.Helper()
	payloadTypeName, osName, pt := chooseTestPayloadTypeAndOS(t, setup)
	require.NotNil(t, pt, "a payload type supporting http is required")
	if !strings.Contains(filename, payloadTypeName) {
		filename = filename + "-" + payloadTypeName
	}
	args := map[string]interface{}{
		"payload_type":     pt.Name,
		"os":               osName,
		"selected_os":      osName,
		"filename":         filename,
		"description":      description,
		"c2_profiles":      []interface{}{map[string]interface{}{"name": "http", "parameters": map[string]interface{}{"callback_host": "http://127.0.0.1", "callback_port": 80}}},
		"build_parameters": buildParamsForPayloadType(t, setup, pt.ID),
	}
	return args, pt.Name, osName
}

// createTestPayloadWithCleanup creates a real payload through the MCP tool and
// registers deletion cleanup if the test leaves it behind.
func createTestPayloadWithCleanup(t *testing.T, setup *MCPTestSetup, description string) (string, map[string]interface{}) {
	t.Helper()
	args, _, _ := testPayloadCreateArgs(t, setup, description, "e2e-test-payload")
	res, err := setup.CallMCPTool("mythic_create_payload", args)
	require.NoError(t, err, "mythic_create_payload should build a valid payload")
	meta := requireMetadataMap(t, res, "mythic_create_payload")
	uuid := mapString(meta, "uuid")
	require.NotEmpty(t, uuid, "create_payload must return uuid")
	t.Cleanup(func() {
		p, gerr := setup.MythicClient.GetPayloadByUUID(setup.Ctx, uuid)
		if gerr == nil && p != nil && !p.Deleted {
			_ = setup.MythicClient.DeletePayload(setup.Ctx, uuid)
		}
	})
	return uuid, meta
}

func waitForPayloadSuccess(t *testing.T, setup *MCPTestSetup, uuid string, timeoutSec int) map[string]interface{} {
	t.Helper()
	res, err := setup.CallMCPTool("mythic_wait_for_payload", map[string]interface{}{
		"payload_uuid": uuid,
		"timeout":      timeoutSec,
	})
	require.NoError(t, err, "payload build should complete")
	meta := requireMetadataMap(t, res, "mythic_wait_for_payload")
	require.Equal(t, "success", mapString(meta, "build_phase"), "payload build_phase should be success")
	return meta
}

// artifactResolved reports whether a task artifact has been soft-deleted
// (resolved=true), which is Mythic's artifact delete semantic.
func artifactResolved(t *testing.T, setup *MCPTestSetup, artifactID int) bool {
	t.Helper()
	const q = `query ArtifactResolved($id: Int!) {
		taskartifact(where: {id: {_eq: $id}}) {
			id
			resolved
		}
	}`
	res, err := setup.MythicClient.ExecuteRawGraphQL(setup.Ctx, q, map[string]interface{}{"id": artifactID})
	require.NoError(t, err)
	rows, _ := res["taskartifact"].([]interface{})
	if len(rows) == 0 {
		return false
	}
	m, _ := rows[0].(map[string]interface{})
	resolved, _ := m["resolved"].(bool)
	return resolved
}

// Helper functions for parsing responses

// parseOperatorResult parses an operator from MCP response
func parseOperatorResult(response map[string]interface{}) *mythic.Operator {
	// This is a placeholder - actual implementation will parse the MCP result
	// For now, return nil
	return nil
}

// parseTokenResult parses a token from MCP response
func parseTokenResult(response map[string]interface{}) *APIToken {
	// Placeholder
	return nil
}

// APIToken represents an API token (simplified for tests)
type APIToken struct {
	ID    int
	Value string
}

// initializeMCPSession performs the MCP initialization handshake
func (s *MCPTestSetup) initializeMCPSession() error {
	// Send initialize request
	requestID := atomic.AddInt64(&requestCounter, 1)
	initRequest := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      requestID,
		"method":  "initialize",
		"params": map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]interface{}{},
			"clientInfo": map[string]interface{}{
				"name":    "E2ETestClient",
				"version": "1.0.0",
			},
		},
	}

	requestData, err := json.Marshal(initRequest)
	if err != nil {
		return fmt.Errorf("failed to marshal initialize request: %w", err)
	}

	requestMsg, err := jsonrpc.DecodeMessage(requestData)
	if err != nil {
		return fmt.Errorf("failed to decode initialize request: %w", err)
	}

	s.MCPTransport.SendMessage(requestMsg)

	// Wait for initialize response
	timeout := time.After(5 * time.Second)
	for {
		select {
		case <-timeout:
			return fmt.Errorf("timeout waiting for initialize response")
		default:
			responseMsg, ok := s.MCPTransport.ReceiveMessage()
			if !ok {
				return fmt.Errorf("transport closed during initialization")
			}

			// Skip notifications
			if req, isRequest := responseMsg.(*jsonrpc.Request); isRequest {
				if req.Method == "notifications/tools/list_changed" {
					continue
				}
			}

			// Check for response
			resp, isResponse := responseMsg.(*jsonrpc.Response)
			if !isResponse {
				continue
			}

			// Check if it's our initialize response
			if resp.ID.IsValid() {
				respID, ok := resp.ID.Raw().(int64)
				if !ok {
					if f, isFloat := resp.ID.Raw().(float64); isFloat {
						respID = int64(f)
					} else {
						continue
					}
				}

				if respID == requestID {
					// Got initialize response
					if resp.Error != nil {
						return fmt.Errorf("initialize failed: %v", resp.Error)
					}
					goto initializeDone
				}
			}
		}
	}

initializeDone:
	// Send initialized notification
	notificationRequest := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	}

	notifData, err := json.Marshal(notificationRequest)
	if err != nil {
		return fmt.Errorf("failed to marshal initialized notification: %w", err)
	}

	notifMsg, err := jsonrpc.DecodeMessage(notifData)
	if err != nil {
		return fmt.Errorf("failed to decode initialized notification: %w", err)
	}

	s.MCPTransport.SendMessage(notifMsg)

	// Wait a moment for notification to be processed
	time.Sleep(50 * time.Millisecond)

	return nil
}
