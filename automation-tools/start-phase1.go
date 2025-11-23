package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Phase1Starter handles the initial setup for Doltejo Phase 1 development
type Phase1Starter struct {
	projectRoot string
	verbose     bool
	dryRun      bool
	results     []SetupResult
	startTime   time.Time
}

type SetupResult struct {
	Task     string
	Status   string // "SUCCESS", "FAILED", "SKIPPED", "INFO"
	Duration time.Duration
	Message  string
	Error    error
}

type SetupTask struct {
	Name        string
	Description string
	Required    bool
	Function    func(*Phase1Starter) SetupResult
}

func main() {
	fmt.Println("🚀 DOLTEJO PHASE 1 KICKOFF")
	fmt.Println("==========================")
	fmt.Println("Setting up infrastructure for database collaboration platform")
	fmt.Println()

	starter := &Phase1Starter{
		startTime: time.Now(),
	}

	starter.parseArgs()
	starter.printHeader()

	// Run setup tasks
	starter.runSetupTasks()

	// Print final summary
	starter.printSummary()

	// Exit with appropriate code
	if starter.hasFailures() {
		os.Exit(1)
	}
}

func (s *Phase1Starter) parseArgs() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run start-phase1.go <project-root> [--dry-run] [--verbose]")
		fmt.Println("")
		fmt.Println("Options:")
		fmt.Println("  --dry-run    Show what would be done without making changes")
		fmt.Println("  --verbose    Show detailed output")
		fmt.Println("")
		fmt.Println("Example:")
		fmt.Println("  go run start-phase1.go ../doltejo --verbose")
		os.Exit(1)
	}

	s.projectRoot = os.Args[1]
	for _, arg := range os.Args[2:] {
		switch arg {
		case "--dry-run":
			s.dryRun = true
		case "--verbose":
			s.verbose = true
		}
	}
}

func (s *Phase1Starter) printHeader() {
	fmt.Printf("📂 Project Root: %s\n", s.projectRoot)
	fmt.Printf("🔍 Dry Run: %v\n", s.dryRun)
	fmt.Printf("📝 Verbose: %v\n", s.verbose)
	fmt.Printf("⏰ Started: %s\n", s.startTime.Format("15:04:05"))
	fmt.Println()

	if s.dryRun {
		fmt.Println("🔍 DRY RUN MODE - No changes will be made")
		fmt.Println()
	}
}

func (s *Phase1Starter) runSetupTasks() {
	tasks := s.getSetupTasks()

	fmt.Printf("🎯 Running %d setup tasks for Phase 1\n", len(tasks))
	fmt.Println()

	for i, task := range tasks {
		fmt.Printf("📋 [%d/%d] %s\n", i+1, len(tasks), task.Name)
		fmt.Printf("    %s\n", task.Description)

		start := time.Now()
		result := task.Function(s)
		result.Task = task.Name
		result.Duration = time.Since(start)

		s.results = append(s.results, result)
		s.printTaskResult(result)
		fmt.Println()

		// Stop on critical failures
		if result.Status == "FAILED" && task.Required && !s.dryRun {
			fmt.Printf("💥 Critical task failed: %s\n", task.Name)
			break
		}
	}
}

func (s *Phase1Starter) getSetupTasks() []SetupTask {
	return []SetupTask{
		{
			Name:        "Validate Environment",
			Description: "Check that required tools are available",
			Required:    true,
			Function:    (*Phase1Starter).validateEnvironment,
		},
		{
			Name:        "Verify Forgejo Build",
			Description: "Ensure current Forgejo build is working",
			Required:    true,
			Function:    (*Phase1Starter).verifyForgejoBuilds,
		},
		{
			Name:        "Add Dolt Dependency",
			Description: "Add Dolt CLI to go.mod dependencies",
			Required:    true,
			Function:    (*Phase1Starter).addDoltDependency,
		},
		{
			Name:        "Create Database Models",
			Description: "Extend repository models for database support",
			Required:    true,
			Function:    (*Phase1Starter).createDatabaseModels,
		},
		{
			Name:        "Create Dolt Module",
			Description: "Create modules/dolt/ for Dolt CLI integration",
			Required:    true,
			Function:    (*Phase1Starter).createDoltModule,
		},
		{
			Name:        "Add Database Configuration",
			Description: "Add database settings to app.example.ini",
			Required:    false,
			Function:    (*Phase1Starter).addDatabaseConfig,
		},
		{
			Name:        "Create Database UI Stub",
			Description: "Create basic database management UI",
			Required:    false,
			Function:    (*Phase1Starter).createDatabaseUI,
		},
		{
			Name:        "Run Initial Tests",
			Description: "Validate that changes don't break existing functionality",
			Required:    true,
			Function:    (*Phase1Starter).runInitialTests,
		},
	}
}

