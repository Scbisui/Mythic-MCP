package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nbaertsch/Mythic-MCP/pkg/config"
	"github.com/nbaertsch/Mythic-MCP/pkg/logging"
	"github.com/nbaertsch/Mythic-MCP/pkg/server"
)

var (
	// Version is set via ldflags during build
	Version = "dev"
)

func main() {
	// Handle version command
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Printf("mythic-mcp version %s\n", Version)
		os.Exit(0)
	}

	// Load configuration
	cfg, err := config.LoadFromEnv()
	if err != nil {
		logging.Fatalf("Failed to load configuration: %v", err)
	}
	logging.Configure(cfg.LogLevel)

	// Auto-detect file vending base URL from HTTP listen address if not set
	if cfg.FileVendingEnabled && cfg.FileVendingBaseURL == "" {
		port := os.Getenv("MCP_HTTP_PORT")
		if port == "" {
			port = "3333"
		}
		httpAddr := os.Getenv("MCP_HTTP_ADDR")
		if httpAddr == "" {
			httpAddr = "0.0.0.0:" + port
		}
		cfg.FileVendingBaseURL = fmt.Sprintf("http://%s", httpAddr)
	}

	// Create server
	srv, err := server.NewServer(cfg)
	if err != nil {
		logging.Fatalf("Failed to create server: %v", err)
	}
	defer srv.Close()

	// Set up context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigChan
		logging.Infof("Received shutdown signal, stopping server...")
		cancel()
	}()

	// Choose transport based on MCP_TRANSPORT env var (default: "http")
	transport := os.Getenv("MCP_TRANSPORT")
	if transport == "" {
		transport = "http"
	}

	switch transport {
	case "stdio":
		if cfg.HTTPAuthMode == config.HTTPAuthModeMythicToken {
			logging.Fatalf("MCP_HTTP_AUTH_MODE=%s requires MCP_TRANSPORT=http", config.HTTPAuthModeMythicToken)
		}
		// Legacy: Run over stdio (for local/CLI use)
		logging.Infof("Starting Mythic MCP Server (stdio transport)...")
		if err := srv.Run(ctx, &mcp.StdioTransport{}); err != nil {
			logging.Fatalf("Server error: %v", err)
		}

	case "http":
		// API token mode is ready immediately without login. Credentials mode
		// authenticates on first use or via mythic_login.

		// Determine listen address
		addr := os.Getenv("MCP_HTTP_ADDR")
		if addr == "" {
			port := os.Getenv("MCP_HTTP_PORT")
			if port == "" {
				port = "3333"
			}
			addr = "0.0.0.0:" + port
		}

		// Create Streamable HTTP handler (MCP 2025-03-26 spec)
		mcpHandler, err := srv.MCPHTTPHandler()
		if err != nil {
			logging.Fatalf("Failed to configure MCP HTTP authentication: %v", err)
		}

		mux := http.NewServeMux()
		mux.Handle("/mcp", mcpHandler)

		// File vending download endpoint
		if fs := srv.FileStore(); fs != nil {
			mux.HandleFunc("/download/", fs.ServeDownload)
			logging.Infof("File vending enabled — download endpoint: /download/{file_id}?token=...")
		}

		// Health check endpoint
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		})

		httpServer := &http.Server{
			Addr:    addr,
			Handler: mux,
		}

		// Graceful shutdown
		go func() {
			<-ctx.Done()
			logging.Infof("Shutting down HTTP server...")
			httpServer.Close()
		}()

		logging.Infof("Starting Mythic MCP Server (HTTP transport) on %s", addr)
		logging.Infof("  Authentication: %s", srv.AuthModeDescription())
		logging.Infof("  MCP endpoint:    http://%s/mcp", addr)
		logging.Infof("  Health check:    http://%s/healthz", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logging.Fatalf("HTTP server error: %v", err)
		}

	default:
		logging.Fatalf("Unknown MCP_TRANSPORT=%q (supported: http, stdio)", transport)
	}

	logging.Infof("Server stopped")
}
