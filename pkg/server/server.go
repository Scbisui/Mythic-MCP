package server

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/nbaertsch/Mythic-MCP/pkg/filestore"
	"github.com/nbaertsch/Mythic-MCP/pkg/logging"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
)

// Server is the main MCP server wrapping Mythic SDK
type Server struct {
	config        *config.Config
	mcpServer     *mcp.Server
	mythicClient  *mythic.Client
	fileStore     *filestore.FileStore
	ownsFileStore bool

	// tokenAuthMode is true when the server was configured with
	// MYTHIC_API_TOKEN. Username/password login is disabled in this mode and
	// the API token is never cleared on logout.
	tokenAuthMode bool

	// httpAuthMode is the normalized MCP HTTP authentication mode.
	httpAuthMode string

	// tokenServers caches per-client-token servers for MCP HTTP
	// mythic-token authentication. Keyed by SHA-256(token).
	tokenServersMu sync.Mutex
	tokenServers   map[string]*Server

	// authMu serializes authentication state changes and credential use so a
	// concurrent login/logout/refresh cannot expose half-updated auth state.
	authMu sync.Mutex

	// loggedOut is set by mythic_logout in credentials mode so data calls do
	// not silently re-authenticate with configured username/password
	// credentials until the client calls mythic_login again.
	loggedOut bool

	// authBlockedErr records a fatal authentication failure (invalid
	// credentials, revoked token, etc.). Credentials are cleared when this is
	// set so data calls cannot silently retry login; it is cleared only by an
	// explicit mythic_login attempt.
	authBlockedErr error
}

// NewServer creates a new MCP server with Mythic integration
func NewServer(cfg *config.Config) (*Server, error) {
	return newServer(cfg, nil, true)
}

func newServer(cfg *config.Config, sharedFileStore *filestore.FileStore, initFileStore bool) (*Server, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config is required")
	}
	httpAuthMode, err := config.NormalizeHTTPAuthMode(cfg.HTTPAuthMode)
	if err != nil {
		return nil, err
	}
	logging.Configure(cfg.LogLevel)

	// Create Mythic SDK client configuration. In MCP HTTP mythic-token mode
	// the base server is not exposed for MCP requests, and server-level
	// credentials must never act as a fallback for client tokens.
	mythicAPIToken := cfg.APIToken
	mythicUsername := cfg.Username
	mythicPassword := cfg.Password
	if httpAuthMode == config.HTTPAuthModeMythicToken {
		mythicAPIToken = ""
		mythicUsername = ""
		mythicPassword = ""
	}
	mythicConfig := &mythic.Config{
		ServerURL:     cfg.MythicURL,
		APIToken:      mythicAPIToken,
		Username:      mythicUsername,
		Password:      mythicPassword,
		SSL:           cfg.SSL,
		SkipTLSVerify: cfg.SkipTLSVerify,
		Timeout:       cfg.Timeout,
	}

	// Create Mythic client
	mythicClient, err := mythic.NewClient(mythicConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create Mythic client: %w", err)
	}

	// Create MCP server
	mcpServer := mcp.NewServer(&mcp.Implementation{
		Name:    "mythic-mcp",
		Version: "1.0.0",
	}, nil)

	server := &Server{
		config:        cfg,
		mcpServer:     mcpServer,
		mythicClient:  mythicClient,
		tokenAuthMode: strings.TrimSpace(mythicAPIToken) != "",
		httpAuthMode:  httpAuthMode,
	}

	// Initialize file store for file vending
	if initFileStore {
		if cfg.FileVendingEnabled {
			fsCfg := &filestore.Config{
				Enabled:         true,
				StoragePath:     cfg.FileStoragePath,
				TokenExpiry:     cfg.FileTokenExpiry,
				MaxFileSizeMB:   cfg.FileMaxSizeMB,
				CleanupInterval: cfg.FileCleanupInterval,
				BaseURL:         cfg.FileVendingBaseURL,
			}
			fs, err := filestore.New(fsCfg)
			if err != nil {
				logging.Warnf("Warning: failed to initialize file store: %v (file vending disabled)", err)
			} else {
				server.fileStore = fs
				server.ownsFileStore = true
			}
		}
	} else {
		server.fileStore = sharedFileStore
	}

	// Register MCP tools
	server.registerTools()

	// Ensure a usable session before non-auth tool dispatch and record fatal
	// auto-login failures. Operation permissions are enforced by Mythic.
	mcpServer.AddReceivingMiddleware(server.authenticationMiddleware)

	return server, nil
}

