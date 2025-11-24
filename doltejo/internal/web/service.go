package web

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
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
	db     *database.Service
	dolt   *dolt.Service
	auth   *auth.Service
	config *config.Config
}

// New creates a new web service
func New(db *database.Service, doltService *dolt.Service, authService *auth.Service, cfg *config.Config) *Service {
	return &Service{
		db:     db,
		dolt:   doltService,
		auth:   authService,
		config: cfg,
	}
}

// SetupRoutes configures all web routes
func (s *Service) SetupRoutes(router *gin.Engine) {
	// Initialize auth schema
	if err := s.auth.InitSchema(); err != nil {
		panic("Failed to initialize auth schema: " + err.Error())
	}

	// Add auth middleware to all routes
	router.Use(s.authMiddleware())

	// Public routes
	public := router.Group("/")
	{
		public.GET("/", s.handleHome)
		public.GET("/users", s.handleUsersDirectory)
		public.GET("/users/:username", s.handleUserPage)
		public.GET("/users/:username/:database", s.handleDatabasePage)
		public.GET("/users/:username/:database/tables", s.handleDatabaseTablesPage)
		public.GET("/users/:username/:database/tables/:table", s.handleTablePage)
		public.POST("/users/:username/:database/tables/:table", s.handleTablePage)
		public.GET("/users/:username/:database/commits", s.handleCommitsPage)
		public.GET("/users/:username/:database/branches", s.handleDatabaseBranchesPage)
		public.GET("/users/:username/:database/status", s.handleDatabaseStatusPage)
		public.GET("/users/:username/:database/sql", s.handleSQLPage)
		// public.GET("/api/column/:username/:database/:table/:column", s.handleGetColumnDetails) // TODO: implement
		public.POST("/users/:username/:database/sql", s.handleSQLQuery)
		public.GET("/login", s.handleLoginPage)
		public.POST("/login", s.handleLogin)
		public.GET("/logout", s.handleLogout)

		// Only add register routes if registration is enabled
		if s.config.Auth.AllowRegistration {
			public.GET("/register", s.handleRegisterPage)
			public.POST("/register", s.handleRegister)
		}

		// Clone operations now handled by Caddy - no longer needed here
		// public.Any("/clone/*path", s.handleCloneProxy)
	}

	// Public API routes (no authentication required for read-only operations)
	publicAPI := router.Group("/api")
	{
		// Database management - read only
		publicAPI.GET("/databases", s.handleListDatabases)
		publicAPI.GET("/users/:username/:database", s.handleGetDatabase)

		// Table operations - read only
		publicAPI.GET("/users/:username/:database/tables", s.handleAPIListTables)
		publicAPI.GET("/users/:username/:database/tables/:table", s.handleGetTable)

		// Commit operations - read only
		publicAPI.GET("/users/:username/:database/commits", s.handleAPIListCommits)
		publicAPI.GET("/users/:username/:database/commits/:hash", s.handleGetCommit)
		publicAPI.GET("/users/:username/:database/commits/:hash/diff", s.handleGetCommitDiff)

		// Branch operations - read only
		publicAPI.GET("/users/:username/:database/branches", s.handleListBranches)

		// Status operations - read only
		publicAPI.GET("/users/:username/:database/status", s.handleGetStatus)
	}

	// Protected API routes (require authentication)
	protectedAPI := router.Group("/api", s.requireAuth())
	{
		// Database management - write operations
		protectedAPI.POST("/databases", s.handleCreateDatabase)
		protectedAPI.DELETE("/users/:username/:database", s.handleDeleteDatabase)

		// Commit operations - write operations
		protectedAPI.POST("/users/:username/:database/commit", s.handleCommit)

		// Branch operations - write operations
		protectedAPI.POST("/users/:username/:database/branches", s.handleCreateBranch)
		protectedAPI.POST("/users/:username/:database/branches/:branch/checkout", s.handleSwitchBranch)

		// SQL operations - potentially write operations
		protectedAPI.POST("/users/:username/:database/sql", s.handleExecuteSQL)

		// User management
		protectedAPI.GET("/users/me", s.handleGetCurrentUser)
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
	// Check if user is authenticated
	authenticated := s.isAuthenticated(c)

	// If authenticated, redirect to dashboard
	if authenticated {
		c.Redirect(http.StatusFound, "/dashboard")
		return
	}

	// Show home page for unauthenticated users
	// If user is authenticated, redirect to dashboard
	if s.isAuthenticated(c) {
		c.Redirect(http.StatusFound, "/dashboard")
		return
	}

	c.HTML(http.StatusOK, "home.html", gin.H{
		"title":              "Doltejo - Database Collaboration Platform",
		"allow_registration": s.config.Auth.AllowRegistration,
	})
}

func (s *Service) handleLoginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "login.html", gin.H{
		"title":              "Login - Doltejo",
		"allow_registration": s.config.Auth.AllowRegistration,
	})
}

