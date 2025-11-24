package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"doltejo.org/doltejo/internal/auth"
	"doltejo.org/doltejo/internal/clone"
	"doltejo.org/doltejo/internal/config"
	"doltejo.org/doltejo/internal/database"
	"doltejo.org/doltejo/internal/dolt"
	"doltejo.org/doltejo/internal/web"
	webpkg "doltejo.org/doltejo/web"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// Parse command line flags
	configFile := flag.String("config", "config.yml", "Configuration file path")
	flag.Parse()

	// Handle PID-based restart mechanism
	if err := handlePIDFile(); err != nil {
		log.Fatal("PID file error:", err)
	}

	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found: %v", err)
	}

	// Load configuration
	cfg, err := config.LoadConfig(*configFile)
	if err != nil {
		log.Printf("Warning: Failed to load config from %s: %v", *configFile, err)
		log.Println("Using default configuration. Run 'doltejo-admin generate-config' to create a config file.")
		cfg = config.DefaultConfig()
	}

	// Override config with environment variables if present
	if port := os.Getenv("PORT"); port != "" {
		cfg.Server.Port = parsePort(port)
	}
	if dbPath := os.Getenv("DATABASE_PATH"); dbPath != "" {
		cfg.Server.DatabasePath = dbPath
	}
	if doltDataPath := os.Getenv("DOLT_DATA_PATH"); doltDataPath != "" {
		cfg.Dolt.DataPath = doltDataPath
	}
	if jwtSecret := os.Getenv("JWT_SECRET"); jwtSecret != "" {
		cfg.Server.JWTSecret = jwtSecret
	}

	// Initialize services
	log.Println("🚀 Starting Doltejo...")
	log.Printf("📋 Using config: %s", *configFile)
	log.Printf("🔐 Auth method: %s", cfg.Auth.Method)

	// Initialize Dolt service
	doltService, err := dolt.New(cfg.Dolt.DataPath, cfg)
	if err != nil {
		log.Fatal("Failed to initialize Dolt service:", err)
	}

	// User Dolt servers will be started on-demand when clone requests are made
	log.Println("🗄️  Dolt user servers will start on-demand for clone operations")

	// Always use database-based authentication
	db, err := database.New(cfg.Server.DatabasePath)
	if err != nil {
		log.Fatal("Failed to initialize database:", err)
	}
	defer db.Close()

	// If using config auth, populate database from config
	if cfg.Auth.Method == "config" {
		if err := db.PopulateUsersFromConfig(cfg); err != nil {
			log.Fatal("Failed to populate users from config:", err)
		}
	}

	// Sync existing filesystem databases into metadata database
	if err := db.SyncFilesystemDatabases(doltService); err != nil {
		log.Printf("Warning: Failed to sync filesystem databases: %v", err)
	}

	dbAuthService := auth.New(cfg.Server.JWTSecret, db.GetDB())
	webService := web.New(db, doltService, dbAuthService, cfg)

	// Set up Gin router
	if getEnv("GIN_MODE", "debug") == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.Default()

	// Load HTML templates from embedded filesystem
	tmpl, err := webpkg.GetTemplates()
	if err != nil {
		log.Fatalf("Failed to load templates: %v", err)
	}
	router.SetHTMLTemplate(tmpl)

	// Serve static files (if any exist)
	if cfg.Server.StaticDir != "" {
		router.Static("/static", cfg.Server.StaticDir)
	}

	// Setup routes
	webService.SetupRoutes(router)

	// Create web server (port 3001)
	webAddr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port+1)
	webSrv := &http.Server{
		Addr:    webAddr,
		Handler: router,
	}

	// Create clone proxy server (port 3000)
	cloneProxy := clone.NewProxyServer(cfg, doltService)

	var wg sync.WaitGroup

	// Start web server in a goroutine
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("🌐 Doltejo web server starting on %s", webAddr)
		log.Printf("📊 Database path: %s", cfg.Server.DatabasePath)
		log.Printf("🗄️  Dolt data path: %s", cfg.Dolt.DataPath)
		log.Printf("🔗 Visit: http://localhost:3001")

		if err := webSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("Web server error: %v", err)
		}
	}()

	// Start clone proxy server in a goroutine
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("🔗 Clone from: http://localhost:3000/clone/<username>/<database>")

		if err := cloneProxy.Start(); err != nil {
			log.Printf("Clone proxy error: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shutdown the servers
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("🛑 Shutting down Doltejo servers...")

	// Stop all user Dolt servers if running
	if cfg.Dolt.RemoteAPI.Enabled {
		if err := doltService.StopAllUserServers(); err != nil {
			log.Printf("⚠️  Warning: Error stopping user Dolt servers: %v", err)
		}
	}

	// Give outstanding requests 30 seconds to complete
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Shutdown both servers concurrently
	var shutdownWg sync.WaitGroup

	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		if err := webSrv.Shutdown(ctx); err != nil {
			log.Printf("Web server forced to shutdown: %v", err)
		}
	}()

	shutdownWg.Add(1)
	go func() {
		defer shutdownWg.Done()
		if err := cloneProxy.Stop(ctx); err != nil {
			log.Printf("Clone proxy forced to shutdown: %v", err)
		}
	}()

	shutdownWg.Wait()
	log.Println("✅ Doltejo servers stopped")

	// Remove PID file on clean shutdown
	removePIDFile()
}

// handlePIDFile manages the PID file for restart functionality
func handlePIDFile() error {
	pidFile := "doltejo.pid"

	// Check if PID file exists
	if _, err := os.Stat(pidFile); err == nil {
		// Read existing PID
		pidBytes, err := os.ReadFile(pidFile)
		if err != nil {
			return fmt.Errorf("failed to read PID file: %w", err)
		}

		pid, err := strconv.Atoi(string(pidBytes))
		if err == nil && pid > 0 {
			// Try to kill existing process
			if process, err := os.FindProcess(pid); err == nil {
				log.Printf("🔄 Found existing Doltejo process (PID: %d), attempting to stop it...", pid)

				// Send SIGTERM first for graceful shutdown
				if err := process.Signal(syscall.SIGTERM); err == nil {
					// Wait a bit for graceful shutdown
					time.Sleep(2 * time.Second)

					// Check if process still exists
					if err := process.Signal(syscall.Signal(0)); err == nil {
						log.Printf("🔨 Process still running, sending SIGKILL...")
						process.Kill()
						time.Sleep(1 * time.Second)
					}
				} else {
					// Process might already be dead, that's fine
					log.Printf("🔄 Previous process already stopped")
				}
			}
		}

		// Remove old PID file
		os.Remove(pidFile)
	}

	// Write current PID
	currentPID := os.Getpid()
	pidContent := fmt.Sprintf("%d", currentPID)

	if err := os.WriteFile(pidFile, []byte(pidContent), 0644); err != nil {
		return fmt.Errorf("failed to write PID file: %w", err)
	}

	log.Printf("🆔 Started Doltejo with PID: %d", currentPID)
	return nil
}

// removePIDFile removes the PID file on shutdown
func removePIDFile() {
	pidFile := "doltejo.pid"
	if err := os.Remove(pidFile); err != nil && !os.IsNotExist(err) {
		log.Printf("⚠️  Warning: Failed to remove PID file: %v", err)
	} else {
		log.Printf("🧹 Removed PID file")
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parsePort(portStr string) int {
	if port := 0; port > 0 && port <= 65535 {
		if _, err := fmt.Sscanf(portStr, "%d", &port); err == nil {
			return port
		}
	}
	return 3000
}
