package web

import (
	"net/http"
	"strconv"
	"strings"

	"doltejo.org/doltejo/internal/auth"
	"doltejo.org/doltejo/internal/config"
	"doltejo.org/doltejo/internal/database"
	"doltejo.org/doltejo/internal/dolt"
	"github.com/gin-gonic/gin"
)

// Service handles web requests and responses
type Service struct {
	db            *database.Service
	dolt          *dolt.Service
	auth          *auth.Service
	configAuth    *auth.ConfigAuthService
	config        *config.Config
	useConfigAuth bool
}

// New creates a new web service with database-based authentication
func New(db *database.Service, doltService *dolt.Service, authService *auth.Service) *Service {
	return &Service{
		db:            db,
		dolt:          doltService,
		auth:          authService,
		useConfigAuth: false,
	}
}

// NewWithConfigAuth creates a new web service with config-based authentication
func NewWithConfigAuth(doltService *dolt.Service, configAuthService *auth.ConfigAuthService, cfg *config.Config) *Service {
	return &Service{
		dolt:          doltService,
		configAuth:    configAuthService,
		config:        cfg,
		useConfigAuth: true,
	}
}

// SetupRoutes configures all web routes
func (s *Service) SetupRoutes(router *gin.Engine) {
	// Initialize auth schema (only for database auth)
	if !s.useConfigAuth && s.auth != nil {
		if err := s.auth.InitSchema(); err != nil {
			panic("Failed to initialize auth schema: " + err.Error())
		}
	}

	// Add auth middleware to all routes
	router.Use(s.authMiddleware())

	// Public routes
	public := router.Group("/")
	{
		public.GET("/", s.handleHome)
		public.GET("/databases/:name", s.handleDatabasePage)
		public.GET("/databases/:name/tables/:table", s.handleTablePage)
		public.GET("/databases/:name/commits", s.handleCommitsPage)
		public.GET("/databases/:name/sql", s.handleSQLPage)
		public.POST("/databases/:name/sql", s.handleSQLQuery)
		public.GET("/login", s.handleLoginPage)
		public.POST("/login", s.handleLogin)
		public.GET("/logout", s.handleLogout)

		// Only add register routes for database auth
		if !s.useConfigAuth {
			public.GET("/register", s.handleRegisterPage)
			public.POST("/register", s.handleRegister)
		}
	}

	// API routes (require authentication)
	api := router.Group("/api")
	api.Use(s.requireAuth())
	{
		// Database management
		api.GET("/databases", s.handleListDatabases)
		api.POST("/databases", s.handleCreateDatabase)
		api.GET("/databases/:name", s.handleGetDatabase)
		api.DELETE("/databases/:name", s.handleDeleteDatabase)

		// Table operations
		api.GET("/databases/:name/tables", s.handleListTables)
		api.GET("/databases/:name/tables/:table", s.handleGetTable)

		// Commit operations
		api.POST("/databases/:name/commit", s.handleCommit)
		api.GET("/databases/:name/commits", s.handleListCommits)

		// SQL operations
		api.POST("/databases/:name/sql", s.handleSQLQueryAPI)

		// User management
		api.GET("/users/me", s.handleGetCurrentUser)
	}

	// Protected web routes (require authentication)
	protected := router.Group("/")
	protected.Use(s.requireAuth())
	{
		protected.GET("/dashboard", s.handleDashboard)
	}
}

// Helper functions
func (s *Service) redirectToLogin(c *gin.Context) {
	if isAPIRequest(c) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
	} else {
		c.Redirect(http.StatusFound, "/login")
	}
}

func isAPIRequest(c *gin.Context) bool {
	return strings.HasPrefix(c.Request.URL.Path, "/api/") ||
		c.GetHeader("Accept") == "application/json" ||
		c.GetHeader("Content-Type") == "application/json"
}

// Page handlers
func (s *Service) handleHome(c *gin.Context) {
	// For now, show test-db directly without authentication
	dbName := "test-db"

	// Get tables
	tables, err := s.dolt.GetTables(dbName)
	if err != nil {
		tables = []dolt.TableInfo{} // Empty if error
	}

	// Get recent commits
	commits, err := s.dolt.GetCommitHistory(dbName, 10)
	if err != nil {
		commits = []dolt.CommitInfo{} // Empty if error
	}

	// Check if database exists
	if len(tables) == 0 && len(commits) == 0 {
		c.HTML(http.StatusOK, "home.html", gin.H{
			"title": "Doltejo - Database Collaboration Platform",
			"error": "No test-db found. Please create one with: dolt init in data/databases/test-db/",
		})
		return
	}

	c.HTML(http.StatusOK, "database.html", gin.H{
		"title": dbName + " - Doltejo",
		"database": gin.H{
			"name":        dbName,
			"description": "Test database for Doltejo",
		},
		"tables":  tables,
		"commits": commits,
	})
}