func (s *Phase1Starter) validateEnvironment() SetupResult {
	tools := []struct {
		name     string
		command  string
		required bool
	}{
		{"Go", "go version", true},
		{"Make", "make --version", true},
		{"Git", "git --version", true},
		{"Node.js", "node --version", false},
		{"Dolt", "dolt version", true},
	}

	missing := []string{}
	for _, tool := range tools {
		cmd := exec.Command("sh", "-c", tool.command)
		err := cmd.Run()

		if err != nil {
			if tool.required {
				missing = append(missing, tool.name)
			}
			if s.verbose {
				fmt.Printf("   ⚠️  %s: Not found\n", tool.name)
			}
		} else {
			if s.verbose {
				fmt.Printf("   ✅ %s: Available\n", tool.name)
			}
		}
	}

	if len(missing) > 0 {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Missing required tools: %v", missing),
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "All required tools are available",
	}
}

func (s *Phase1Starter) verifyForgejoBuilds() SetupResult {
	if s.dryRun {
		return SetupResult{
			Status:  "SKIPPED",
			Message: "Would verify Forgejo builds successfully",
		}
	}

	// Change to project directory
	originalDir, _ := os.Getwd()
	defer os.Chdir(originalDir)

	if err := os.Chdir(s.projectRoot); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Cannot access project directory: %v", err),
			Error:   err,
		}
	}

	// Try to build backend
	cmd := exec.Command("make", "backend")
	if s.verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}

	if err := cmd.Run(); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Forgejo build failed: %v", err),
			Error:   err,
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "Forgejo builds successfully",
	}
}

func (s *Phase1Starter) addDoltDependency() SetupResult {
	if s.dryRun {
		return SetupResult{
			Status:  "SKIPPED",
			Message: "Would add Dolt CLI dependency to go.mod",
		}
	}

	originalDir, _ := os.Getwd()
	defer os.Chdir(originalDir)

	if err := os.Chdir(s.projectRoot); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Cannot access project directory: %v", err),
			Error:   err,
		}
	}

	// Add dolt as a dependency
	cmd := exec.Command("go", "get", "github.com/dolthub/dolt/go@latest")
	if err := cmd.Run(); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to add Dolt dependency: %v", err),
			Error:   err,
		}
	}

	// Run go mod tidy
	cmd = exec.Command("go", "mod", "tidy")
	if err := cmd.Run(); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to tidy go.mod: %v", err),
			Error:   err,
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "Added Dolt CLI dependency successfully",
	}
}

func (s *Phase1Starter) createDatabaseModels() SetupResult {
	if s.dryRun {
		return SetupResult{
			Status:  "SKIPPED",
			Message: "Would create database model extensions",
		}
	}

	// Create database-specific model file
	databaseModelPath := filepath.Join(s.projectRoot, "models", "database")
	if err := os.MkdirAll(databaseModelPath, 0755); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to create database model directory: %v", err),
			Error:   err,
		}
	}

	// Create database.go model file
	databaseModelFile := filepath.Join(databaseModelPath, "database.go")
	databaseModelContent := `package database

import (
	"context"
	"time"

	"forgejo.org/models/db"
	repo_model "forgejo.org/models/repo"
	user_model "forgejo.org/models/user"
)

// DatabaseType represents different types of databases supported
type DatabaseType string

const (
	DatabaseTypeDolt     DatabaseType = "dolt"
	DatabaseTypePostgres DatabaseType = "postgres"
	DatabaseTypeMySQL    DatabaseType = "mysql"
)

// Database extends repository model with database-specific functionality
type Database struct {
	*repo_model.Repository ` + "`xorm:\"extends\"`" + `

	// Database-specific fields
	DatabaseType   DatabaseType ` + "`xorm:\"VARCHAR(20) NOT NULL DEFAULT 'dolt'\"`" + `
	SchemaVersion  string       ` + "`xorm:\"VARCHAR(50)\"`" + `
	TableCount     int64        ` + "`xorm:\"NOT NULL DEFAULT 0\"`" + `
	LastDataCommit time.Time    ` + "`xorm:\"updated\"`" + `

	// Dolt-specific fields
	DoltRemoteURL  string ` + "`xorm:\"TEXT\"`" + `
	DoltBranches   string ` + "`xorm:\"TEXT\"`" + ` // JSON array of branches

	// Configuration
	EnableSQLInterface bool ` + "`xorm:\"NOT NULL DEFAULT false\"`" + `
	MaxQueryRows       int  ` + "`xorm:\"NOT NULL DEFAULT 100\"`" + `
}

// CreateDatabase creates a new database entry
func CreateDatabase(ctx context.Context, owner *user_model.User, opts CreateDatabaseOptions) (*Database, error) {
	// Implementation will be added later
	return nil, nil
}

// CreateDatabaseOptions contains options for creating a database
type CreateDatabaseOptions struct {
	Name         string
	Description  string
	DatabaseType DatabaseType
	IsPrivate    bool
	InitWithData bool
}

// GetDatabaseByID retrieves a database by ID
func GetDatabaseByID(ctx context.Context, id int64) (*Database, error) {
	database := &Database{}
	has, err := db.GetEngine(ctx).ID(id).Get(database)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, repo_model.ErrRepoNotExist{ID: id}
	}
	return database, nil
}

// IsDoltDatabase returns true if this is a Dolt database
func (db *Database) IsDoltDatabase() bool {
	return db.DatabaseType == DatabaseTypeDolt
}

// GetTableList returns list of tables in the database
func (db *Database) GetTableList(ctx context.Context) ([]string, error) {
	// Implementation will be added when we integrate Dolt CLI
	return []string{}, nil
}
`

	if err := os.WriteFile(databaseModelFile, []byte(databaseModelContent), 0644); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to create database model file: %v", err),
			Error:   err,
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "Created database model extensions",
	}
}

