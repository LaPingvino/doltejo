package clone

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"doltejo.org/doltejo/internal/config"
	"doltejo.org/doltejo/internal/dolt"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

// ProxyServer handles clone requests outside of Gin framework
// This is necessary because gRPC over HTTP/2 is incompatible with HTTP frameworks
type ProxyServer struct {
	config  *config.Config
	doltSvc *dolt.Service
	server  *http.Server
	mux     *http.ServeMux
}

// NewProxyServer creates a new clone proxy server
func NewProxyServer(cfg *config.Config, doltSvc *dolt.Service) *ProxyServer {
	mux := http.NewServeMux()

	proxy := &ProxyServer{
		config:  cfg,
		doltSvc: doltSvc,
		mux:     mux,
	}

	// Setup routes
	proxy.setupRoutes()

	// Create HTTP/2 compatible server
	h2s := &http2.Server{}
	handler := h2c.NewHandler(mux, h2s)

	proxy.server = &http.Server{
		Addr:    ":3000",
		Handler: handler,
		// Optimize for gRPC
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	return proxy
}

// setupRoutes configures the HTTP routes for clone operations
func (p *ProxyServer) setupRoutes() {
	// Handle clone operations: /clone/username/database
	p.mux.HandleFunc("/clone/", p.handleClone)

	// Health check endpoint
	p.mux.HandleFunc("/health", p.handleHealth)

	// Default handler for unsupported paths
	p.mux.HandleFunc("/", p.handleNotSupported)
}

// handleClone processes clone requests and proxies to appropriate Dolt server
func (p *ProxyServer) handleClone(w http.ResponseWriter, r *http.Request) {
	// Extract path: /clone/username/database/...
	path := strings.TrimPrefix(r.URL.Path, "/clone/")
	parts := strings.Split(path, "/")

	if len(parts) < 2 {
		http.Error(w, "Invalid clone path. Expected: /clone/username/database", http.StatusBadRequest)
		return
	}

	username := parts[0]
	database := parts[1]

	// Validate database exists
	dbPath := filepath.Join(p.config.Dolt.DataPath, username, database)
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		http.Error(w, fmt.Sprintf("Database %s/%s not found", username, database), http.StatusNotFound)
		return
	}

	// Get or start user's Dolt server
	server, err := p.doltSvc.GetUserServer(username, "0.0.0.0", false)
	if err != nil {
		log.Printf("Failed to start server for user %s: %v", username, err)
		http.Error(w, fmt.Sprintf("Failed to start server: %v", err), http.StatusInternalServerError)
		return
	}

	// Wait for server to be ready with retry logic
	if err := p.waitForServer(server.Port, 5*time.Second); err != nil {
		log.Printf("Server for user %s not ready after startup: %v", username, err)
		http.Error(w, fmt.Sprintf("Server not ready: %v", err), http.StatusServiceUnavailable)
		return
	}

	// Create target URL for the user's Dolt server
	targetURL := fmt.Sprintf("http://127.0.0.1:%d", server.Port)
	target, err := url.Parse(targetURL)
	if err != nil {
		http.Error(w, "Invalid target URL", http.StatusInternalServerError)
		return
	}

	// Create reverse proxy
	proxy := httputil.NewSingleHostReverseProxy(target)

	// Configure transport for gRPC over HTTP/2
	transport := &http.Transport{
		MaxIdleConns:       10,
		IdleConnTimeout:    30 * time.Second,
		DisableCompression: true, // Critical for gRPC
		ForceAttemptHTTP2:  true, // Enable HTTP/2
	}

	// Configure HTTP/2 support
	if err := http2.ConfigureTransport(transport); err != nil {
		log.Printf("Failed to configure HTTP/2 transport: %v", err)
	}

	proxy.Transport = transport

	// Calculate forward path outside the Director function
	forwardPath := "/" + database
	if len(parts) > 2 {
		forwardPath += "/" + strings.Join(parts[2:], "/")
	}

	// Modify request for forwarding to Dolt server
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = target.Scheme
		req.URL.Host = target.Host

		// Forward only the database path and beyond
		// /clone/admin/test-db/some/path -> /test-db/some/path
		req.URL.Path = forwardPath
		req.URL.RawPath = forwardPath

		// Set proper headers for gRPC
		if req.Header.Get("User-Agent") == "" {
			req.Header.Set("User-Agent", "doltejo-clone-proxy")
		}

		// Forward client information
		if clientIP := getClientIP(req); clientIP != "" {
			req.Header.Set("X-Forwarded-For", clientIP)
		}
		req.Header.Set("X-Forwarded-Proto", "http")
		req.Header.Set("X-Forwarded-Host", req.Host)

		// Preserve important gRPC headers
		req.Header.Set("X-Doltejo-User", username)
		req.Header.Set("X-Doltejo-Database", database)
	}

	// Custom error handler
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("Proxy error for %s: %v", r.URL.Path, err)
		http.Error(w, fmt.Sprintf("Clone proxy error: %v", err), http.StatusBadGateway)
	}

	// Log the request
	log.Printf("Proxying clone request: %s -> %s%s", r.URL.Path, targetURL, forwardPath)

	// Execute the proxy
	proxy.ServeHTTP(w, r)
}

// handleHealth provides a health check endpoint
func (p *ProxyServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `{"status":"healthy","service":"doltejo-clone-proxy","timestamp":"%s"}`, time.Now().UTC().Format(time.RFC3339))
}

// handleNotSupported handles requests to unsupported paths
func (p *ProxyServer) handleNotSupported(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "Doltejo Clone Proxy Server\nUse: /clone/username/database\nHealth: /health\n")
		return
	}

	http.Error(w, fmt.Sprintf("Path not supported by clone proxy: %s", r.URL.Path), http.StatusNotFound)
}

// Start starts the clone proxy server
func (p *ProxyServer) Start() error {
	log.Printf("🔗 Clone proxy server starting on %s", p.server.Addr)
	log.Printf("🔗 Clone URLs: http://localhost:3000/clone/<username>/<database>")

	if err := p.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("clone proxy server failed: %w", err)
	}
	return nil
}

// Stop gracefully stops the clone proxy server
func (p *ProxyServer) Stop(ctx context.Context) error {
	log.Printf("🔗 Stopping clone proxy server...")
	return p.server.Shutdown(ctx)
}

// getClientIP extracts the real client IP from the request
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header first
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// Fall back to RemoteAddr
	ip := r.RemoteAddr
	if colon := strings.LastIndex(ip, ":"); colon != -1 {
		ip = ip[:colon]
	}
	return ip
}

// waitForServer waits for a server to be ready on the specified port
func (p *ProxyServer) waitForServer(port int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if err == nil {
			conn.Close()
			log.Printf("Server on port %d is ready", port)
			return nil
		}

		// Wait a bit before retrying
		time.Sleep(50 * time.Millisecond)
	}

	return fmt.Errorf("server on port %d not ready within %v", port, timeout)
}