func (s *Service) handleRegisterPage(c *gin.Context) {
	c.HTML(http.StatusOK, "base.html", gin.H{
		"title": "Register - Doltejo",
	})
}

func (s *Service) handleDashboard(c *gin.Context) {
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Get current user's databases from filesystem
	userDatabases, err := s.getUserDatabasesFromFilesystem(currentUsername, true)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "base.html", gin.H{
			"title": "Error",
			"error": "Failed to load databases",
		})
		return
	}

	c.HTML(http.StatusOK, "dashboard.html", gin.H{
		"title":         "Dashboard - Doltejo",
		"username":      currentUsername,
		"authenticated": isAuthenticated,
		"databases":     userDatabases,
	})
}

func (s *Service) handleUsersDirectory(c *gin.Context) {
	// Get all users from the database
	users, err := s.getAllUsers()
	if err != nil {
		c.HTML(http.StatusInternalServerError, "base.html", gin.H{
			"title": "Error",
			"error": "Failed to load users",
		})
		return
	}

	// Calculate total databases
	totalDatabases := 0
	for _, user := range users {
		if dbCount, ok := user["db_count"].(int); ok {
			totalDatabases += dbCount
		}
	}

	c.HTML(http.StatusOK, "users.html", gin.H{
		"title":           "Users - Doltejo",
		"users":           users,
		"total_databases": totalDatabases,
		"authenticated":   s.isAuthenticated(c),
		"username":        s.getUsername(c),
	})
}

func (s *Service) handleUserPage(c *gin.Context) {
	profileUsername := c.Param("username")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)
	isOwnPage := isAuthenticated && currentUsername == profileUsername

	// Get user's public databases from filesystem
	// Only show private databases if it's the user's own page
	showPrivate := isOwnPage
	userDatabases, err := s.getUserDatabasesFromFilesystem(profileUsername, showPrivate)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "base.html", gin.H{
			"title": "Error",
			"error": "Failed to load databases",
		})
		return
	}

	// Use a user profile template
	title := profileUsername + " - Doltejo"

	c.HTML(http.StatusOK, "user.html", gin.H{
		"title":         title,
		"username":      profileUsername,
		"current_user":  currentUsername,
		"is_own_page":   isOwnPage,
		"authenticated": isAuthenticated,
		"databases":     userDatabases,
	})
}

func (s *Service) handleDatabasePage(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")

	// Redirect to tables tab by default
	c.Redirect(http.StatusFound, fmt.Sprintf("/users/%s/%s/tables", profileUsername, dbName))
}

// getNavigationData returns common data needed for database navigation
func (s *Service) getNavigationData(userDbPath string) (gin.H, error) {
	tables, _ := s.dolt.GetTables(userDbPath)
	// Get commit count instead of full history for performance
	commitCount, _ := s.dolt.GetCommitCount(userDbPath)
	branches, _ := s.dolt.GetBranches(userDbPath)
	status, _ := s.dolt.GetDoltStatus(userDbPath)

	// Get current branch
	currentBranch := "main"
	for _, branch := range branches {
		if branch.IsCurrent {
			currentBranch = branch.Name
			break
		}
	}

	// Check if there are changes
	hasChanges := false
	if statusValue, exists := status["has_changes"]; exists {
		if changesVal, ok := statusValue.(bool); ok {
			hasChanges = changesVal
		}
	}

	return gin.H{
		"tables":         tables,
		"commit_count":   commitCount,
		"branches":       branches,
		"status":         status,
		"current_branch": currentBranch,
		"has_changes":    hasChanges,
	}, nil
}