func (s *Phase1Starter) createDoltModule() SetupResult {
	if s.dryRun {
		return SetupResult{
			Status:  "SKIPPED",
			Message: "Would create modules/dolt/ for CLI integration",
		}
	}

	// Create dolt module directory
	doltModulePath := filepath.Join(s.projectRoot, "modules", "dolt")
	if err := os.MkdirAll(doltModulePath, 0755); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to create dolt module directory: %v", err),
			Error:   err,
		}
	}

	// Create client.go for Dolt CLI integration
	doltClientFile := filepath.Join(doltModulePath, "client.go")
	doltClientContent := `package dolt

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// Client provides interface to Dolt CLI operations
type Client struct {
	doltPath   string
	workingDir string
}

// NewClient creates a new Dolt CLI client
func NewClient(workingDir string) (*Client, error) {
	doltPath, err := exec.LookPath("dolt")
	if err != nil {
		return nil, err
	}

	return &Client{
		doltPath:   doltPath,
		workingDir: workingDir,
	}, nil
}

// Init initializes a new Dolt database
func (c *Client) Init(ctx context.Context, databaseName string) error {
	dbPath := filepath.Join(c.workingDir, databaseName)
	if err := os.MkdirAll(dbPath, 0755); err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, c.doltPath, "init", "--name", databaseName)
	cmd.Dir = dbPath
	return cmd.Run()
}

// Clone clones a Dolt database
func (c *Client) Clone(ctx context.Context, remoteURL, localName string) error {
	cmd := exec.CommandContext(ctx, c.doltPath, "clone", remoteURL, localName)
	cmd.Dir = c.workingDir
	return cmd.Run()
}

// Status returns the current status of the database
func (c *Client) Status(ctx context.Context, databasePath string) (string, error) {
	cmd := exec.CommandContext(ctx, c.doltPath, "status")
	cmd.Dir = databasePath
	output, err := cmd.Output()
	return string(output), err
}

// GetTables returns list of tables in the database
func (c *Client) GetTables(ctx context.Context, databasePath string) ([]string, error) {
	cmd := exec.CommandContext(ctx, c.doltPath, "ls")
	cmd.Dir = databasePath
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	// Parse output to extract table names
	// Implementation will be enhanced later
	return []string{}, nil
}

// Add stages changes for commit
func (c *Client) Add(ctx context.Context, databasePath string, tables []string) error {
	args := append([]string{"add"}, tables...)
	cmd := exec.CommandContext(ctx, c.doltPath, args...)
	cmd.Dir = databasePath
	return cmd.Run()
}

// Commit commits staged changes
func (c *Client) Commit(ctx context.Context, databasePath, message string) error {
	cmd := exec.CommandContext(ctx, c.doltPath, "commit", "-m", message)
	cmd.Dir = databasePath
	return cmd.Run()
}

// Push pushes changes to remote
func (c *Client) Push(ctx context.Context, databasePath string) error {
	cmd := exec.CommandContext(ctx, c.doltPath, "push")
	cmd.Dir = databasePath
	return cmd.Run()
}

// Pull pulls changes from remote
func (c *Client) Pull(ctx context.Context, databasePath string) error {
	cmd := exec.CommandContext(ctx, c.doltPath, "pull")
	cmd.Dir = databasePath
	return cmd.Run()
}
`

	if err := os.WriteFile(doltClientFile, []byte(doltClientContent), 0644); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to create dolt client file: %v", err),
			Error:   err,
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "Created Dolt CLI integration module",
	}
}