func (s *Service) handleLoginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "login.html", gin.H{
		"title":           "Login - Doltejo",
		"use_config_auth": s.useConfigAuth,
	})
}

func (s *Service) handleRegisterPage(c *gin.Context) {
	c.HTML(http.StatusOK, "register.html", gin.H{
		"title": "Register - Doltejo",
	})
}

func (s *Service) handleDashboard(c *gin.Context) {
	userID := c.GetInt("user_id")
	username := c.GetString("username")

	// Get user's databases
	databases, err := s.db.ListUserDatabases(userID)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"title": "Error",
			"error": "Failed to load databases",
		})
		return
	}

	c.HTML(http.StatusOK, "dashboard.html", gin.H{
		"title":     "Dashboard - Doltejo",
		"username":  username,
		"databases": databases,
	})
}

func (s *Service) handleDatabasePage(c *gin.Context) {
	dbName := c.Param("name")

	// Get tables
	tables, err := s.dolt.GetTables(dbName)
	if err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found: " + err.Error(),
		})
		return
	}

	// Get recent commits
	commits, err := s.dolt.GetCommitHistory(dbName, 10)
	if err != nil {
		commits = []dolt.CommitInfo{} // Empty if error
	}

	c.HTML(http.StatusOK, "database.html", gin.H{
		"title": dbName + " - Doltejo",
		"database": gin.H{
			"name":        dbName,
			"description": "Dolt database",
		},
		"tables":  tables,
		"commits": commits,
	})
}

func (s *Service) handleTablePage(c *gin.Context) {
	dbName := c.Param("name")
	tableName := c.Param("table")

	// Get table data (limit to 100 rows for now)
	data, err := s.dolt.GetTableData(dbName, tableName, 100)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"title": "Error",
			"error": "Failed to load table data",
		})
		return
	}

	c.HTML(http.StatusOK, "table.html", gin.H{
		"title":    tableName + " - " + dbName + " - Doltejo",
		"database": dbName,
		"table":    tableName,
		"data":     data,
	})
}

func (s *Service) handleCommitsPage(c *gin.Context) {
	dbName := c.Param("name")

	// Get commit history
	commits, err := s.dolt.GetCommitHistory(dbName, 50)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error.html", gin.H{
			"title": "Error",
			"error": "Failed to load commit history",
		})
		return
	}

	c.HTML(http.StatusOK, "commits.html", gin.H{
		"title":    "Commits - " + dbName + " - Doltejo",
		"database": dbName,
		"commits":  commits,
	})
}

// Authentication handlers
func (s *Service) handleLogin(c *gin.Context) {
	var req struct {
		Username string `form:"username" json:"username" binding:"required"`
		Password string `form:"password" json:"password" binding:"required"`
	}

	if err := c.ShouldBind(&req); err != nil {
		if isAPIRequest(c) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		} else {
			c.HTML(http.StatusBadRequest, "login.html", gin.H{
				"title": "Login - Doltejo",
				"error": "Please fill in all fields",
			})
		}
		return
	}

	var token string
	var user interface{}
	var err error

	// Use appropriate auth service based on configuration
	if s.useConfigAuth {
		var configUser *auth.ConfigUser
		token, configUser, err = s.configAuth.Login(req.Username, req.Password)
		user = configUser
	} else {
		var dbUser *auth.User
		token, dbUser, err = s.auth.Login(req.Username, req.Password)
		user = dbUser
	}

	if err != nil {
		if isAPIRequest(c) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		} else {
			c.HTML(http.StatusUnauthorized, "login.html", gin.H{
				"title": "Login - Doltejo",
				"error": "Invalid username or password",
			})
		}
		return
	}

	// Set cookie for web requests
	c.SetCookie("auth_token", token, 24*3600, "/", "", false, true)

	if isAPIRequest(c) {
		c.JSON(http.StatusOK, gin.H{
			"token": token,
			"user":  user,
		})
	} else {
		c.Redirect(http.StatusFound, "/dashboard")
	}
}

func (s *Service) handleLogout(c *gin.Context) {
	// Clear the auth token cookie
	c.SetCookie("auth_token", "", -1, "/", "", false, true)

	if isAPIRequest(c) {
		c.JSON(http.StatusOK, gin.H{"message": "Logged out successfully"})
	} else {
		c.Redirect(http.StatusFound, "/")
	}
}