func (s *Service) handleTablePage(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	tableName := c.Param("table")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.HTML(http.StatusNotFound, "base.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found or access denied",
		})
		return
	}

	// Handle POST request (SQL query execution)
	if c.Request.Method == "POST" {
		s.handleTableQuery(c)
		return
	}

	// GET request - show default table view
	userDbPath := profileUsername + "/" + dbName
	commitHash := c.Query("commit")

	var result *dolt.TableResult
	var err error
	var title string

	if commitHash != "" {
		result, err = s.dolt.GetTableDataAtCommit(userDbPath, tableName, commitHash, 100)
		title = tableName + " @ " + commitHash[:8] + " - " + dbName + " - " + profileUsername + " - Doltejo"
	} else {
		result, err = s.dolt.GetTableData(userDbPath, tableName, 100)
		title = tableName + " - " + dbName + " - " + profileUsername + " - Doltejo"
	}

	templateData := gin.H{
		"title":          title,
		"database":       dbName,
		"database_owner": profileUsername,
		"table":          tableName,
		"headers":        []string{},
		"rows":           [][]interface{}{},
		"data":           []map[string]interface{}{},
		"authenticated":  isAuthenticated,
		"username":       currentUsername,
		"sql_query":      "", // No custom query for default view
		"query_error":    nil,
		"limit":          100,
	}

	if err != nil {
		templateData["query_error"] = err.Error()
	} else if result != nil {
		templateData["headers"] = result.Headers
		templateData["rows"] = result.Rows
		templateData["data"] = result.Data
	}

	// Add commit info if viewing historical data
	if commitHash != "" {
		templateData["commit"] = commitHash
		templateData["commit_short"] = commitHash[:8]
		templateData["is_historical"] = true
	}

	c.HTML(http.StatusOK, "table.html", templateData)
}

func (s *Service) handleTableQuery(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	tableName := c.Param("table")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	query := c.PostForm("query")
	commitHash := c.Query("commit")

	// Parse limit parameter
	limit := 100
	if l, err := strconv.Atoi(c.PostForm("limit")); err == nil && l > 0 && l <= 1000 {
		limit = l
	}

	userDbPath := profileUsername + "/" + dbName

	templateData := gin.H{
		"title":          tableName + " - " + dbName + " - " + profileUsername + " - Doltejo",
		"database":       dbName,
		"database_owner": profileUsername,
		"table":          tableName,
		"authenticated":  isAuthenticated,
		"username":       currentUsername,
		"sql_query":      query,
		"limit":          limit,
		"query_error":    nil,
	}

	// Add commit info if viewing historical data
	if commitHash != "" {
		templateData["commit"] = commitHash
		templateData["commit_short"] = commitHash[:8]
		templateData["is_historical"] = true
	}

	if query == "" {
		templateData["query_error"] = "Query cannot be empty"
		templateData["data"] = []map[string]interface{}{}
		c.HTML(http.StatusBadRequest, "table.html", templateData)
		return
	}

	// Execute the SQL query
	var data []map[string]interface{}
	var err error

	var result *dolt.TableResult
	if commitHash != "" {
		// For historical queries, we need to use the ExecuteSQL method with AS OF syntax
		historicalQuery := query
		if !strings.Contains(strings.ToUpper(query), "AS OF") {
			// Add AS OF clause if not present
			historicalQuery = strings.Replace(query, tableName, fmt.Sprintf("`%s` AS OF '%s'", tableName, commitHash), 1)
		}
		result, err = s.executeSQL(userDbPath, historicalQuery, isAuthenticated)
	} else {
		result, err = s.executeSQL(userDbPath, query, isAuthenticated)
	}

	if result != nil {
		data = result.Data
		templateData["headers"] = result.Headers
		templateData["rows"] = result.Rows
	}

	if err != nil {
		templateData["query_error"] = err.Error()
		templateData["data"] = []map[string]interface{}{}
		templateData["headers"] = []string{}
		templateData["rows"] = [][]interface{}{}
		c.HTML(http.StatusBadRequest, "table.html", templateData)
		return
	}

	templateData["data"] = data
	c.HTML(http.StatusOK, "table.html", templateData)
}

