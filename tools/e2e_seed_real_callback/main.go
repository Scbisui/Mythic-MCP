package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic/types"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
}

const seedPayloadMarker = "E2E seed payload"

const (
	seedAuthModeTokenOnly = "token_only"
	seedAuthModePassword  = "password"
)

// seedAuthConfig contains the selected authentication mode and the SDK client
// configuration derived from MYTHIC_API_TOKEN or MYTHIC_USERNAME/MYTHIC_PASSWORD.
type seedAuthConfig struct {
	AuthMode          string
	ExpectedOperation string
	ClientConfig      *mythic.Config
}

func loadSeedAuthConfig() (*seedAuthConfig, error) {
	return buildSeedAuthConfig(
		envOrDefault("MYTHIC_URL", "https://127.0.0.1:7443"),
		envOrDefault("MYTHIC_USERNAME", "mythic_admin"),
		os.Getenv("MYTHIC_PASSWORD"),
		os.Getenv("MYTHIC_API_TOKEN"),
		os.Getenv("MYTHIC_EXPECTED_OPERATION"),
	)
}

// buildSeedAuthConfig selects token-only mode when apiToken is non-empty
// (trimmed) and otherwise password mode. It never logs or exposes secrets.
func buildSeedAuthConfig(mythicURL, mythicUsername, mythicPassword, apiToken, expectedOperation string) (*seedAuthConfig, error) {
	mythicURL = strings.TrimSpace(mythicURL)
	if mythicURL == "" {
		mythicURL = "https://127.0.0.1:7443"
	}
	expectedOperation = strings.TrimSpace(expectedOperation)
	apiToken = strings.TrimSpace(apiToken)

	if apiToken != "" {
		if expectedOperation == "" {
			return nil, fmt.Errorf("MYTHIC_EXPECTED_OPERATION is required (exact target operation name; refusing to auto-switch operations)")
		}
		return &seedAuthConfig{
			AuthMode:          seedAuthModeTokenOnly,
			ExpectedOperation: expectedOperation,
			ClientConfig: &mythic.Config{
				ServerURL:     mythicURL,
				APIToken:      apiToken,
				SSL:           true,
				SkipTLSVerify: true,
				Timeout:       30 * time.Second,
			},
		}, nil
	}

	if mythicPassword == "" {
		return nil, fmt.Errorf("MYTHIC_PASSWORD is required (or set MYTHIC_API_TOKEN for token-only authentication)")
	}
	if expectedOperation == "" {
		return nil, fmt.Errorf("MYTHIC_EXPECTED_OPERATION is required (exact target operation name; refusing to auto-switch operations)")
	}
	mythicUsername = strings.TrimSpace(mythicUsername)
	if mythicUsername == "" {
		mythicUsername = "mythic_admin"
	}
	return &seedAuthConfig{
		AuthMode:          seedAuthModePassword,
		ExpectedOperation: expectedOperation,
		ClientConfig: &mythic.Config{
			ServerURL:     mythicURL,
			Username:      mythicUsername,
			Password:      mythicPassword,
			SSL:           true,
			SkipTLSVerify: true,
			Timeout:       30 * time.Second,
		},
	}, nil
}

// authenticateSeedClient authenticates the SDK client for the selected mode.
// Token clients are already authenticated at construction time (EnsureAuthenticated
// is a no-op) and are validated by the whoami call in verifyExpectedOperation.
func authenticateSeedClient(ctx context.Context, client *mythic.Client, authCfg *seedAuthConfig) error {
	if client == nil {
		return errors.New("mythic client is required")
	}
	if authCfg == nil {
		return errors.New("auth configuration is required")
	}
	if authCfg.AuthMode == seedAuthModeTokenOnly {
		if err := client.EnsureAuthenticated(ctx); err != nil {
			return fmt.Errorf("failed to validate mythic API token: %w", err)
		}
		return nil
	}
	if err := client.Login(ctx); err != nil {
		return fmt.Errorf("failed to login to mythic: %w", err)
	}
	return nil
}