func (s *Service) handleRegister(c *gin.Context) {
	var req struct {
		Username string `form:"username" json:"username" binding:"required"`
		Email    string `form:"email" json:"email" binding:"required,email"`
		Password string `form:"password" json:"password" binding:"required,min=6"`
	}

	if err := c.ShouldBind(&req); err != nil {
		if isAPIRequest(c) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		} else {
			c.HTML(http.StatusBadRequest, "register.html", gin.H{
				"title": "Register - Doltejo",
				"error": "Please check your input",
			})
		}
		return
	}

	user, err := s.auth.Register(req.Username, req.Email, req.Password)
	if err != nil {
		if isAPIRequest(c) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		} else {
			c.HTML(http.StatusConflict, "register.html", gin.H{
				"title": "Register - Doltejo",
				"error": "Username or email already exists",
			})
		}
		return
	}

	if isAPIRequest(c) {
		c.JSON(http.StatusCreated, gin.H{"user": user})
	} else {
		c.Redirect(http.StatusFound, "/login")
	}
}

// API handlers
func (s *Service) handleListDatabases(c *gin.Context) {
	userID := c.GetInt("user_id")

	databases, err := s.db.ListUserDatabases(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list databases"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"databases": databases})
}

func (s *Service) handleCreateDatabase(c *gin.Context) {
	userID := c.GetInt("user_id")
	username := c.GetString("username")

	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		IsPublic    bool   `json:"is_public"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Create Dolt database
	if err := s.dolt.CreateDatabase(req.Name); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create database: " + err.Error()})
		return
	}

	// Create metadata
	dbMeta, err := s.db.CreateDatabaseMetadata(req.Name, req.Description, userID, req.IsPublic)
	if err != nil {
		// Clean up Dolt database on metadata failure
		s.dolt.DeleteDatabase(req.Name)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create database metadata"})
		return
	}

	// Log activity
	s.db.LogActivity(dbMeta.ID, userID, "create", "Database created by "+username)

	c.JSON(http.StatusCreated, gin.H{"database": dbMeta})
}

func (s *Service) handleGetDatabase(c *gin.Context) {
	dbName := c.Param("name")

	dbMeta, err := s.db.GetDatabaseMetadataByName(dbName)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Database not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"database": dbMeta})
}

func (s *Service) handleDeleteDatabase(c *gin.Context) {
	dbName := c.Param("name")
	userID := c.GetInt("user_id")

	// Check ownership
	dbMeta, err := s.db.GetDatabaseMetadataByName(dbName)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Database not found"})
		return
	}

	if dbMeta.OwnerID != userID && !c.GetBool("is_admin") {
		c.JSON(http.StatusForbidden, gin.H{"error": "Permission denied"})
		return
	}

	// Delete Dolt database
	if err := s.dolt.DeleteDatabase(dbName); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete database"})
		return
	}

	// Delete metadata
	if err := s.db.DeleteDatabaseMetadata(dbMeta.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete database metadata"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Database deleted successfully"})
}

func (s *Service) handleListTables(c *gin.Context) {
	dbName := c.Param("name")

	tables, err := s.dolt.GetTables(dbName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list tables"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"tables": tables})
}

func (s *Service) handleGetTable(c *gin.Context) {
	dbName := c.Param("name")
	tableName := c.Param("table")

	limit := 100
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 && l <= 1000 {
		limit = l
	}

	data, err := s.dolt.GetTableData(dbName, tableName, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get table data"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"table": tableName,
		"data":  data,
		"limit": limit,
	})
}

func (s *Service) handleCommit(c *gin.Context) {
	dbName := c.Param("name")
	userID := c.GetInt("user_id")
	username := c.GetString("username")

	var req struct {
		Message string `json:"message" binding:"required"`
		Email   string `json:"email"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Use user's email if not provided
	email := req.Email
	if email == "" {
		if user, err := s.auth.GetUserByID(userID); err == nil {
			email = user.Email
		}
	}

	// Commit changes
	if err := s.dolt.CommitChanges(dbName, req.Message, username, email); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit changes: " + err.Error()})
		return
	}

	// Log activity
	if dbMeta, err := s.db.GetDatabaseMetadataByName(dbName); err == nil {
		s.db.LogActivity(dbMeta.ID, userID, "commit", req.Message)
	}

	c.JSON(http.StatusOK, gin.H{"message": "Changes committed successfully"})
}

func (s *Service) handleListCommits(c *gin.Context) {
	dbName := c.Param("name")

	limit := 50
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 && l <= 200 {
		limit = l
	}

	commits, err := s.dolt.GetCommitHistory(dbName, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get commit history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"commits": commits,
		"limit":   limit,
	})
}

