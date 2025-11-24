package dolt

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Service handles Dolt database operations
type Service struct {
	dataPath string
}

// DatabaseInfo represents a Dolt database
type DatabaseInfo struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Branch     string `json:"branch"`
	LastCommit string `json:"last_commit"`
	Status     string `json:"status"`
}

// TableInfo represents a database table
type TableInfo struct {
	Name         string `json:"name"`
	Schema       string `json:"schema"`
	RowCount     int    `json:"row_count"`
	LastModified string `json:"last_modified"`
}

// CommitInfo represents a database commit
type CommitInfo struct {
	Hash    string `json:"hash"`
	Message string `json:"message"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Email   string `json:"email"`
}

// CloneInfo represents information needed to clone a database
type CloneInfo struct {
	URL      string `json:"url"`
	HTTPSUrl string `json:"https_url"`
	SSHUrl   string `json:"ssh_url"`
	IsPublic bool   `json:"is_public"`
	Owner    string `json:"owner"`
	Database string `json:"database"`
}

// New creates a new Dolt service
func New(dataPath string) (*Service, error) {
	// Ensure data directory exists
	if err := os.MkdirAll(dataPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	// Check if dolt is installed
	if err := checkDoltInstalled(); err != nil {
		return nil, fmt.Errorf("dolt not found: %w", err)
	}

	return &Service{
		dataPath: dataPath,
	}, nil
}

// CreateDatabase creates a new Dolt database
func (s *Service) CreateDatabase(name string) error {
	dbPath := filepath.Join(s.dataPath, name)

	// Check if database already exists
	if _, err := os.Stat(dbPath); err == nil {
		return fmt.Errorf("database %s already exists", name)
	}

	// Initialize the database (this will create the directory and init Dolt)
	if err := s.InitializeDatabase(name); err != nil {
		return err
	}

	return nil
}

// ListDatabases returns all Dolt databases
func (s *Service) ListDatabases() ([]DatabaseInfo, error) {
	var databases []DatabaseInfo

	entries, err := os.ReadDir(s.dataPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read data directory: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		dbPath := filepath.Join(s.dataPath, entry.Name())

		// Check if it's a valid dolt database
		if !s.isDoltDatabase(dbPath) {
			continue
		}

		// Get database info
		dbInfo := DatabaseInfo{
			Name: entry.Name(),
			Path: dbPath,
		}

		// Get current branch
		if branch, err := s.getCurrentBranch(dbPath); err == nil {
			dbInfo.Branch = branch
		}

		// Get last commit
		if commit, err := s.getLastCommit(dbPath); err == nil {
			dbInfo.LastCommit = commit
		}

		// Get status
		if status, err := s.getStatus(dbPath); err == nil {
			dbInfo.Status = status
		}

		databases = append(databases, dbInfo)
	}

	return databases, nil
}

// GetTables returns all tables in a database
func (s *Service) GetTables(dbName string) ([]TableInfo, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Get table names with row counts using SQL
	cmd := exec.Command("dolt", "sql", "-q",
		"SELECT table_name, table_rows FROM information_schema.tables WHERE table_schema = DATABASE()",
		"-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to list tables: %s", output)
	}

	var tables []TableInfo
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")

	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || i == 0 { // Skip empty lines and CSV header
			continue
		}

		// Parse CSV line: "table_name,row_count"
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}

		tableName := parts[0]

		// Skip system tables
		if strings.HasPrefix(tableName, "dolt_") {
			continue
		}

		tableInfo := TableInfo{
			Name: tableName,
		}

		// Parse row count
		if rowCountStr := parts[1]; rowCountStr != "" {
			if parsed, err := strconv.Atoi(rowCountStr); err == nil {
				tableInfo.RowCount = parsed
			}
		}

		// Get schema info
		if schema, err := s.getTableSchema(dbPath, tableName); err == nil {
			tableInfo.Schema = schema
		}

		tables = append(tables, tableInfo)
	}

	return tables, nil
}

// GetTableData returns data from a table
func (s *Service) GetTableData(dbName, tableName string, limit int) ([]map[string]interface{}, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	query := fmt.Sprintf("SELECT * FROM %s", tableName)
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to query table: %s", output)
	}

	// Parse CSV output
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) < 2 {
		return []map[string]interface{}{}, nil // No data
	}

	// Parse header
	headers := strings.Split(lines[0], ",")

	// Parse data rows
	var data []map[string]interface{}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		values := strings.Split(line, ",")
		row := make(map[string]interface{})

		for j, header := range headers {
			if j < len(values) {
				row[header] = values[j]
			} else {
				row[header] = ""
			}
		}

		data = append(data, row)
	}

	return data, nil
}

// CommitChanges commits changes to the database
func (s *Service) CommitChanges(dbName, message, author, email string) error {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Add all changes
	addCmd := exec.Command("dolt", "add", ".")
	addCmd.Dir = dbPath
	if output, err := addCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to add changes: %s", output)
	}

	// Commit changes
	commitCmd := exec.Command("dolt", "commit", "-m", message)
	if author != "" && email != "" {
		commitCmd.Args = append(commitCmd.Args, "--author", fmt.Sprintf("%s <%s>", author, email))
	}
	commitCmd.Dir = dbPath

	if output, err := commitCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to commit changes: %s", output)
	}

	return nil
}

// GetCommitHistory returns commit history for a database
func (s *Service) GetCommitHistory(dbName string, limit int) ([]CommitInfo, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	args := []string{"log", "--oneline"}
	if limit > 0 {
		args = append(args, "-n", fmt.Sprintf("%d", limit))
	}

	cmd := exec.Command("dolt", args...)
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get commit history: %s", output)
	}

	var commits []CommitInfo
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Parse commit line (format: hash (HEAD -> main) message or hash message)
		parts := strings.SplitN(line, " ", 2)
		if len(parts) < 2 {
			continue
		}

		hash := parts[0]
		message := parts[1]

		// Remove branch info like "(HEAD -> main)" from message
		if strings.Contains(message, ")") && strings.Contains(message, "(") {
			// Find the closing parenthesis and extract message after it
			closingParen := strings.Index(message, ")")
			if closingParen >= 0 && closingParen+2 < len(message) {
				message = strings.TrimSpace(message[closingParen+1:])
			}
		}

		commit := CommitInfo{
			Hash:    hash,
			Message: message,
		}

		// Get detailed commit info
		if details, err := s.getCommitDetails(dbPath, parts[0]); err == nil {
			commit.Author = details.Author
			commit.Email = details.Email
			commit.Date = details.Date
		}

		commits = append(commits, commit)
	}

	return commits, nil
}

// DeleteDatabase deletes a Dolt database
func (s *Service) DeleteDatabase(name string) error {
	dbPath := filepath.Join(s.dataPath, name)

	if !s.isDoltDatabase(dbPath) {
		return fmt.Errorf("database '%s' not found or invalid", name)
	}

	return os.RemoveAll(dbPath)
}

// ExecuteSQL executes a SQL query with security restrictions and working area verification
func (s *Service) ExecuteSQL(dbName, query string, isAuthenticated bool) ([]map[string]interface{}, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Security check for non-authenticated users
	if !isAuthenticated {
		if !s.isReadOnlyQuery(query) {
			s.logSecurityIncident(dbName, query, "non-authenticated user attempted write operation")
			return nil, fmt.Errorf("only SELECT queries are allowed for anonymous users")
		}

		// Additional check for query complexity/length for anonymous users
		if len(query) > 10000 {
			s.logSecurityIncident(dbName, query, "query too long for anonymous user")
			return nil, fmt.Errorf("query too long (max 10000 characters for anonymous users)")
		}
	}

	// Capture working area state before query execution
	preState, err := s.getWorkingAreaState(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to capture pre-execution state: %v", err)
	}

	// Create context with timeout
	timeout := 30 * time.Second
	if !isAuthenticated {
		timeout = 10 * time.Second // Shorter timeout for anonymous users
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Execute query
	cmd := exec.CommandContext(ctx, "dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath

	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("query timed out after %v", timeout)
		}
		return nil, fmt.Errorf("query failed: %s", output)
	}

	// For non-authenticated users, verify working area wasn't modified
	if !isAuthenticated {
		postState, err := s.getWorkingAreaState(dbPath)
		if err != nil {
			s.logSecurityIncident(dbName, query, "failed to capture post-execution state")
			return nil, fmt.Errorf("security check failed: unable to verify working area state")
		}

		if preState != postState {
			// Working area was modified by a supposedly read-only query!
			s.logSecurityIncident(dbName, query, fmt.Sprintf("working area modified by read-only query - PRE: %s, POST: %s", preState, postState))

			// Attempt to clean up the working area
			if err := s.resetWorkingArea(dbPath); err != nil {
				s.logSecurityIncident(dbName, query, fmt.Sprintf("CRITICAL: failed to reset working area: %v", err))
				// This is critical - we should probably alert administrators
				log.Printf("CRITICAL SECURITY: Failed to reset working area for database %s after query violation", dbName)
			} else {
				s.logSecurityIncident(dbName, query, "successfully reset working area after violation")
			}

			return nil, fmt.Errorf("security violation: query modified working area (potential bug or attack)")
		}
	}

	// Parse CSV output
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) < 1 {
		return []map[string]interface{}{}, nil
	}

	// If no data (only headers or empty), return empty result
	if len(lines) < 2 {
		return []map[string]interface{}{}, nil
	}

	// Parse header
	headers := strings.Split(lines[0], ",")

	// Parse data rows
	var data []map[string]interface{}
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}

		values := strings.Split(line, ",")
		row := make(map[string]interface{})

		for j, header := range headers {
			if j < len(values) {
				row[header] = values[j]
			} else {
				row[header] = ""
			}
		}

		data = append(data, row)
	}

	return data, nil
}

// isReadOnlyQuery checks if a query is safe for anonymous users
func (s *Service) isReadOnlyQuery(query string) bool {
	query = strings.TrimSpace(strings.ToUpper(query))

	// List of allowed read-only statements
	allowedPrefixes := []string{
		"SELECT",
		"SHOW",
		"DESCRIBE",
		"DESC",
		"EXPLAIN",
		"WITH", // For CTEs that start with WITH
	}

	// Check if query starts with allowed prefix
	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(query, prefix) {
			// Additional security: check for dangerous functions/keywords
			if s.containsDangerousOperations(query) {
				return false
			}
			return true
		}
	}

	return false
}

// containsDangerousOperations checks for dangerous SQL operations even in SELECT statements
func (s *Service) containsDangerousOperations(query string) bool {
	dangerousPatterns := []string{
		// System functions that could be dangerous
		`LOAD_FILE`,
		`INTO\s+OUTFILE`,
		`INTO\s+DUMPFILE`,
		// Procedures and functions
		`CALL\s+`,
		`CREATE\s+`,
		`DROP\s+`,
		`ALTER\s+`,
		`INSERT\s+`,
		`UPDATE\s+`,
		`DELETE\s+`,
		`TRUNCATE\s+`,
		// User-defined functions
		`@\@`,
		// File operations
		`LOAD\s+DATA`,
	}

	for _, pattern := range dangerousPatterns {
		matched, _ := regexp.MatchString(pattern, query)
		if matched {
			return true
		}
	}

	return false
}

// getWorkingAreaState returns a hash of the current working area state
func (s *Service) getWorkingAreaState(dbPath string) (string, error) {
	// Get dolt status to see what's in the working area
	cmd := exec.Command("dolt", "status")
	cmd.Dir = dbPath

	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("failed to get working area status: %s", output)
	}

	// Also get hash of working area
	hashCmd := exec.Command("dolt", "sql", "-q", "SELECT @@dolt_working_hash", "-r", "csv")
	hashCmd.Dir = dbPath

	hashOutput, err := hashCmd.CombinedOutput()
	if err != nil {
		// If this fails, fallback to just status
		return string(output), nil
	}

	// Combine status and hash for more reliable state detection
	return string(output) + "|" + string(hashOutput), nil
}

// resetWorkingArea resets the working area to HEAD state
func (s *Service) resetWorkingArea(dbPath string) error {
	// Reset working area to HEAD
	cmd := exec.Command("dolt", "reset", "--hard", "HEAD")
	cmd.Dir = dbPath

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to reset working area: %s", output)
	}

	return nil
}

// InitializeDatabase ensures a database directory exists and is a proper Dolt repository
func (s *Service) InitializeDatabase(dbPath string) error {
	fullPath := filepath.Join(s.dataPath, dbPath)

	// Create directory if it doesn't exist
	if err := os.MkdirAll(fullPath, 0755); err != nil {
		return fmt.Errorf("failed to create database directory: %w", err)
	}

	// Check if already initialized
	if _, err := os.Stat(filepath.Join(fullPath, ".dolt")); err == nil {
		return nil // Already initialized
	}

	// Initialize dolt database
	cmd := exec.Command("dolt", "init")
	cmd.Dir = fullPath
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to initialize dolt database: %s", output)
	}

	return nil
}

// ServeDatabaseHTTP starts an HTTP server for a specific database to enable cloning
func (s *Service) ServeDatabaseHTTP(dbPath string, port int) error {
	fullPath := filepath.Join(s.dataPath, dbPath)

	// Ensure it's a proper Dolt repository
	if err := s.InitializeDatabase(dbPath); err != nil {
		return err
	}

	// Start dolt sql-server for HTTP access
	cmd := exec.Command("dolt", "sql-server", "--host", "0.0.0.0", "--port", fmt.Sprintf("%d", port))
	cmd.Dir = fullPath

	return cmd.Start()
}

// ValidateCloneAccess checks if a user can clone a database
func (s *Service) ValidateCloneAccess(dbPath string, username string, isPublic bool) bool {
	parts := strings.Split(dbPath, "/")
	if len(parts) != 2 {
		return false
	}

	owner := parts[0]

	// Owner can always clone their own databases
	if username == owner {
		return true
	}

	// Anyone can clone public databases
	return isPublic
}

// GetCloneInfo generates clone URLs and information for a database
func (s *Service) GetCloneInfo(dbPath string, serverHost string, isPublic bool) *CloneInfo {
	parts := strings.Split(dbPath, "/")
	if len(parts) != 2 {
		return nil
	}

	owner := parts[0]
	database := parts[1]

	// Generate clone URLs
	httpsUrl := fmt.Sprintf("https://%s/users/%s/%s.git", serverHost, owner, database)
	httpUrl := fmt.Sprintf("http://%s/users/%s/%s.git", serverHost, owner, database)
	sshUrl := fmt.Sprintf("dolt@%s:%s/%s", serverHost, owner, database)

	return &CloneInfo{
		URL:      httpUrl,
		HTTPSUrl: httpsUrl,
		SSHUrl:   sshUrl,
		IsPublic: isPublic,
		Owner:    owner,
		Database: database,
	}
}

// logSecurityIncident logs security violations for monitoring
func (s *Service) logSecurityIncident(dbName, query, reason string) {
	// Truncate query for logging if it's too long
	logQuery := query
	if len(logQuery) > 200 {
		logQuery = logQuery[:200] + "...[TRUNCATED]"
	}

	// Log to both stdout and standard log
	timestamp := time.Now().Format(time.RFC3339)
	logMessage := fmt.Sprintf("SECURITY INCIDENT [%s]: Database=%s, Query=%q, Reason=%s",
		timestamp, dbName, logQuery, reason)

	// Standard log (will go to log files in production)
	log.Printf(logMessage)

	// Also print to stdout for immediate visibility during development
	fmt.Println(logMessage)

	// In production, this would also:
	// - Write to security audit log
	// - Send alerts to security team
	// - Update security metrics/dashboards
	// - Potentially trigger rate limiting for the client IP
}

// Helper methods

func checkDoltInstalled() error {
	_, err := exec.LookPath("dolt")
	if err != nil {
		return fmt.Errorf("dolt command not found - please install Dolt first")
	}
	return nil
}

func (s *Service) isDoltDatabase(path string) bool {
	doltDir := filepath.Join(path, ".dolt")
	if stat, err := os.Stat(doltDir); err == nil && stat.IsDir() {
		return true
	}
	return false
}

func (s *Service) getCurrentBranch(dbPath string) (string, error) {
	cmd := exec.Command("dolt", "branch", "--show-current")
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func (s *Service) getLastCommit(dbPath string) (string, error) {
	cmd := exec.Command("dolt", "log", "-1", "--oneline")
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(output))
	if line == "" {
		return "No commits", nil
	}
	return line, nil
}

func (s *Service) getStatus(dbPath string) (string, error) {
	cmd := exec.Command("dolt", "status")
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}

	if strings.TrimSpace(string(output)) == "" {
		return "clean", nil
	}
	return "modified", nil
}

func (s *Service) getTableSchema(dbPath, tableName string) (string, error) {
	cmd := exec.Command("dolt", "schema", "show", tableName)
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func (s *Service) getRowCount(dbPath, tableName string) (int, error) {
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s", tableName)
	cmd := exec.Command("dolt", "sql", "-q", query)
	cmd.Dir = dbPath
	_, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	// Parse count from output
	// For MVP, return 0 - in production we'd parse this properly
	return 0, nil
}

func (s *Service) getCommitDetails(dbPath, hash string) (*CommitInfo, error) {
	cmd := exec.Command("dolt", "log", "-1", "--pretty=format:%an|%ae|%ad", hash)
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	parts := strings.Split(strings.TrimSpace(string(output)), "|")
	if len(parts) < 3 {
		return nil, fmt.Errorf("unexpected commit format")
	}

	return &CommitInfo{
		Author: parts[0],
		Email:  parts[1],
		Date:   parts[2],
	}, nil
}