func run() (retErr error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()

	cleanup := &seedCleanup{}
	defer cleanup.cleanupOnExit(&retErr)

	authCfg, err := loadSeedAuthConfig()
	if err != nil {
		return err
	}

	client, err := mythic.NewClient(authCfg.ClientConfig)
	if err != nil {
		return fmt.Errorf("failed to create mythic client: %w", err)
	}
	if err := authenticateSeedClient(ctx, client, authCfg); err != nil {
		return err
	}

	operationID, err := verifyExpectedOperation(ctx, client, authCfg.ExpectedOperation)
	if err != nil {
		return fmt.Errorf("operation guard failed: %w", err)
	}
	fmt.Printf("auth_mode=%s operation_id=%d operation=%s\n", authCfg.AuthMode, operationID, authCfg.ExpectedOperation)
	writeOutput("auth_mode", authCfg.AuthMode)

	allPayloads, err := client.GetPayloads(ctx)
	if err != nil {
		return fmt.Errorf("failed to query payloads in operation %d: %w", operationID, err)
	}
	payloadsByUUID := make(map[string]*types.Payload, len(allPayloads))
	for _, p := range allPayloads {
		if p != nil && p.UUID != "" {
			payloadsByUUID[p.UUID] = p
		}
	}
	seedPayload := findReusableSeedPayload(allPayloads, operationID)
	seedPayloadUUIDs := seedPayloadMarkerUUIDs(allPayloads, operationID)

	activeCallbacks, err := client.GetAllActiveCallbacks(ctx)
	if err != nil {
		return fmt.Errorf("failed to query active callbacks in operation %d: %w", operationID, err)
	}
	// A seed callback stays marked even if a test temporarily rewrote the
	// linked payload description; treat that payload as reusable seed data too.
	if linked := findSeedPayloadFromCallbacks(activeCallbacks, operationID, payloadsByUUID, seedPayloadUUIDs); linked != nil {
		seedPayload = linked
		if linked.UUID != "" {
			seedPayloadUUIDs[linked.UUID] = true
		}
	}
	plan := planSeedReuse(activeCallbacks, operationID, seedPayloadUUIDs, seedPayload)

	callbacks := append([]*types.Callback(nil), plan.Callbacks...)
	payloadTypeName := ""
	payloadUUID := ""
	payloadPath := ""
	payloadReused := false
	if plan.Reused {
		// Enough active seed callbacks already exist: skip payload build,
		// download, and callback launch entirely.
		if len(callbacks) > 0 && callbacks[0].Payload != nil {
			payloadUUID = callbacks[0].Payload.UUID
		}
		if p := payloadsByUUID[payloadUUID]; p != nil {
			payloadTypeName = payloadTypeSummary(p)
		}
		if seedPayload != nil && (payloadUUID == "" || payloadUUID == seedPayload.UUID) {
			payloadUUID = seedPayload.UUID
			payloadTypeName = payloadTypeSummary(seedPayload)
		}
		payloadReused = seedPayload != nil && payloadUUID == seedPayload.UUID
		fmt.Printf("reuse decision reused=true callbacks=%d payload_uuid=%s\n", len(callbacks), payloadUUID)
	} else {
		callbackHost, callbackPort, err := resolveCallbackTarget()
		if err != nil {
			return fmt.Errorf("invalid callback target configuration: %w", err)
		}
		fmt.Printf("callback_target host=%s port=%d\n", callbackHost, callbackPort)

		// Reuse the existing seeded payload binary if possible; only build a
		// new payload when no successful seed payload is available.
		if seedPayload != nil {
			seedPayloadUUID := seedPayload.UUID
			downloadedPath, derr := downloadPayloadBinary(ctx, client, seedPayload)
			if derr == nil {
				payloadUUID = seedPayloadUUID
				payloadPath = downloadedPath
				payloadTypeName = payloadTypeSummary(seedPayload)
				payloadReused = true
				cleanup.addFile(payloadPath)
				fmt.Printf("reused payload uuid=%s type=%s path=%s\n", payloadUUID, payloadTypeName, payloadPath)
			} else {
				fmt.Fprintf(os.Stderr, "WARN: failed to download existing seed payload %s (%v); building a new payload\n", seedPayloadUUID, derr)
			}
		}
		if payloadPath == "" {
			payloadTypeName, selectedOS, err := choosePayloadTypeAndOS(ctx, client)
			if err != nil {
				return fmt.Errorf("failed to choose payload type: %w", err)
			}
			payloadUUID, payloadPath, err = buildAndDownloadPayload(ctx, client, payloadTypeName, selectedOS, callbackHost, callbackPort)
			if err != nil {
				return fmt.Errorf("failed to build/download payload: %w", err)
			}
			cleanup.addFile(payloadPath)
		}

		baselineMax, err := maxCallbackDisplayID(ctx, client, operationID)
		if err != nil {
			return fmt.Errorf("failed to query baseline callbacks in operation %d: %w", operationID, err)
		}
		for i := 0; i < plan.NeedLaunch; i++ {
			cb, err := startAndWaitForNewCallback(ctx, client, operationID, payloadPath, baselineMax, cleanup)
			if err != nil {
				return fmt.Errorf("failed to start callback %d of %d: %w", i+1, plan.NeedLaunch, err)
			}
			callbacks = append(callbacks, cb)
			if cb.DisplayID > baselineMax {
				baselineMax = cb.DisplayID
			}
		}
		sort.SliceStable(callbacks, func(i, j int) bool { return callbacks[i].DisplayID > callbacks[j].DisplayID })
		fmt.Printf("reuse decision reused=false existing=%d launched=%d callbacks=%d payload_uuid=%s payload_reused=%v\n",
			len(plan.Callbacks), plan.NeedLaunch, len(callbacks), payloadUUID, payloadReused)
	}

	if len(callbacks) < 2 {
		return fmt.Errorf("expected at least 2 active seed callbacks, got %d", len(callbacks))
	}
	cb1, cb2 := callbacks[0], callbacks[1]
	if payloadUUID == "" && cb1.Payload != nil {
		payloadUUID = cb1.Payload.UUID
	}
	if payloadTypeName == "" {
		if p := payloadsByUUID[payloadUUID]; p != nil {
			payloadTypeName = payloadTypeSummary(p)
		}
	}

	// Ensure process data exists for every reused/seeded callback. Skip the ps
	// task entirely when process records are already present.
	seededProcesses, processReasons := ensureSeedProcesses(ctx, client, operationID, callbacks)
	// Ensure screenshot/keylog data on the preferred seed callback when the
	// agent/OS capability allows it; otherwise report the capability reason.
	seededScreenshot, screenshotReason := ensureSeedScreenshot(ctx, client, operationID, callbacks)
	seededKeylog, keylogReason := ensureSeedKeylog(ctx, client, operationID, callbacks)

	writeOutput("reused", boolString(plan.Reused))
	writeOutput("payload_type", payloadTypeName)
	writeOutput("payload_uuid", payloadUUID)
	writeOutput("callback_display_id_1", strconv.Itoa(cb1.DisplayID))
	writeOutput("callback_display_id_2", strconv.Itoa(cb2.DisplayID))
	writeOutput("seeded_screenshot", boolString(seededScreenshot))
	writeOutput("seeded_keylog", boolString(seededKeylog))
	writeOutput("seeded_processes", boolString(seededProcesses))
	writeOutput("seeded_screenshot_reason", screenshotReason)
	writeOutput("seeded_keylog_reason", keylogReason)

	fmt.Printf("seeded reused=%v operation_id=%d payload_type=%s payload_uuid=%s payload_reused=%v callbacks=[%d,%d] processes=%v process_reasons=[%s] screenshot=%v screenshot_reason=%s keylog=%v keylog_reason=%s\n",
		plan.Reused, operationID, payloadTypeName, payloadUUID, payloadReused,
		cb1.DisplayID, cb2.DisplayID, seededProcesses, strings.Join(processReasons, ","),
		seededScreenshot, screenshotReason, seededKeylog, keylogReason)
	return nil
}

