package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/nbaertsch/Mythic-MCP/pkg/logging"
	"github.com/nbaertsch/mythic-sdk-go/pkg/mythic"
)

const tokenServerExtraKey = "mythic_mcp_token_server"

// MCPHTTPHandler returns the Streamable HTTP handler for the /mcp endpoint.
// In mythic-token mode every request must present Authorization: Bearer
// <Mythic API token>; each token gets an isolated Mythic client and MCP server.
func (s *Server) MCPHTTPHandler() (http.Handler, error) {
	mode, err := config.NormalizeHTTPAuthMode(s.httpAuthMode)
	if err != nil {
		return nil, err
	}
	if mode != config.HTTPAuthModeMythicToken {
		return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
			return s.mcpServer
		}, nil), nil
	}

	streamHandler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		tokenInfo := auth.TokenInfoFromContext(r.Context())
		if tokenInfo == nil || tokenInfo.Extra == nil {
			return nil
		}
		tokenServer, _ := tokenInfo.Extra[tokenServerExtraKey].(*Server)
		if tokenServer == nil {
			return nil
		}
		return tokenServer.MCPServer()
	}, nil)

	verifier := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		token = strings.TrimSpace(token)
		if token == "" {
			return nil, auth.ErrInvalidToken
		}
		tokenServer, fingerprint, err := s.tokenServerFor(ctx, token)
		if err != nil {
			if errors.Is(err, auth.ErrInvalidToken) {
				return nil, auth.ErrInvalidToken
			}
			logging.Warnf("MCP HTTP token validation unavailable: %v", err)
			return nil, errors.New("Mythic token validation unavailable")
		}
		return &auth.TokenInfo{
			UserID:     "mythic-token:" + fingerprint,
			Expiration: time.Now().Add(time.Hour),
			Extra: map[string]any{
				tokenServerExtraKey: tokenServer,
			},
		}, nil
	}

	return auth.RequireBearerToken(verifier, nil)(streamHandler), nil
}

func (s *Server) tokenServerFor(ctx context.Context, token string) (*Server, string, error) {
	sum := sha256.Sum256([]byte(token))
	fingerprint := hex.EncodeToString(sum[:])

	s.tokenServersMu.Lock()
	tokenServer := s.tokenServers[fingerprint]
	s.tokenServersMu.Unlock()
	if tokenServer != nil {
		if err := tokenServer.validateHTTPToken(ctx); err != nil {
			if isTokenRejected(err) {
				return nil, "", auth.ErrInvalidToken
			}
			return nil, "", fmt.Errorf("failed to validate token with Mythic: %w", err)
		}
		return tokenServer, fingerprint, nil
	}

	operator, err := validateMythicToken(ctx, s.config, token)
	if err != nil {
		if isTokenRejected(err) {
			return nil, "", auth.ErrInvalidToken
		}
		return nil, "", fmt.Errorf("failed to validate token with Mythic: %w", err)
	}

	childCfg := *s.config
	childCfg.APIToken = token
	childCfg.Username = ""
	childCfg.Password = ""
	childCfg.HTTPAuthMode = config.HTTPAuthModeNone
	tokenServer, err = newServer(&childCfg, s.fileStore, false)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create token server: %w", err)
	}
	if operator != nil && operator.CurrentOperation != nil && operator.CurrentOperation.ID > 0 {
		tokenServer.mythicClient.SetCurrentOperation(operator.CurrentOperation.ID)
	}

	s.tokenServersMu.Lock()
	if existing := s.tokenServers[fingerprint]; existing != nil {
		s.tokenServersMu.Unlock()
		_ = tokenServer.Close()
		if err := existing.validateHTTPToken(ctx); err != nil {
			if isTokenRejected(err) {
				return nil, "", auth.ErrInvalidToken
			}
			return nil, "", fmt.Errorf("failed to validate token with Mythic: %w", err)
		}
		return existing, fingerprint, nil
	}
	if s.tokenServers == nil {
		s.tokenServers = make(map[string]*Server)
	}
	s.tokenServers[fingerprint] = tokenServer
	s.tokenServersMu.Unlock()

	return tokenServer, fingerprint, nil
}

// validateHTTPToken revalidates the client token with Mythic whoami. This runs
// on every authenticated MCP HTTP request so revoked tokens stop working even
// for an existing MCP session.
func (s *Server) validateHTTPToken(ctx context.Context) error {
	s.authMu.Lock()
	defer s.authMu.Unlock()

	if s.loggedOut {
		return mythic.ErrNotAuthenticated
	}
	if s.authBlockedErr != nil {
		return s.authBlockedErr
	}
	if s.mythicClient == nil || !s.mythicClient.IsAuthenticated() {
		return mythic.ErrNotAuthenticated
	}
	me, err := s.mythicClient.GetMe(ctx)
	if err != nil {
		return err
	}
	if me == nil {
		return fmt.Errorf("empty whoami response")
	}
	return nil
}

func validateMythicToken(ctx context.Context, baseCfg *config.Config, token string) (*mythic.Operator, error) {
	client, err := mythic.NewClient(&mythic.Config{
		ServerURL:     baseCfg.MythicURL,
		APIToken:      token,
		SSL:           baseCfg.SSL,
		SkipTLSVerify: baseCfg.SkipTLSVerify,
		Timeout:       baseCfg.Timeout,
	})
	if err != nil {
		return nil, err
	}
	defer client.Close()

	me, err := client.GetMe(ctx)
	if err != nil {
		return nil, err
	}
	if me == nil {
		return nil, fmt.Errorf("empty whoami response")
	}
	return me, nil
}

func isTokenRejected(err error) bool {
	if err == nil {
		return false
	}
	if isAuthFailure(err) {
		return true
	}
	// The GraphQL client surfaces HTTP status failures as generic errors, so
	// recognize the common Mythic authentication rejection forms explicitly.
	msg := strings.ToLower(err.Error())
	for _, marker := range []string{
		"status 401",
		"status 403",
		"401 unauthorized",
		"403 forbidden",
		"unauthorized",
		"forbidden",
		"invalid api token",
		"invalid token",
		"token revoked",
		"authentication failed",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}
