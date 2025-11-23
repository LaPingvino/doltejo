package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"doltejo.org/doltejo/internal/auth"
	"doltejo.org/doltejo/internal/database"
	"doltejo.org/doltejo/internal/dolt"
	"doltejo.org/doltejo/internal/web"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found: %v", err)
	}

	// Get configuration from environment
	port := getEnv("PORT", "3000")
	dbPath := getEnv("DATABASE_PATH", "./data/doltejo.db")
	doltDataPath := getEnv("DOLT_DATA_PATH", "./data/databases")
	jwtSecret := getEnv("JWT_SECRET", "your-secret-key-change-in-production")

	// Initialize services
	log.Println("🚀 Starting Doltejo...")

	// Initialize database
	db, err := database.New(dbPath)
	if err != nil {
		log.Fatal("Failed to initialize database:", err)
	}
	defer db.Close()

	// Initialize Dolt service
	doltService, err := dolt.New(doltDataPath)
	if err != nil {
		log.Fatal("Failed to initialize Dolt service:", err)
	}

	// Initialize auth service
	authService := auth.New(jwtSecret, db.GetDB())

	// Initialize web service
	webService := web.New(db, doltService, authService)

	// Set up Gin router
	if getEnv("GIN_MODE", "debug") == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.Default()

	// Load HTML templates
	router.LoadHTMLGlob("web/templates/*")

	// Serve static files
	router.Static("/static", "./web/static")

	// Setup routes
	webService.SetupRoutes(router)

	// Create HTTP server
	srv := &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	// Start server in a goroutine
	go func() {
		log.Printf("🌐 Doltejo server starting on port %s", port)
		log.Printf("📊 Database path: %s", dbPath)
		log.Printf("🗄️  Dolt data path: %s", doltDataPath)
		log.Printf("🔗 Visit: http://localhost:%s", port)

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