func payloadTypeSummary(p *types.Payload) string {
	if p == nil {
		return ""
	}
	if p.PayloadType != nil && p.PayloadType.Name != "" {
		return p.PayloadType.Name
	}
	return ""
}

// findReusableSeedPayload returns the newest successful, non-deleted seed
// payload in the verified operation, or nil when none exists.
func findReusableSeedPayload(payloads []*types.Payload, operationID int) *types.Payload {
	var best *types.Payload
	for _, p := range payloads {
		if p == nil || p.Deleted || p.OperationID != operationID {
			continue
		}
		if p.BuildPhase != "success" {
			continue
		}
		if !strings.Contains(p.Description, seedPayloadMarker) {
			continue
		}
		if best == nil || p.ID > best.ID {
			best = p
		}
	}
	return best
}

// seedPayloadMarkerUUIDs collects UUIDs of every seed-marked payload in the
// verified operation (even if deleted or currently building) so callbacks
// linked to a seed payload are still recognized as reusable.
func seedPayloadMarkerUUIDs(payloads []*types.Payload, operationID int) map[string]bool {
	uuids := map[string]bool{}
	for _, p := range payloads {
		if p == nil || p.OperationID != operationID || p.UUID == "" {
			continue
		}
		if strings.Contains(p.Description, seedPayloadMarker) {
			uuids[p.UUID] = true
		}
	}
	return uuids
}

// findSeedPayloadFromCallbacks returns the newest successful non-deleted
// payload in the verified operation linked to a marked active seed callback.
// This keeps payload reuse working even if a payload description marker was
// temporarily edited, because the callback itself still carries the marker.
func findSeedPayloadFromCallbacks(callbacks []*types.Callback, operationID int, payloadsByUUID map[string]*types.Payload, seedPayloadUUIDs map[string]bool) *types.Payload {
	var best *types.Payload
	for _, cb := range filterCallbacksByOperation(callbacks, operationID) {
		if !isSeedCallback(cb, seedPayloadUUIDs) || cb.Payload == nil || cb.Payload.UUID == "" {
			continue
		}
		p := payloadsByUUID[cb.Payload.UUID]
		if p == nil {
			// Fall back to the embedded callback payload metadata, which lacks
			// operation and build phase but still identifies the payload row.
			continue
		}
		if p == nil || p.Deleted || p.OperationID != operationID || p.BuildPhase != "success" {
			continue
		}
		if best == nil || p.ID > best.ID {
			best = p
		}
	}
	return best
}

// isSeedCallback reports whether the callback was created by the seed tool.
// It accepts either a callback description marker or a linked payload
// description/UUID with the seed marker.
func isSeedCallback(cb *types.Callback, seedPayloadUUIDs map[string]bool) bool {
	if cb == nil || !cb.Active {
		return false
	}
	if strings.Contains(cb.Description, seedPayloadMarker) {
		return true
	}
	if cb.Payload != nil {
		if strings.Contains(cb.Payload.Description, seedPayloadMarker) {
			return true
		}
		if cb.Payload.UUID != "" && seedPayloadUUIDs[cb.Payload.UUID] {
			return true
		}
	}
	return false
}

