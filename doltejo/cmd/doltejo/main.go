package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"doltejo.org/doltejo/internal/auth"
	"doltejo.org/doltejo/internal/config"
	"doltejo.org/doltejo/internal/database"
	"doltejo.org/doltejo/internal/dolt"
	"doltejo.org/doltejo/internal/web"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// Parse command line flags
	configFile := flag.String("config", "config.yml", "Configuration file path")
	flag.Parse()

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
	doltService, err := dolt.New(cfg.Dolt.DataPath)
	if err != nil {
		log.Fatal("Failed to initialize Dolt service:", err)
	}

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

	// Load HTML templates
	router.LoadHTMLGlob(cfg.Server.TemplateDir + "/*")

	// Serve static files
	if cfg.Server.StaticDir != "" {
		router.Static("/static", cfg.Server.StaticDir)
	}

	// Setup routes
	webService.SetupRoutes(router)

	// Create HTTP server
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:    addr,
		Handler: router,
	}

	// Start server in a goroutine
	go func() {
		log.Printf("🌐 Doltejo server starting on %s", addr)
		log.Printf("📊 Database path: %s", cfg.Server.DatabasePath)
		log.Printf("🗄️  Dolt data path: %s", cfg.Dolt.DataPath)
		log.Printf("🔗 Visit: http://%s", addr)

		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("Failed to start server:", err)
		}
	}()

	// Wait for interrupt signal to gracefully shutdown the server
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("🛑 Shutting down Doltejo server...")

	// Give outstanding requests 30 seconds to complete
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("Server forced to shutdown:", err)
	}

	log.Println("✅ Doltejo server stopped")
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