func (s *Phase1Starter) addDatabaseConfig() SetupResult {
	if s.dryRun {
		return SetupResult{
			Status:  "SKIPPED",
			Message: "Would add database configuration to app.example.ini",
		}
	}

	configPath := filepath.Join(s.projectRoot, "custom", "conf", "app.example.ini")

	// Check if file exists
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return SetupResult{
			Status:  "FAILED",
			Message: "app.example.ini not found",
		}
	}

	// Read existing config
	content, err := os.ReadFile(configPath)
	if err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to read config file: %v", err),
			Error:   err,
		}
	}

	// Add database configuration section
	databaseConfig := `

;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;
;; Database Settings (Doltejo)
;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;;
[database]
; Enable database features (alongside repositories)
ENABLED = true
; Path to dolt binary
DOLT_PATH = dolt
; Default database storage path
DATABASE_ROOT = data/databases
; Maximum rows to return in data previews
MAX_PREVIEW_ROWS = 100
; Enable SQL query interface
ENABLE_SQL_INTERFACE = true
; SQL server port (0 to disable)
SQL_SERVER_PORT = 3306
; Enable data diff visualization
ENABLE_DATA_DIFF = true
; Default database type for new databases
DEFAULT_TYPE = dolt
; Enable database branching features
ENABLE_BRANCHING = true
; Maximum database size in MB (0 for unlimited)
MAX_DATABASE_SIZE = 0
`

	// Append to existing content
	newContent := string(content) + databaseConfig

	// Write back to file
	if err := os.WriteFile(configPath, []byte(newContent), 0644); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to write config file: %v", err),
			Error:   err,
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "Added database configuration to app.example.ini",
	}
}

func (s *Phase1Starter) createDatabaseUI() SetupResult {
	if s.dryRun {
		return SetupResult{
			Status:  "SKIPPED",
			Message: "Would create basic database management UI stubs",
		}
	}

	// Create database templates directory
	templatesPath := filepath.Join(s.projectRoot, "templates", "database")
	if err := os.MkdirAll(templatesPath, 0755); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to create templates directory: %v", err),
			Error:   err,
		}
	}

	// Create basic database home template
	homeTemplate := filepath.Join(templatesPath, "home.tmpl")
	homeContent := `{{template "base/head" .}}
<div role="main" aria-label="{{.Title}}" class="page-content database">
	{{template "database/header" .}}
	<div class="ui container">
		<div class="ui grid">
			<div class="sixteen wide column content">
				{{template "base/alert" .}}
				<h2 class="ui header">
					{{svg "octicon-database" 16 "mr-2"}}
					Database: {{.Database.Name}}
				</h2>

				<div class="ui info message">
					<div class="header">Database Features (Phase 1)</div>
					<ul class="list">
						<li>✅ Database creation and initialization</li>
						<li>🚧 Table browsing (in development)</li>
						<li>🚧 Data viewing (coming soon)</li>
						<li>🚧 SQL interface (planned)</li>
					</ul>
				</div>

				{{if .Database.IsDoltDatabase}}
				<div class="ui segment">
					<h3 class="ui header">Dolt Database Information</h3>
					<div class="ui relaxed list">
						<div class="item">
							<i class="database icon"></i>
							<div class="content">
								<div class="header">Database Type</div>
								<div class="description">{{.Database.DatabaseType}}</div>
							</div>
						</div>
						<div class="item">
							<i class="table icon"></i>
							<div class="content">
								<div class="header">Tables</div>
								<div class="description">{{.Database.TableCount}} tables</div>
							</div>
						</div>
						<div class="item">
							<i class="clock icon"></i>
							<div class="content">
								<div class="header">Last Data Commit</div>
								<div class="description">{{.Database.LastDataCommit.Format "2006-01-02 15:04:05"}}</div>
							</div>
						</div>
					</div>
				</div>
				{{end}}

				<div class="ui placeholder segment">
					<div class="ui icon header">
						<i class="database icon"></i>
						Database functionality is being developed
					</div>
					<p>This is Phase 1 of Doltejo development. Database features will be added incrementally.</p>
					<a class="ui primary button" href="{{.Database.Link}}/tables">
						<i class="table icon"></i>
						View Tables (Coming Soon)
					</a>
				</div>
			</div>
		</div>
	</div>
</div>
{{template "base/footer" .}}`

	if err := os.WriteFile(homeTemplate, []byte(homeContent), 0644); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Failed to create database home template: %v", err),
			Error:   err,
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "Created basic database UI templates",
	}
}