// selectReusableSeedCallbacks filters active callbacks to the verified
// operation and returns active seed callbacks ordered by display ID descending.
func selectReusableSeedCallbacks(callbacks []*types.Callback, operationID int, seedPayloadUUIDs map[string]bool) []*types.Callback {
	reusable := make([]*types.Callback, 0, len(callbacks))
	for _, cb := range filterCallbacksByOperation(callbacks, operationID) {
		if !cb.Active {
			continue
		}
		if isSeedCallback(cb, seedPayloadUUIDs) {
			reusable = append(reusable, cb)
		}
	}
	sort.SliceStable(reusable, func(i, j int) bool { return reusable[i].DisplayID > reusable[j].DisplayID })
	return reusable
}

// seedReusePlan describes how much seeding work is required this run.
type seedReusePlan struct {
	Callbacks  []*types.Callback
	NeedLaunch int
	Reused     bool
}

// planSeedReuse decides whether existing active seed callbacks can be reused.
// Tests require at least two active callbacks; when fewer exist, the missing
// count is launched from a reused or newly built payload.
func planSeedReuse(activeCallbacks []*types.Callback, operationID int, seedPayloadUUIDs map[string]bool, seedPayload *types.Payload) seedReusePlan {
	_ = seedPayload // payload reuse is independent of callback reuse; callers check seedPayload directly
	reusable := selectReusableSeedCallbacks(activeCallbacks, operationID, seedPayloadUUIDs)
	if len(reusable) >= 2 {
		reusable = reusable[:2]
		return seedReusePlan{Callbacks: reusable, NeedLaunch: 0, Reused: true}
	}
	need := 2 - len(reusable)
	return seedReusePlan{Callbacks: reusable, NeedLaunch: need, Reused: false}
}

func downloadPayloadBinary(ctx context.Context, client *mythic.Client, payload *types.Payload) (string, error) {
	if payload == nil || payload.UUID == "" {
		return "", errors.New("seed payload UUID is empty")
	}
	data, err := client.DownloadPayload(ctx, payload.UUID)
	if err != nil {
		return "", err
	}
	pt := payloadTypeSummary(payload)
	if pt == "" {
		pt = "payload"
	}
	outPath := filepath.Join(os.TempDir(), fmt.Sprintf("e2e-seed-%s-%s", pt, payload.UUID))
	if err := os.WriteFile(outPath, data, 0o700); err != nil {
		return "", err
	}
	return outPath, nil
}

// seedCleanup tracks local payload/log files and detached callback processes.
// On success it removes local payload/log files while leaving callbacks running
// for E2E tests. On failure it also terminates spawned callback processes.
type seedCleanup struct {
	files     []string
	processes []*spawnedProcess
}

func (c *seedCleanup) addFile(path string) {
	if path != "" {
		c.files = append(c.files, path)
	}
}

func (c *seedCleanup) addProcess(p *spawnedProcess) {
	if p != nil {
		c.processes = append(c.processes, p)
		if p.logPath != "" {
			c.files = append(c.files, p.logPath)
		}
	}
}

func (c *seedCleanup) cleanupOnExit(errp *error) {
	if errp != nil && *errp != nil {
		for i := len(c.processes) - 1; i >= 0; i-- {
			c.processes[i].stop()
		}
	}
	for _, path := range c.files {
		_ = os.Remove(path)
	}
}

func envOrDefault(key, def string) string {
	val := os.Getenv(key)
	if val == "" {
		return def
	}
	return val
}

func boolString(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func writeOutput(key, value string) {
	path := os.Getenv("GITHUB_OUTPUT")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "WARN: failed to open GITHUB_OUTPUT: %v\n", err)
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s=%s\n", key, value)
}

// verifyExpectedOperation ensures the authenticated account's current operation
// exactly matches MYTHIC_EXPECTED_OPERATION. It never switches operations and
// returns the verified operation ID for scoping callbacks/tasks.
func verifyExpectedOperation(ctx context.Context, client *mythic.Client, expected string) (int, error) {
	me, err := client.GetMe(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to query current user: %w", err)
	}
	if me.CurrentOperation == nil {
		return 0, fmt.Errorf("account has no current operation; expected %q (not auto-switching)", expected)
	}
	if me.CurrentOperation.Name != expected {
		return 0, fmt.Errorf("current operation %q does not match MYTHIC_EXPECTED_OPERATION=%q (not auto-switching)",
			me.CurrentOperation.Name, expected)
	}
	if me.CurrentOperation.ID <= 0 {
		return 0, fmt.Errorf("current operation %q has invalid ID %d", expected, me.CurrentOperation.ID)
	}
	return me.CurrentOperation.ID, nil
}

// filterCallbacksByOperation returns only callbacks belonging to operationID.
// Callbacks lacking a matching operation ID are treated as out of scope.
func filterCallbacksByOperation(callbacks []*types.Callback, operationID int) []*types.Callback {
	filtered := make([]*types.Callback, 0, len(callbacks))
	for _, cb := range callbacks {
		if cb != nil && cb.OperationID == operationID {
			filtered = append(filtered, cb)
		}
	}
	return filtered
}