func (s *Service) handleGetCurrentUser(c *gin.Context) {
	userID := c.GetInt("user_id")

	user, err := s.auth.GetUserByID(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get user info"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"user": user})
}

// SQL Query handlers
func (s *Service) handleSQLPage(c *gin.Context) {
	dbName := c.Param("name")

	c.HTML(http.StatusOK, "sql.html", gin.H{
		"title":         "SQL Query - " + dbName + " - Doltejo",
		"database":      dbName,
		"authenticated": s.isAuthenticated(c),
	})
}

func (s *Service) handleSQLQuery(c *gin.Context) {
	dbName := c.Param("name")
	query := c.PostForm("query")

	if query == "" {
		c.HTML(http.StatusBadRequest, "sql.html", gin.H{
			"title":    "SQL Query - " + dbName + " - Doltejo",
			"database": dbName,
			"error":    "Query cannot be empty",
		})
		return
	}

	// Check if user is authenticated using middleware context
	isAuthenticated := s.isAuthenticated(c)

	// Execute query with restrictions for non-authenticated users
	result, err := s.executeSQL(dbName, query, isAuthenticated)
	if err != nil {
		c.HTML(http.StatusBadRequest, "sql.html", gin.H{
			"title":    "SQL Query - " + dbName + " - Doltejo",
			"database": dbName,
			"error":    err.Error(),
			"query":    query,
		})
		return
	}

	c.HTML(http.StatusOK, "sql.html", gin.H{
		"title":         "SQL Query - " + dbName + " - Doltejo",
		"database":      dbName,
		"query":         query,
		"result":        result,
		"authenticated": isAuthenticated,
	})
}

func (s *Service) handleSQLQueryAPI(c *gin.Context) {
	dbName := c.Param("name")

	var req struct {
		Query string `json:"query" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Authenticated users get full access
	result, err := s.executeSQL(dbName, req.Query, true)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"result": result,
		"query":  req.Query,
	})
}

// executeSQL wraps the Dolt service ExecuteSQL method
func (s *Service) executeSQL(dbName, query string, isAuthenticated bool) ([]map[string]interface{}, error) {
	return s.dolt.ExecuteSQL(dbName, query, isAuthenticated)
}

// authMiddleware validates JWT tokens and sets user context
func (s *Service) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Get token from cookie or Authorization header
		token := c.GetHeader("Authorization")
		if token == "" {
			if cookie, err := c.Cookie("auth_token"); err == nil {
				token = cookie
			}
		} else {
			// Remove "Bearer " prefix if present
			if len(token) > 7 && token[:7] == "Bearer " {
				token = token[7:]
			}
		}

		if token == "" {
			c.Next()
			return
		}

		// Validate token using appropriate auth service
		if s.useConfigAuth {
			claims, err := s.configAuth.ValidateToken(token)
			if err == nil {
				c.Set("authenticated", true)
				c.Set("username", claims.Username)
				c.Set("is_admin", claims.IsAdmin)
				c.Set("role", claims.Role)
			}
		} else {
			claims, err := s.auth.ValidateToken(token)
			if err == nil {
				c.Set("authenticated", true)
				c.Set("user_id", claims.UserID)
				c.Set("username", claims.Username)
				c.Set("is_admin", claims.IsAdmin)
			}
		}

		c.Next()
	}
}

// requireAuth middleware ensures user is authenticated
func (s *Service) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !s.isAuthenticated(c) {
			if isAPIRequest(c) {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			} else {
				c.Redirect(http.StatusFound, "/login")
			}
			c.Abort()
			return
		}
		c.Next()
	}
}

// requireAdmin middleware ensures user is authenticated and has admin role
func (s *Service) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !s.isAuthenticated(c) {
			if isAPIRequest(c) {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
			} else {
				c.Redirect(http.StatusFound, "/login")
			}
			c.Abort()
			return
		}

		if !s.isAdmin(c) {
			if isAPIRequest(c) {
				c.JSON(http.StatusForbidden, gin.H{"error": "Admin access required"})
			} else {
				c.HTML(http.StatusForbidden, "error.html", gin.H{
					"title": "Access Denied",
					"error": "Admin access required",
				})
			}
			c.Abort()
			return
		}
		c.Next()
	}
}

// Helper functions for authentication checks
func (s *Service) isAuthenticated(c *gin.Context) bool {
	authenticated, exists := c.Get("authenticated")
	return exists && authenticated.(bool)
}

func (s *Service) isAdmin(c *gin.Context) bool {
	isAdmin, exists := c.Get("is_admin")
	return exists && isAdmin.(bool)
}

func (s *Service) getUsername(c *gin.Context) string {
	username, exists := c.Get("username")
	if exists {
		return username.(string)
	}
	return ""
}

func (s *Service) getUserID(c *gin.Context) int {
	userID, exists := c.Get("user_id")
	if exists {
		return userID.(int)
	}
	return 0
}