// Authenticate logs in to the Mythic instance. Call this before serving.
func (s *Server) Authenticate(ctx context.Context) error {
	logging.Infof("Authenticating with Mythic...")
	s.authMu.Lock()
	defer s.authMu.Unlock()

	s.loggedOut = false
	s.authBlockedErr = nil

	if err := s.mythicClient.Login(ctx); err != nil {
		s.mythicClient.Logout()
		s.authBlockedErr = err
		return fmt.Errorf("failed to authenticate with Mythic: %w", err)
	}
	logging.Infof("Successfully authenticated with Mythic")
	return nil
}

// MCPServer returns the underlying *mcp.Server so callers can wire it into
// any transport (StreamableHTTPHandler, SSEHandler, StdioTransport, etc.).
func (s *Server) MCPServer() *mcp.Server {
	return s.mcpServer
}

// Run starts the MCP server on a single-session transport (e.g. stdio).
// The server starts unauthenticated; the user must call mythic_login to
// establish a session.
// For HTTP serving, use MCPServer() with a StreamableHTTPHandler instead.
func (s *Server) Run(ctx context.Context, transport mcp.Transport) error {
	logging.Infof("Starting MCP server (%s)...", s.AuthModeDescription())
	return s.mcpServer.Run(ctx, transport)
}

// AuthModeDescription returns a human-readable startup description of the
// configured authentication mode. It never includes token or password values.
func (s *Server) AuthModeDescription() string {
	if s.httpAuthMode == config.HTTPAuthModeMythicToken {
		return "MCP HTTP Bearer authentication (MCP_HTTP_AUTH_MODE=mythic-token) — clients must send Authorization: Bearer <Mythic API token>; server-level credentials are not used for MCP requests"
	}
	if s.tokenAuthMode {
		return "API token authentication configured via MYTHIC_API_TOKEN (no mythic_login needed)"
	}
	return "unauthenticated credentials mode — call mythic_login to authenticate (MYTHIC_API_TOKEN is not set)"
}

// Close cleans up server resources
func (s *Server) Close() error {
	s.tokenServersMu.Lock()
	tokenServers := make([]*Server, 0, len(s.tokenServers))
	for _, child := range s.tokenServers {
		tokenServers = append(tokenServers, child)
	}
	s.tokenServers = nil
	s.tokenServersMu.Unlock()

	firstErr := s.closeSelf()
	for _, child := range tokenServers {
		if err := child.closeSelf(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Server) closeSelf() error {
	if s.ownsFileStore && s.fileStore != nil {
		s.fileStore.Close()
	}
	if s.mythicClient != nil {
		return s.mythicClient.Close()
	}
	return nil
}

// FileStore returns the file store instance (may be nil if disabled).
func (s *Server) FileStore() *filestore.FileStore {
	return s.fileStore
}

// registerTools registers all MCP tools
func (s *Server) registerTools() {
	// Phase 1: Authentication tools
	s.registerAuthTools()

	// Phase 2: Files, Tags, Credentials, Artifacts tools
	s.registerFilesTools()
	s.registerTagsTools()
	s.registerCredentialsTools()
	s.registerArtifactsTools()

	// Phase 3: Callbacks, Tasks, Responses, Payloads, C2 Profiles, and Commands tools
	s.registerCallbacksTools()
	s.registerTasksTools()
	s.registerPayloadsTools()
	s.registerPayloadDiscoveryTools()
	s.registerC2ProfilesTools()
	s.registerCommandsTools()

	// Phase 3 COMPLETE! ✅
	// Total Phase 3 tools: 54 tools implemented

	// Phase 4: Advanced Features - MITRE ATT&CK, Processes, Hosts, etc.
	s.registerAttackTools()
	s.registerProcessesTools()
	s.registerHostsTools()
	s.registerScreenshotsTools()
	s.registerKeylogsTools()

	// Phase 5: Documentation tools
	s.registerDocumentationTools()

	// Phase 6: Bulk operation tools
	s.registerBulkTools()
}