// selectPayloadTypeForOS picks an installed payload type that supports the
// desired OS, preferring Poseidon then Apollo before falling back to any other
// installed type that declares support.
func selectPayloadTypeForOS(available map[string]bool, supported map[string][]string, desiredOS string) (string, bool) {
	return selectPayloadTypeForOSWithRunning(available, nil, supported, desiredOS)
}

// selectPayloadTypeForOSWithRunning prefers payload types whose build
// container is running when that metadata is available. If no supported
// candidate reports a running container, it falls back to the normal ordering.
func selectPayloadTypeForOSWithRunning(available map[string]bool, running map[string]bool, supported map[string][]string, desiredOS string) (string, bool) {
	preferred := []string{"poseidon", "apollo"}
	ordered := make([]string, 0, len(available))
	seen := map[string]bool{}
	for _, name := range preferred {
		if available[name] {
			ordered = append(ordered, name)
			seen[name] = true
		}
	}
	names := make([]string, 0, len(available))
	for name := range available {
		if !seen[name] {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	ordered = append(ordered, names...)

	candidates := make([]string, 0, len(ordered))
	for _, name := range ordered {
		if containsOS(supported[name], desiredOS) {
			candidates = append(candidates, name)
		}
	}
	if len(candidates) == 0 {
		return "", false
	}
	for _, name := range candidates {
		if running[name] {
			return name, true
		}
	}
	return candidates[0], true
}

// selectPayloadTypeFallback is used only when the supported_os metadata cannot
// be queried (for example, an older payloadtype GraphQL shape).
func selectPayloadTypeFallback(available map[string]bool, desiredOS string) (string, bool) {
	if desiredOS == "Windows" {
		if available["apollo"] {
			return "apollo", true
		}
		return "", false
	}
	if available["poseidon"] {
		return "poseidon", true
	}
	return "", false
}

func containsOS(supported []string, desiredOS string) bool {
	for _, osName := range supported {
		if strings.EqualFold(strings.TrimSpace(osName), desiredOS) {
			return true
		}
	}
	return false
}

func parseJSONStringList(raw interface{}) []string {
	switch v := raw.(type) {
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return v
	case string:
		var parsed []string
		if err := json.Unmarshal([]byte(v), &parsed); err == nil {
			return parsed
		}
	}
	return nil
}

// payloadTypeSupportedOS queries the payloadtype table for supported_os. This
// does not enumerate or switch operations.
func payloadTypeSupportedOS(ctx context.Context, client *mythic.Client) (map[string][]string, error) {
	const query = `query PayloadTypeSupportedOS {
		payloadtype(where: {deleted: {_eq: false}}) {
			name
			supported_os
		}
	}`
	result, err := client.ExecuteRawGraphQL(ctx, query, nil)
	if err != nil {
		return nil, err
	}
	rows, ok := result["payloadtype"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected payloadtype response format")
	}
	supported := make(map[string][]string, len(rows))
	for _, row := range rows {
		m, ok := row.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		if name == "" {
			continue
		}
		supported[strings.ToLower(name)] = parseJSONStringList(m["supported_os"])
	}
	return supported, nil
}

func choosePayloadTypeAndOS(ctx context.Context, client *mythic.Client) (payloadTypeName string, selectedOS string, err error) {
	payloadTypes, err := client.GetPayloadTypes(ctx)
	if err != nil {
		return "", "", err
	}
	available := map[string]bool{}
	running := map[string]bool{}
	for _, pt := range payloadTypes {
		if pt == nil || pt.Deleted {
			continue
		}
		name := strings.ToLower(pt.Name)
		available[name] = true
		if pt.ContainerRunning {
			running[name] = true
		}
	}
	desiredOS := normalizeOS(runtime.GOOS)

	supported, supportErr := payloadTypeSupportedOS(ctx, client)
	if supportErr == nil {
		if name, ok := selectPayloadTypeForOSWithRunning(available, running, supported, desiredOS); ok {
			return name, desiredOS, nil
		}
		names := make([]string, 0, len(available))
		for name := range available {
			names = append(names, name)
		}
		sort.Strings(names)
		return "", "", fmt.Errorf("no installed payload type supports %s (available: %v, supported_os: %v)",
			desiredOS, names, supported)
	}

	// Fallback when supported_os metadata cannot be queried.
	if name, ok := selectPayloadTypeFallback(available, desiredOS); ok {
		return name, desiredOS, nil
	}
	return "", "", fmt.Errorf("no suitable payload type found for %s (supported_os query failed: %v)", desiredOS, supportErr)
}

func normalizeOS(goos string) string {
	switch goos {
	case "linux":
		return "Linux"
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	default:
		return "Linux"
	}
}

func payloadTypeByName(ctx context.Context, client *mythic.Client, name string) (*types.PayloadType, error) {
	pts, err := client.GetPayloadTypes(ctx)
	if err != nil {
		return nil, err
	}
	for _, pt := range pts {
		if strings.EqualFold(pt.Name, name) {
			return pt, nil
		}
	}
	return nil, fmt.Errorf("payload type %q not found", name)
}

// resolveCallbackTarget returns the C2 callback host/port used when building
// the seed payload. The installed http profile's container runs with host
// networking on plain HTTP port 80, so the default is http://127.0.0.1:80.
// The http profile rejects callback_host values containing a port, so the port
// must be supplied separately via callback_port. Override both via environment
// variables for deployments with a redirector or SSL listener.
func resolveCallbackTarget() (string, int, error) {
	host := strings.TrimSpace(envOrDefault("MYTHIC_CALLBACK_HOST", "http://127.0.0.1"))
	portStr := strings.TrimSpace(envOrDefault("MYTHIC_CALLBACK_PORT", "80"))
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("MYTHIC_CALLBACK_PORT must be a valid TCP port, got %q", portStr)
	}
	if err := validateCallbackHost(host); err != nil {
		return "", 0, err
	}
	return host, port, nil
}

// validateCallbackHost enforces the http C2 profile's host format: a scheme
// followed by a hostname without a path or port.
func validateCallbackHost(host string) error {
	if !strings.HasPrefix(host, "http://") && !strings.HasPrefix(host, "https://") {
		return fmt.Errorf("MYTHIC_CALLBACK_HOST must start with http:// or https://, got %q", host)
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	if rest == "" || strings.ContainsAny(rest, "/:") {
		return fmt.Errorf("MYTHIC_CALLBACK_HOST must not include a port or path (use MYTHIC_CALLBACK_PORT), got %q", host)
	}
	return nil
}

// buildParametersForSeed builds a complete build-parameter map with values
// coerced to the types Mythic's payload_create webhook expects. Sending at
// least one parameter also makes Mythic populate defaults for any omitted
// build parameters; agents such as Poseidon expect every parameter to be
// present during build.
func buildParametersForSeed(params []*types.BuildParameterType) map[string]interface{} {
	values := make(map[string]interface{}, len(params))
	for _, p := range params {
		if p == nil {
			continue
		}
		if v, ok := seedBuildParameterValue(p); ok {
			values[p.Name] = v
		}
	}
	return values
}

func seedBuildParameterValue(p *types.BuildParameterType) (interface{}, bool) {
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

	// Best-effort defaults for required fields without a stored default.
	if !p.Required {
		return nil, false
	}
	switch {
	case paramType == "chooseone" || paramType == "chooseonecustom":
		if choices := parseJSONStringList(p.Choices); len(choices) > 0 {
			return choices[0], true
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

func buildAndDownloadPayload(ctx context.Context, client *mythic.Client, payloadTypeName string, selectedOS string, callbackHost string, callbackPort int) (uuid string, path string, err error) {
	// Determine build parameters; populate required params with defaults when possible.
	payloadType, err := payloadTypeByName(ctx, client, payloadTypeName)
	if err != nil {
		return "", "", err
	}
	params, err := client.GetBuildParametersByPayloadType(ctx, payloadType.ID)
	if err != nil {
		return "", "", err
	}
	buildParams := buildParametersForSeed(params)

	req := &types.CreatePayloadRequest{
		PayloadType: payloadTypeName,
		SelectedOS:  selectedOS,
		Filename:    fmt.Sprintf("e2e-seed-%s", payloadTypeName),
		Description: "E2E seed payload",
		C2Profiles: []types.C2ProfileConfig{
			{
				Name: "http",
				Parameters: map[string]interface{}{
					"callback_host": callbackHost,
					"callback_port": callbackPort,
				},
			},
		},
		BuildParameters: buildParams,
	}

	payload, err := client.CreatePayload(ctx, req)
	if err != nil {
		return "", "", err
	}

	if err := client.WaitForPayloadComplete(ctx, payload.UUID, 420); err != nil {
		return payload.UUID, "", err
	}

	data, err := client.DownloadPayload(ctx, payload.UUID)
	if err != nil {
		return payload.UUID, "", err
	}

	outPath := filepath.Join(os.TempDir(), fmt.Sprintf("%s-%s", payloadTypeName, payload.UUID))
	if err := os.WriteFile(outPath, data, 0o700); err != nil {
		return payload.UUID, "", err
	}

	return payload.UUID, outPath, nil
}

func maxCallbackDisplayID(ctx context.Context, client *mythic.Client, operationID int) (int, error) {
	cbs, err := client.GetAllCallbacks(ctx)
	if err != nil {
		return 0, err
	}
	max := 0
	for _, cb := range filterCallbacksByOperation(cbs, operationID) {
		if cb.DisplayID > max {
			max = cb.DisplayID
		}
	}
	return max, nil
}

func startAndWaitForNewCallback(ctx context.Context, client *mythic.Client, operationID int, payloadPath string, baselineMax int, cleanup *seedCleanup) (*types.Callback, error) {
	proc, err := startDetached(payloadPath)
	if err != nil {
		return nil, err
	}
	cleanup.addProcess(proc)
	fmt.Printf("started payload pid=%d baseline_max=%d log=%s\n", proc.pid(), baselineMax, proc.logPath)

	deadline := time.Now().Add(180 * time.Second)
	for time.Now().Before(deadline) {
		cbs, err := client.GetAllActiveCallbacks(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to list active callbacks while waiting for callback > %d (pid=%d log=%s): %w",
				baselineMax, proc.pid(), proc.logPath, err)
		}
		for _, cb := range filterCallbacksByOperation(cbs, operationID) {
			if cb.DisplayID > baselineMax {
				fmt.Printf("new callback: display_id=%d user=%s host=%s log=%s\n", cb.DisplayID, cb.User, cb.Host, proc.logPath)
				return cb, nil
			}
		}
		time.Sleep(3 * time.Second)
	}
	return nil, fmt.Errorf("timeout waiting for callback > %d in operation %d (pid=%d log=%s)",
		baselineMax, operationID, proc.pid(), proc.logPath)
}

type spawnedProcess struct {
	cmd     *exec.Cmd
	logPath string
}

func (p *spawnedProcess) pid() int {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

func (p *spawnedProcess) stop() {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	pid := p.cmd.Process.Pid
	// The process was started in its own process group; signal the whole group
	// so child processes spawned by the agent are also terminated.
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		_ = p.cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
		return
	case <-time.After(2 * time.Second):
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

func startDetached(payloadPath string) (*spawnedProcess, error) {
	logPath := filepath.Join(os.TempDir(), fmt.Sprintf("e2e-seed-%d.log", time.Now().UnixNano()))
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("failed to create payload log %s: %w", logPath, err)
	}

	cmd := exec.Command(payloadPath)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		_ = os.Remove(logPath)
		return nil, fmt.Errorf("failed to start payload %s (log %s): %w", payloadPath, logPath, err)
	}
	// Best-effort close our copy; child keeps fd.
	_ = logFile.Close()
	return &spawnedProcess{cmd: cmd, logPath: logPath}, nil
}

func firstCommand(cmds []*types.Command, preferred []string) string {
	set := map[string]bool{}
	for _, c := range cmds {
		set[strings.ToLower(c.Cmd)] = true
	}
	for _, p := range preferred {
		if set[strings.ToLower(p)] {
			return p
		}
	}
	return ""
}

func issueAndWaitTask(ctx context.Context, client *mythic.Client, operationID, callbackDisplayID int, command string, params string) error {
	// Refuse to task callbacks outside the verified operation even if a caller
	// passes a display ID directly.
	callback, err := client.GetCallbackByID(ctx, callbackDisplayID)
	if err != nil {
		return fmt.Errorf("failed to verify callback %d before tasking: %w", callbackDisplayID, err)
	}
	if callback == nil || callback.OperationID != operationID {
		gotOp := 0
		if callback != nil {
			gotOp = callback.OperationID
		}
		return fmt.Errorf("refusing to task callback display_id %d: operation %d != verified operation %d",
			callbackDisplayID, gotOp, operationID)
	}

	req := &mythic.TaskRequest{
		CallbackID:        &callbackDisplayID,
		Command:           command,
		Params:            params,
		IsInteractiveTask: false,
	}
	task, err := client.IssueTask(ctx, req)
	if err != nil {
		return err
	}
	if task == nil {
		return errors.New("issue task returned nil")
	}
	return client.WaitForTaskComplete(ctx, task.DisplayID, 120)
}

func loadedCommandSet(ctx context.Context, client *mythic.Client, cb *types.Callback) (map[string]bool, error) {
	if cb == nil {
		return nil, errors.New("nil callback")
	}
	loaded, err := client.GetLoadedCommands(ctx, cb.ID)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(loaded))
	for _, lc := range loaded {
		if lc != nil && lc.Command != nil && lc.Command.Cmd != "" {
			set[strings.ToLower(lc.Command.Cmd)] = true
		}
	}
	return set, nil
}

func firstLoadedCommand(loaded map[string]bool, names ...string) string {
	for _, name := range names {
		if loaded[strings.ToLower(name)] {
			return name
		}
	}
	return ""
}

func shortSeedError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.ReplaceAll(err.Error(), "\n", " ")
	if len(msg) > 160 {
		msg = msg[:157] + "..."
	}
	return msg
}

// ensureSeedProcesses verifies every target callback has process records,
// issuing a single ps task only for callbacks with none.
func ensureSeedProcesses(ctx context.Context, client *mythic.Client, operationID int, callbacks []*types.Callback) (bool, []string) {
	allHave := true
	reasons := make([]string, 0, len(callbacks))
	for _, cb := range callbacks {
		procs, err := client.GetProcessesByCallback(ctx, cb.ID)
		if err == nil && len(procs) > 0 {
			reasons = append(reasons, fmt.Sprintf("cb%d:existing%d", cb.DisplayID, len(procs)))
			continue
		}
		loaded, err := loadedCommandSet(ctx, client, cb)
		if err != nil {
			allHave = false
			reasons = append(reasons, fmt.Sprintf("cb%d:loaded_commands_error", cb.DisplayID))
			continue
		}
		cmd := firstLoadedCommand(loaded, "ps")
		if cmd == "" {
			allHave = false
			reasons = append(reasons, fmt.Sprintf("cb%d:process_command_not_loaded", cb.DisplayID))
			fmt.Fprintf(os.Stderr, "WARN: no process listing command loaded on callback %d\n", cb.DisplayID)
			continue
		}
		if err := issueAndWaitTask(ctx, client, operationID, cb.DisplayID, cmd, ""); err != nil {
			allHave = false
			reasons = append(reasons, fmt.Sprintf("cb%d:task_failed", cb.DisplayID))
			fmt.Fprintf(os.Stderr, "WARN: process listing task on callback %d failed: %s\n", cb.DisplayID, shortSeedError(err))
			continue
		}
		if waitForProcesses(ctx, client, cb.ID, 60*time.Second) {
			reasons = append(reasons, fmt.Sprintf("cb%d:seeded", cb.DisplayID))
		} else {
			allHave = false
			reasons = append(reasons, fmt.Sprintf("cb%d:no_process_rows", cb.DisplayID))
		}
	}
	return allHave, reasons
}

func ensureSeedScreenshot(ctx context.Context, client *mythic.Client, operationID int, callbacks []*types.Callback) (bool, string) {
	for _, cb := range callbacks {
		screens, err := client.GetScreenshots(ctx, cb.ID, 1)
		if err == nil && len(screens) > 0 {
			return true, fmt.Sprintf("existing:cb%d", cb.DisplayID)
		}
	}
	if len(callbacks) == 0 {
		return false, "no_callbacks"
	}
	cb := callbacks[0]
	loaded, err := loadedCommandSet(ctx, client, cb)
	if err != nil {
		return false, "loaded_commands_error"
	}
	cmd := firstLoadedCommand(loaded, "screencapture", "screenshot")
	if cmd == "" {
		fmt.Fprintf(os.Stderr, "WARN: no screenshot command loaded on callback %d (OS %s)\n", cb.DisplayID, cb.OS)
		return false, "screenshot_command_not_loaded"
	}
	if err := issueAndWaitTask(ctx, client, operationID, cb.DisplayID, cmd, ""); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: screenshot task failed: %s\n", shortSeedError(err))
		return false, "screenshot_task_failed"
	}
	if waitForScreenshot(ctx, client, cb.ID, 60*time.Second) {
		return true, "seeded"
	}
	return false, "no_screenshot_rows"
}

func keylogRequiresRoot(cb *types.Callback) bool {
	return cb != nil && strings.Contains(strings.ToLower(cb.OS), "linux") && cb.User != "root"
}

// ensureSeedKeylog seeds keylog data only when the capabilities allow it.
// Poseidon/Linux keylog requires root, so non-root callbacks report an
// explicit capability reason instead of repeatedly failing heavy tasks.
func ensureSeedKeylog(ctx context.Context, client *mythic.Client, operationID int, callbacks []*types.Callback) (bool, string) {
	for _, cb := range callbacks {
		kls, err := client.GetKeylogsByCallback(ctx, cb.ID)
		if err == nil && len(kls) > 0 {
			return true, fmt.Sprintf("existing:cb%d", cb.DisplayID)
		}
	}
	if len(callbacks) == 0 {
		return false, "no_callbacks"
	}
	cb := callbacks[0]
	loaded, err := loadedCommandSet(ctx, client, cb)
	if err != nil {
		return false, "loaded_commands_error"
	}
	cmd := firstLoadedCommand(loaded, "keylog", "keylogger", "keylogger_start")
	if cmd == "" {
		fmt.Fprintf(os.Stderr, "WARN: no keylog command loaded on callback %d\n", cb.DisplayID)
		return false, "keylog_command_not_loaded"
	}
	if keylogRequiresRoot(cb) {
		fmt.Fprintf(os.Stderr, "WARN: keylog on callback %d requires root (running as %s)\n", cb.DisplayID, cb.User)
		return false, "keylog_requires_root"
	}
	if err := issueAndWaitTask(ctx, client, operationID, cb.DisplayID, cmd, ""); err != nil {
		fmt.Fprintf(os.Stderr, "WARN: keylog task failed: %s\n", shortSeedError(err))
		return false, "keylog_task_failed"
	}
	if waitForKeylog(ctx, client, cb.ID, 60*time.Second) {
		return true, "seeded"
	}
	return false, "no_keylog_rows"
}

func waitForScreenshot(ctx context.Context, client *mythic.Client, callbackInternalID int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		screens, err := client.GetScreenshots(ctx, callbackInternalID, 10)
		if err == nil && len(screens) > 0 {
			return true
		}
		time.Sleep(3 * time.Second)
	}
	return false
}

func waitForProcesses(ctx context.Context, client *mythic.Client, callbackInternalID int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		procs, err := client.GetProcessesByCallback(ctx, callbackInternalID)
		if err == nil && len(procs) > 0 {
			return true
		}
		time.Sleep(3 * time.Second)
	}
	return false
}

func waitForKeylog(ctx context.Context, client *mythic.Client, callbackInternalID int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		kls, err := client.GetKeylogsByCallback(ctx, callbackInternalID)
		if err == nil && len(kls) > 0 {
			return true
		}
		time.Sleep(3 * time.Second)
	}
	return false
}