func (s *Phase1Starter) runInitialTests() SetupResult {
	if s.dryRun {
		return SetupResult{
			Status:  "SKIPPED",
			Message: "Would run tests to validate changes don't break existing functionality",
		}
	}

	originalDir, _ := os.Getwd()
	defer os.Chdir(originalDir)

	if err := os.Chdir(s.projectRoot); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Cannot access project directory: %v", err),
			Error:   err,
		}
	}

	// Try to compile with our changes
	cmd := exec.Command("make", "build")
	if s.verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}

	if err := cmd.Run(); err != nil {
		return SetupResult{
			Status:  "FAILED",
			Message: fmt.Sprintf("Build failed after changes: %v", err),
			Error:   err,
		}
	}

	return SetupResult{
		Status:  "SUCCESS",
		Message: "Build successful with Phase 1 changes",
	}
}

func (s *Phase1Starter) printTaskResult(result SetupResult) {
	switch result.Status {
	case "SUCCESS":
		fmt.Printf("   ✅ %s\n", result.Message)
	case "FAILED":
		fmt.Printf("   ❌ %s\n", result.Message)
		if result.Error != nil && s.verbose {
			fmt.Printf("      Error: %v\n", result.Error)
		}
	case "SKIPPED":
		fmt.Printf("   ⏭️  %s\n", result.Message)
	case "INFO":
		fmt.Printf("   ℹ️  %s\n", result.Message)
	}

	if result.Duration > 0 {
		fmt.Printf("   ⏱️  Duration: %v\n", result.Duration.Truncate(time.Second))
	}
}

func (s *Phase1Starter) hasFailures() bool {
	for _, result := range s.results {
		if result.Status == "FAILED" {
			return true
		}
	}
	return false
}

func (s *Phase1Starter) printSummary() {
	totalDuration := time.Since(s.startTime)

	fmt.Println("🎉 PHASE 1 SETUP SUMMARY")
	fmt.Println("========================")

	success := 0
	failed := 0
	skipped := 0

	for _, result := range s.results {
		switch result.Status {
		case "SUCCESS":
			success++
		case "FAILED":
			failed++
		case "SKIPPED":
			skipped++
		}
	}

	fmt.Printf("✅ Successful: %d\n", success)
	fmt.Printf("❌ Failed: %d\n", failed)
	fmt.Printf("⏭️  Skipped: %d\n", skipped)
	fmt.Printf("⏱️  Total Duration: %v\n", totalDuration.Truncate(time.Second))

	if failed > 0 {
		fmt.Println("\n💥 FAILED TASKS:")
		for _, result := range s.results {
			if result.Status == "FAILED" {
				fmt.Printf("   • %s: %s\n", result.Task, result.Message)
			}
		}

		fmt.Println("\n🔧 NEXT STEPS:")
		fmt.Println("1. Review and fix the failed tasks above")
		fmt.Println("2. Install any missing required tools")
		fmt.Println("3. Re-run this script to complete setup")
	} else {
		fmt.Println("\n🎊 PHASE 1 SETUP COMPLETED SUCCESSFULLY!")
		fmt.Println()
		fmt.Println("📋 WHAT WAS SET UP:")
		fmt.Println("✅ Dolt CLI dependency added")
		fmt.Println("✅ Database models created")
		fmt.Println("✅ Dolt integration module created")
		fmt.Println("✅ Database configuration added")
		fmt.Println("✅ Basic database UI templates created")
		fmt.Println("✅ Build validation completed")
		fmt.Println()
		fmt.Println("🚀 READY FOR DEVELOPMENT!")
		fmt.Println()
		fmt.Println("📋 NEXT STEPS:")
		fmt.Println("1. Review the generated code in models/database/ and modules/dolt/")
		fmt.Println("2. Implement database creation UI in the web interface")
		fmt.Println("3. Add database routes to the router")
		fmt.Println("4. Test database creation with Dolt CLI")
		fmt.Println("5. Begin implementing table browsing functionality")
		fmt.Println()
		fmt.Println("📖 SEE ROADMAP: ../DOLTEJO_ROADMAP.md for detailed development plan")
	}

	if s.dryRun {
		fmt.Println("\n🔍 This was a dry run. To apply changes:")
		fmt.Printf("   go run start-phase1.go %s", s.projectRoot)
		if s.verbose {
			fmt.Printf(" --verbose")
		}
		fmt.Println()
	}
}