func (s *Service) handleCommitsPage(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.HTML(http.StatusNotFound, "base.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found or access denied",
		})
		return
	}

	// Get database path and navigation data
	userDbPath := profileUsername + "/" + dbName
	commitHash := c.Query("commit")

	// Get navigation data (without commits - we'll load them separately)
	navData, err := s.getNavigationData(userDbPath)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "base.html", gin.H{
			"title": "Error",
			"error": "Failed to load database information",
		})
		return
	}

	// Load commits specifically for the commits page
	commits, err := s.dolt.GetCommitHistory(userDbPath, 50)
	if err != nil {
		commits = []dolt.CommitInfo{} // Empty on error
	}
	navData["commits"] = commits

	// Generate clone information
	isPublic := true
	cloneInfo := s.dolt.GetCloneInfo(userDbPath, isPublic)

	// Prepare title and database info
	title := "Commits - " + dbName + " - " + profileUsername + " - Doltejo"
	databaseInfo := gin.H{
		"name":        dbName,
		"owner":       profileUsername,
		"branch":      navData["current_branch"],
		"has_changes": navData["has_changes"],
	}

	// Add commit info if viewing historical context
	if commitHash != "" {
		title = dbName + " @ " + commitHash[:8] + " - Commits - " + profileUsername + " - Doltejo"
		databaseInfo["commit"] = commitHash
		databaseInfo["commit_short"] = commitHash[:8]
		databaseInfo["is_historical"] = true
	}

	c.HTML(http.StatusOK, "database.html", gin.H{
		"title":         title,
		"database":      databaseInfo,
		"tables":        navData["tables"],
		"commits":       navData["commits"],
		"branches":      navData["branches"],
		"authenticated": isAuthenticated,
		"username":      currentUsername,
		"active_tab":    "commits",
		"clone_info":    cloneInfo,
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

	// Use database authentication
	token, user, err := s.auth.Login(req.Username, req.Password)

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
			c.HTML(http.StatusBadRequest, "base.html", gin.H{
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
			c.HTML(http.StatusConflict, "base.html", gin.H{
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
	username := s.getUsername(c)

	// Only allow creating databases for your own user account
	if !s.isAuthenticated(c) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication required"})
		return
	}

	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		IsPublic    bool   `json:"is_public"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Create user-specific database path
	userDbPath := username + "/" + req.Name

	// Create Dolt database in user directory
	if err := s.dolt.CreateDatabase(userDbPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create database: " + err.Error()})
		return
	}

	// Return success with database info
	c.JSON(http.StatusCreated, gin.H{
		"database": map[string]interface{}{
			"name":        req.Name,
			"description": req.Description,
			"path":        userDbPath,
		},
	})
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

func (s *Service) handleAPIListTables(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	userDbPath := profileUsername + "/" + dbName
	tables, err := s.dolt.GetTables(userDbPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list tables"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"tables": tables})
}

// Legacy handler for backward compatibility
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

	result, err := s.dolt.GetTableData(dbName, tableName, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"headers": result.Headers,
		"rows":    result.Rows,
		"data":    result.Data,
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

func (s *Service) handleAPIListCommits(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	limit := 50
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 && l <= 200 {
		limit = l
	}

	userDbPath := profileUsername + "/" + dbName
	commits, err := s.dolt.GetCommitHistory(userDbPath, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get commit history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"commits": commits})
}

// Legacy handler for backward compatibility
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
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.HTML(http.StatusNotFound, "base.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found or access denied",
		})
		return
	}

	// Get pre-filled query from URL parameter
	sqlQuery := c.Query("sql")

	// Get table information for the table explorer
	userDbPath := profileUsername + "/" + dbName
	tables, err := s.dolt.GetTables(userDbPath)
	if err != nil {
		tables = []dolt.TableInfo{} // Empty tables if error
	}

	// Parse pagination parameters
	page := 1
	if p, err := strconv.Atoi(c.Query("page")); err == nil && p > 0 {
		page = p
	}

	limit := 50
	if l, err := strconv.Atoi(c.Query("limit")); err == nil && l > 0 && l <= 1000 {
		limit = l
	}

	c.HTML(http.StatusOK, "sql.html", gin.H{
		"title":          "SQL Query - " + dbName + " - " + profileUsername + " - Doltejo",
		"database":       dbName,
		"database_owner": profileUsername,
		"authenticated":  isAuthenticated,
		"username":       currentUsername,
		"query":          sqlQuery,
		"tables":         tables,
		"page":           page,
		"limit":          limit,
	})
}

func (s *Service) handleSQLQuery(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	query := c.PostForm("query")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.HTML(http.StatusNotFound, "base.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found or access denied",
		})
		return
	}

	// Parse pagination and format parameters
	page := 1
	if p, err := strconv.Atoi(c.PostForm("page")); err == nil && p > 0 {
		page = p
	}

	limit := 50
	if l, err := strconv.Atoi(c.PostForm("limit")); err == nil && l > 0 && l <= 1000 {
		limit = l
	}

	format := c.PostForm("format")
	if format == "" {
		format = "table"
	}

	// Get table information for the table explorer
	userDbPath := profileUsername + "/" + dbName
	tables, err := s.dolt.GetTables(userDbPath)
	if err != nil {
		tables = []dolt.TableInfo{} // Empty tables if error
	}

	// Base template data
	templateData := gin.H{
		"title":          "SQL Query - " + dbName + " - " + profileUsername + " - Doltejo",
		"database":       dbName,
		"database_owner": profileUsername,
		"authenticated":  isAuthenticated,
		"username":       currentUsername,
		"query":          query,
		"tables":         tables,
		"page":           page,
		"limit":          limit,
		"format":         format,
	}

	if query == "" {
		templateData["error"] = "Query cannot be empty"
		c.HTML(http.StatusBadRequest, "sql.html", templateData)
		return
	}

	// Add pagination to SELECT queries automatically if LIMIT is not present
	modifiedQuery := query
	if strings.Contains(strings.ToUpper(query), "SELECT") && !strings.Contains(strings.ToUpper(query), "LIMIT") && !strings.Contains(strings.ToUpper(query), "COUNT(") {
		// Calculate offset for pagination
		offset := (page - 1) * limit
		modifiedQuery = fmt.Sprintf("%s LIMIT %d OFFSET %d", strings.TrimSuffix(query, ";"), limit, offset)
	}

	// Execute SQL with authentication check
	sqlResult, err := s.executeSQL(userDbPath, modifiedQuery, isAuthenticated)
	if err != nil {
		templateData["error"] = err.Error()
		c.HTML(http.StatusBadRequest, "sql.html", templateData)
		return
	}

	// Handle different output formats
	switch format {
	case "json":
		c.Header("Content-Disposition", "attachment; filename=query_results.json")
		c.JSON(http.StatusOK, gin.H{"results": sqlResult.Data, "query": query})
		return
	case "csv":
		c.Header("Content-Type", "text/csv")
		c.Header("Content-Disposition", "attachment; filename=query_results.csv")

		if len(sqlResult.Data) > 0 {
			// Write CSV headers - use ordered headers from sqlResult
			csvContent := strings.Join(sqlResult.Headers, ",") + "\n"

			// Write CSV rows using the ordered rows data
			for _, row := range sqlResult.Rows {
				var values []string
				for _, value := range row {
					val := ""
					if value != nil {
						val = fmt.Sprintf("%v", value)
						// Escape commas and quotes in CSV
						if strings.Contains(val, ",") || strings.Contains(val, "\"") {
							val = "\"" + strings.ReplaceAll(val, "\"", "\"\"") + "\""
						}
					}
					values = append(values, val)
				}
				csvContent += strings.Join(values, ",") + "\n"
			}

			c.String(http.StatusOK, csvContent)
		} else {
			c.String(http.StatusOK, "No data\n")
		}
		return
	default:
		// Table format (default)
		if sqlResult != nil {
			templateData["headers"] = sqlResult.Headers
			templateData["rows"] = sqlResult.Rows
			templateData["data"] = sqlResult.Data
		}
		c.HTML(http.StatusOK, "sql.html", templateData)
	}
}

func (s *Service) handleExecuteSQL(c *gin.Context) {
	targetUsername := c.Param("username")
	dbName := c.Param("database")

	// Construct user-prefixed database path
	userDbPath := targetUsername + "/" + dbName

	var req struct {
		Query string `json:"query" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Execute SQL query on user's database
	result, err := s.executeSQL(userDbPath, req.Query, s.isAuthenticated(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"headers": result.Headers,
		"rows":    result.Rows,
		"data":    result.Data,
		"query":   req.Query,
	})
}

// canAccessDatabase checks if a user can access a specific database
func (s *Service) canAccessDatabase(targetUsername, dbName, currentUsername string, isAuthenticated bool) bool {
	// If it's the user's own database, they always have access when authenticated
	if isAuthenticated && currentUsername == targetUsername {
		return true
	}

	// For now, all databases are considered public for simplicity
	// Later we can add public/private database settings
	return true
}

// getUserDatabasesFromFilesystem reads databases from user's filesystem directory
func (s *Service) getUserDatabasesFromFilesystem(username string, showPrivate bool) ([]map[string]interface{}, error) {
	// Get user's database directory path
	userDbDir := "./data/databases/" + username

	// Check if user directory exists
	if _, err := os.Stat(userDbDir); os.IsNotExist(err) {
		// User directory doesn't exist - return empty list
		return []map[string]interface{}{}, nil
	}

	// Read directory contents
	entries, err := os.ReadDir(userDbDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read user database directory: %w", err)
	}

	var databases []map[string]interface{}
	for _, entry := range entries {
		if entry.IsDir() {
			dbName := entry.Name()

			// Use utility function to validate database
			if !s.isValidDoltDatabase(userDbDir, dbName) {
				continue
			}

			// For now, treat all databases as public
			// Later we can add private database detection based on file or metadata
			databases = append(databases, map[string]interface{}{
				"name":        dbName,
				"description": "Dolt database",
				"path":        username + "/" + dbName,
			})
		}
	}

	return databases, nil
}

// isValidDoltDatabase checks if a directory is a valid Dolt database
func (s *Service) isValidDoltDatabase(userDbDir, dbName string) bool {
	// Skip Dolt's internal directories
	if dbName == ".dolt" || dbName == ".doltcfg" {
		return false
	}

	// Check if this directory is actually a Dolt database
	// A valid Dolt database should have a .dolt subdirectory
	dbPath := filepath.Join(userDbDir, dbName)
	doltMetaPath := filepath.Join(dbPath, ".dolt")
	if _, err := os.Stat(doltMetaPath); os.IsNotExist(err) {
		// Not a valid Dolt database
		return false
	}

	return true
}

// countUserDatabases counts valid Dolt databases for a user
func (s *Service) countUserDatabases(username string) int {
	userDbDir := filepath.Join(s.dolt.GetDataPath(), username)
	entries, err := os.ReadDir(userDbDir)
	if err != nil {
		return 0
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() && s.isValidDoltDatabase(userDbDir, entry.Name()) {
			count++
		}
	}

	return count
}

// getAllUsers gets all users from the database
func (s *Service) getAllUsers() ([]map[string]interface{}, error) {
	// Get users from database
	rows, err := s.db.GetDB().Query("SELECT username, email, is_admin FROM users WHERE 1=1 ORDER BY username")
	if err != nil {
		return nil, fmt.Errorf("failed to query users: %w", err)
	}
	defer rows.Close()

	var users []map[string]interface{}
	dbUsers := make(map[string]bool) // Track which users come from database

	for rows.Next() {
		var username, email string
		var isAdmin bool

		if err := rows.Scan(&username, &email, &isAdmin); err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}

		// Get database count for this user using utility function
		dbCount := s.countUserDatabases(username)

		users = append(users, map[string]interface{}{
			"username":     username,
			"email":        email,
			"is_admin":     isAdmin,
			"db_count":     dbCount,
			"is_real_user": true,
		})

		dbUsers[username] = true
	}

	// Add pseudo-users from filesystem directories that contain databases
	dataPath := s.dolt.GetDataPath()
	entries, err := os.ReadDir(dataPath)
	if err != nil {
		// If we can't read the directory, just return the database users
		return users, nil
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		username := entry.Name()

		// Skip if this is already a real user from the database
		if dbUsers[username] {
			continue
		}

		// Skip system directories
		if username == ".dolt" || strings.HasPrefix(username, ".") {
			continue
		}

		// Check if this directory contains databases
		dbCount := s.countUserDatabases(username)
		if dbCount > 0 {
			users = append(users, map[string]interface{}{
				"username":     username,
				"email":        username + "@filesystem", // Placeholder email
				"is_admin":     false,
				"db_count":     dbCount,
				"is_real_user": false,
				"is_pseudo":    true,
			})
		}
	}

	// Sort users by username
	sort.Slice(users, func(i, j int) bool {
		return users[i]["username"].(string) < users[j]["username"].(string)
	})

	return users, nil
}

// handleListBranches returns all branches for a database
func (s *Service) handleListBranches(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	userDbPath := profileUsername + "/" + dbName
	branches, err := s.dolt.GetBranches(userDbPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get branches: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"branches": branches})
}

// handleCreateBranch creates a new branch
func (s *Service) handleCreateBranch(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	var req struct {
		Name string `json:"name" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	userDbPath := profileUsername + "/" + dbName
	if err := s.dolt.CreateBranch(userDbPath, req.Name); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to create branch: %v", err)})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Branch created successfully", "branch": req.Name})
}

// handleSwitchBranch switches to a different branch
func (s *Service) handleSwitchBranch(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	branchName := c.Param("branch")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	userDbPath := profileUsername + "/" + dbName
	if err := s.dolt.SwitchBranch(userDbPath, branchName); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to switch branch: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Switched to branch", "branch": branchName})
}

// handleGetStatus returns the current status of the database
func (s *Service) handleGetStatus(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	userDbPath := profileUsername + "/" + dbName
	status, err := s.dolt.GetDoltStatus(userDbPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get status: %v", err)})
		return
	}

	c.JSON(http.StatusOK, status)
}

// handleGetCommit returns detailed information about a specific commit
func (s *Service) handleGetCommit(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	userDbPath := profileUsername + "/" + dbName

	// Get commit details
	commits, err := s.dolt.GetCommitHistory(userDbPath, 1)
	if err != nil || len(commits) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Commit not found"})
		return
	}

	commit := commits[0]
	c.JSON(http.StatusOK, gin.H{"commit": commit})
}

// handleGetCommitDiff returns the diff for a specific commit
func (s *Service) handleGetCommitDiff(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	commitHash := c.Param("hash")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Access denied"})
		return
	}

	userDbPath := profileUsername + "/" + dbName
	diff, err := s.dolt.GetCommitDiff(userDbPath, commitHash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to get diff: %v", err)})
		return
	}

	c.JSON(http.StatusOK, gin.H{"diff": diff})
}

// handleDatabaseTablesPage handles the tables tab view
func (s *Service) handleDatabaseTablesPage(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.HTML(http.StatusNotFound, "base.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found or access denied",
		})
		return
	}

	userDbPath := profileUsername + "/" + dbName

	// Check for commit parameter for historical data viewing
	commitHash := c.Query("commit")
	var tables []dolt.TableInfo
	var err error

	if commitHash != "" {
		// Get tables at specific commit
		tables, err = s.dolt.GetTablesAtCommit(userDbPath, commitHash)
		if err != nil {
			c.HTML(http.StatusInternalServerError, "base.html", gin.H{
				"title": "Error",
				"error": "Failed to load tables at commit: " + err.Error(),
			})
			return
		}
	}

	// Get navigation data (always current for navigation counts)
	navData, err := s.getNavigationData(userDbPath)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "base.html", gin.H{
			"title": "Error",
			"error": "Failed to load database information",
		})
		return
	}

	// Use historical tables if commit specified, otherwise use current tables
	if commitHash != "" {
		navData["tables"] = tables
	}

	// Generate clone information
	isPublic := true
	cloneInfo := s.dolt.GetCloneInfo(userDbPath, isPublic)

	// Prepare title and database info
	title := dbName + " - Tables - " + profileUsername + " - Doltejo"
	databaseInfo := gin.H{
		"name":        dbName,
		"owner":       profileUsername,
		"branch":      navData["current_branch"],
		"has_changes": navData["has_changes"],
	}

	// Add commit info if viewing historical data
	if commitHash != "" {
		title = dbName + " @ " + commitHash[:8] + " - Tables - " + profileUsername + " - Doltejo"
		databaseInfo["commit"] = commitHash
		databaseInfo["commit_short"] = commitHash[:8]
		databaseInfo["is_historical"] = true
	}

	c.HTML(http.StatusOK, "database.html", gin.H{
		"title":         title,
		"database":      databaseInfo,
		"tables":        navData["tables"],
		"commits":       navData["commits"],
		"branches":      navData["branches"],
		"authenticated": isAuthenticated,
		"username":      currentUsername,
		"active_tab":    "tables",
		"clone_info":    cloneInfo,
	})
}

// handleDatabaseBranchesPage handles the branches tab view
func (s *Service) handleDatabaseBranchesPage(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.HTML(http.StatusNotFound, "base.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found or access denied",
		})
		return
	}

	userDbPath := profileUsername + "/" + dbName

	// Check for commit parameter for historical context
	commitHash := c.Query("commit")

	// Get navigation data
	navData, err := s.getNavigationData(userDbPath)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "base.html", gin.H{
			"title": "Error",
			"error": "Failed to load database information",
		})
		return
	}

	// Prepare title and database info
	title := dbName + " - Branches - " + profileUsername + " - Doltejo"
	databaseInfo := gin.H{
		"name":        dbName,
		"owner":       profileUsername,
		"branch":      navData["current_branch"],
		"has_changes": navData["has_changes"],
	}

	// Add commit info if viewing historical context
	if commitHash != "" {
		title = dbName + " @ " + commitHash[:8] + " - Branches - " + profileUsername + " - Doltejo"
		databaseInfo["commit"] = commitHash
		databaseInfo["commit_short"] = commitHash[:8]
		databaseInfo["is_historical"] = true
	}

	c.HTML(http.StatusOK, "database.html", gin.H{
		"title":         title,
		"database":      databaseInfo,
		"tables":        navData["tables"],
		"commits":       navData["commits"],
		"branches":      navData["branches"],
		"authenticated": isAuthenticated,
		"username":      currentUsername,
		"active_tab":    "branches",
	})
}

// handleDatabaseStatusPage handles the status tab view
func (s *Service) handleDatabaseStatusPage(c *gin.Context) {
	profileUsername := c.Param("username")
	dbName := c.Param("database")
	currentUsername := s.getUsername(c)
	isAuthenticated := s.isAuthenticated(c)

	// Check if user can access this database
	if !s.canAccessDatabase(profileUsername, dbName, currentUsername, isAuthenticated) {
		c.HTML(http.StatusNotFound, "base.html", gin.H{
			"title": "Database Not Found",
			"error": "Database not found or access denied",
		})
		return
	}

	userDbPath := profileUsername + "/" + dbName

	// Get navigation data
	navData, err := s.getNavigationData(userDbPath)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "base.html", gin.H{
			"title": "Error",
			"error": "Failed to load database information",
		})
		return
	}

	// Check for commit parameter for historical context
	commitHash := c.Query("commit")

	// Get last commit hash if available
	lastCommit := ""
	if commits, ok := navData["commits"].([]dolt.CommitInfo); ok && len(commits) > 0 {
		lastCommit = commits[0].Hash[:8]
	}

	// Prepare title and database info
	title := dbName + " - Status - " + profileUsername + " - Doltejo"
	databaseInfo := gin.H{
		"name":        dbName,
		"owner":       profileUsername,
		"branch":      navData["current_branch"],
		"has_changes": navData["has_changes"],
		"last_commit": lastCommit,
	}

	// Add commit info if viewing historical context
	if commitHash != "" {
		title = dbName + " @ " + commitHash[:8] + " - Status - " + profileUsername + " - Doltejo"
		databaseInfo["commit"] = commitHash
		databaseInfo["commit_short"] = commitHash[:8]
		databaseInfo["is_historical"] = true
	}

	c.HTML(http.StatusOK, "database.html", gin.H{
		"title":         title,
		"database":      databaseInfo,
		"status":        navData["status"],
		"tables":        navData["tables"],
		"commits":       navData["commits"],
		"branches":      navData["branches"],
		"authenticated": isAuthenticated,
		"username":      currentUsername,
		"active_tab":    "status",
	})
}

// executeSQL wraps the Dolt service ExecuteSQL method
func (s *Service) executeSQL(dbName, query string, isAuthenticated bool) (*dolt.TableResult, error) {
	return s.dolt.ExecuteSQL(dbName, query, isAuthenticated)
}

// Clone operations now handled by separate HTTP/2 proxy server
// Gin framework is incompatible with gRPC over HTTP/2 that Dolt requires
// The clone proxy server bypasses Gin entirely for proper gRPC support

// mustParseURL is a helper function that panics if URL parsing fails
func mustParseURL(rawURL string) *url.URL {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	return u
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

		// Validate token using database authentication
		claims, err := s.auth.ValidateToken(token)
		if err == nil {
			c.Set("authenticated", true)
			c.Set("user_id", claims.UserID)
			c.Set("username", claims.Username)
			c.Set("is_admin", claims.IsAdmin)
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
				c.HTML(http.StatusForbidden, "base.html", gin.H{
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
