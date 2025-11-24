package dolt

import (
	"context"
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"doltejo.org/doltejo/internal/config"
)

// UserServer represents a running Dolt server for a specific user
type UserServer struct {
	Username string
	Port     int
	Process  *exec.Cmd
	Running  bool
}

// Service provides Dolt database operations
type Service struct {
	dataPath    string
	config      *config.Config
	userServers map[string]*UserServer // key: username
	serversMux  sync.RWMutex
	nextPort    int
	basePort    int

	// Simple cache for table info to improve performance
	tableCache map[string][]TableInfo // key: dbPath
	cacheMux   sync.RWMutex
}

// DatabaseInfo represents a Dolt database
type DatabaseInfo struct {
	Name         string `json:"name"`
	Path         string `json:"path"`
	Branch       string `json:"branch"`
	LastCommit   string `json:"last_commit"`
	Status       string `json:"status"`
	HasChanges   bool   `json:"has_changes"`
	WorkingTrees int    `json:"working_trees"`
}

// ColumnDetail represents detailed information about a column
type ColumnDetail struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	TopValues []string `json:"top_values"`
}

// TableInfo represents a database table
type TableInfo struct {
	Name         string   `json:"name"`
	Schema       string   `json:"schema"`
	ColumnNames  []string `json:"column_names"`
	RowCount     int      `json:"row_count"`
	LastModified string   `json:"last_modified"`
}

// CommitInfo represents a database commit
type CommitInfo struct {
	Hash         string         `json:"hash"`
	Message      string         `json:"message"`
	Author       string         `json:"author"`
	Date         string         `json:"date"`
	Email        string         `json:"email"`
	ParentHashes []string       `json:"parent_hashes"`
	Changes      *CommitChanges `json:"changes,omitempty"`
	Stats        *CommitStats   `json:"stats,omitempty"`
}

// CommitChanges represents changes in a commit
type CommitChanges struct {
	TablesAdded    []string `json:"tables_added"`
	TablesModified []string `json:"tables_modified"`
	TablesDropped  []string `json:"tables_dropped"`
	RowsInserted   int      `json:"rows_inserted"`
	RowsUpdated    int      `json:"rows_updated"`
	RowsDeleted    int      `json:"rows_deleted"`
}

// CommitStats represents commit statistics
type CommitStats struct {
	FilesChanged int `json:"files_changed"`
	Insertions   int `json:"insertions"`
	Deletions    int `json:"deletions"`
}

// BranchInfo represents branch information
type BranchInfo struct {
	Name      string `json:"name"`
	Hash      string `json:"hash"`
	IsCurrent bool   `json:"is_current"`
	IsRemote  bool   `json:"is_remote"`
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

// TableResult holds table data with preserved column order
type TableResult struct {
	Headers []string                 `json:"headers"`
	Rows    [][]interface{}          `json:"rows"`
	Data    []map[string]interface{} `json:"data"` // For backward compatibility
}

// New creates a new Dolt service
func New(dataPath string, cfg *config.Config) (*Service, error) {
	// Ensure data directory exists
	if err := os.MkdirAll(dataPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	// Check if dolt is installed
	if err := checkDoltInstalled(); err != nil {
		return nil, fmt.Errorf("dolt not found: %w", err)
	}

	// Ensure data directory exists
	if err := os.MkdirAll(dataPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	return &Service{
		dataPath:    dataPath,
		config:      cfg,
		userServers: make(map[string]*UserServer),
		basePort:    51000, // Start allocating ports from 51000
		nextPort:    51000,
		tableCache:  make(map[string][]TableInfo),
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

		// Check for uncommitted changes
		if hasChanges, err := s.hasUncommittedChanges(dbPath); err == nil {
			dbInfo.HasChanges = hasChanges
		}

		// Get working trees count (tables)
		if tables, err := s.GetTables(dbInfo.Name); err == nil {
			dbInfo.WorkingTrees = len(tables)
		}

		// Get status
		if status, err := s.getStatus(dbPath); err == nil {
			dbInfo.Status = status
		}

		databases = append(databases, dbInfo)
	}

	return databases, nil
}

// GetTables returns all tables for a database
func (s *Service) GetTables(dbName string) ([]TableInfo, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Check cache first
	s.cacheMux.RLock()
	if cached, exists := s.tableCache[dbPath]; exists {
		s.cacheMux.RUnlock()
		return cached, nil
	}
	s.cacheMux.RUnlock()

	// Get table names with row counts using SQL
	cmd := exec.Command("dolt", "sql", "-q",
		"SELECT table_name, table_rows FROM information_schema.tables WHERE table_schema = DATABASE()",
		"-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to list tables: %s", output)
	}

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	var tables []TableInfo
	for i, record := range records {
		if i == 0 { // Skip CSV header
			continue
		}

		if len(record) < 2 {
			continue
		}

		tableName := record[0]

		// Skip system tables
		if strings.HasPrefix(tableName, "dolt_") {
			continue
		}

		tableInfo := TableInfo{
			Name: tableName,
		}

		// Parse row count
		if rowCountStr := record[1]; rowCountStr != "" {
			if parsed, err := strconv.Atoi(rowCountStr); err == nil {
				tableInfo.RowCount = parsed
			}
		}

		// Get schema info
		if schema, err := s.getTableSchema(dbPath, tableName); err == nil {
			tableInfo.Schema = schema
		}

		// Get column names using DESCRIBE
		if columns, err := s.getColumnNames(dbPath, tableName); err == nil {
			tableInfo.ColumnNames = columns
		}

		tables = append(tables, tableInfo)
	}

	// Cache the results for 5 minutes
	s.cacheMux.Lock()
	s.tableCache[dbPath] = tables
	s.cacheMux.Unlock()

	// Clear cache after 5 minutes
	go func() {
		time.Sleep(5 * time.Minute)
		s.cacheMux.Lock()
		delete(s.tableCache, dbPath)
		s.cacheMux.Unlock()
	}()

	return tables, nil
}

// GetTablesAtCommit returns all tables for a database at a specific commit
func (s *Service) GetTablesAtCommit(dbName string, commitHash string) ([]TableInfo, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Use SHOW TABLES AS OF to get tables at specific commit
	query := fmt.Sprintf("SHOW TABLES AS OF '%s'", commitHash)

	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to list tables at commit %s: %s", commitHash, output)
	}

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	var tables []TableInfo
	for i, record := range records {
		if i == 0 { // Skip CSV header
			continue
		}

		if len(record) < 1 {
			continue
		}

		tableName := record[0]

		// Skip system tables
		if strings.HasPrefix(tableName, "dolt_") {
			continue
		}

		// Get row count for this table at the commit
		countQuery := fmt.Sprintf("SELECT COUNT(*) FROM `%s` AS OF '%s'", tableName, commitHash)
		countCmd := exec.Command("dolt", "sql", "-q", countQuery, "-r", "csv")
		countCmd.Dir = dbPath
		countOutput, countErr := countCmd.CombinedOutput()

		rowCount := 0
		if countErr == nil {
			countReader := csv.NewReader(strings.NewReader(string(countOutput)))
			countRecords, countParseErr := countReader.ReadAll()
			if countParseErr == nil && len(countRecords) > 1 && len(countRecords[1]) > 0 {
				if parsed, err := strconv.Atoi(countRecords[1][0]); err == nil {
					rowCount = parsed
				}
			}
		}

		tableInfo := TableInfo{
			Name:        tableName,
			RowCount:    rowCount,
			Schema:      fmt.Sprintf("%s @ %s", tableName, commitHash[:8]),
			ColumnNames: []string{}, // Will be populated below if available
		}

		// Try to get schema info for column summary (may not work for all historical commits)
		schemaQuery := fmt.Sprintf("DESCRIBE `%s` AS OF '%s'", tableName, commitHash)
		schemaCmd := exec.Command("dolt", "sql", "-q", schemaQuery, "-r", "csv")
		schemaCmd.Dir = dbPath
		schemaOutput, schemaErr := schemaCmd.CombinedOutput()

		if schemaErr == nil {
			schemaReader := csv.NewReader(strings.NewReader(string(schemaOutput)))
			schemaRecords, schemaParseErr := schemaReader.ReadAll()
			if schemaParseErr == nil && len(schemaRecords) > 1 {
				var columns []string
				for i, record := range schemaRecords {
					if i == 0 { // Skip header
						continue
					}
					if len(record) > 0 {
						columns = append(columns, record[0]) // First column is the column name
					}
				}
				// Get column names for historical tables
				if columns, err := s.getColumnNamesAtCommit(dbPath, tableName, commitHash); err == nil {
					tableInfo.ColumnNames = columns
				}
			}
		}

		tables = append(tables, tableInfo)
	}

	return tables, nil
}

// GetTableDataAtCommit returns data from a table at a specific commit
func (s *Service) GetTableDataAtCommit(dbName, tableName string, commitHash string, limit int) (*TableResult, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Use AS OF syntax to query table data at specific commit
	query := fmt.Sprintf("SELECT * FROM `%s` AS OF '%s'", tableName, commitHash)
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to query table %s at commit %s: %s", tableName, commitHash, output)
	}

	if strings.TrimSpace(string(output)) == "" {
		return &TableResult{
			Headers: []string{},
			Rows:    [][]interface{}{},
			Data:    []map[string]interface{}{},
		}, nil
	}

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	if len(records) == 0 {
		return &TableResult{
			Headers: []string{},
			Rows:    [][]interface{}{},
			Data:    []map[string]interface{}{},
		}, nil
	}

	// Parse header
	headers := records[0]

	// Parse data rows preserving order
	var rows [][]interface{}
	var data []map[string]interface{}

	for i := 1; i < len(records); i++ {
		record := records[i]
		if len(record) == 0 {
			continue
		}

		// Create ordered row
		row := make([]interface{}, len(headers))
		for j := range headers {
			if j < len(record) {
				row[j] = record[j]
			} else {
				row[j] = ""
			}
		}
		rows = append(rows, row)

		// Create map for backward compatibility
		rowMap := make(map[string]interface{})
		for j, header := range headers {
			if j < len(record) {
				rowMap[header] = record[j]
			} else {
				rowMap[header] = ""
			}
		}
		data = append(data, rowMap)
	}

	return &TableResult{
		Headers: headers,
		Rows:    rows,
		Data:    data,
	}, nil
}

// GetTableData returns data from a table
func (s *Service) GetTableData(dbName, tableName string, limit int) (*TableResult, error) {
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

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	if len(records) < 2 {
		return &TableResult{
			Headers: []string{},
			Rows:    [][]interface{}{},
			Data:    []map[string]interface{}{},
		}, nil
	}

	// First record is the header
	headers := records[0]

	// Parse data rows preserving order
	var rows [][]interface{}
	var data []map[string]interface{}

	for i := 1; i < len(records); i++ {
		record := records[i]

		// Create ordered row
		row := make([]interface{}, len(headers))
		for j := range headers {
			if j < len(record) {
				row[j] = record[j]
			} else {
				row[j] = ""
			}
		}
		rows = append(rows, row)

		// Create map for backward compatibility
		rowMap := make(map[string]interface{})
		for j, header := range headers {
			if j < len(record) {
				rowMap[header] = record[j]
			} else {
				rowMap[header] = ""
			}
		}
		data = append(data, rowMap)
	}

	return &TableResult{
		Headers: headers,
		Rows:    rows,
		Data:    data,
	}, nil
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

// GetCommitCount returns the total number of commits in a database
func (s *Service) GetCommitCount(dbName string) (int, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return 0, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Use dolt_log system table to count commits efficiently
	query := "SELECT COUNT(*) FROM dolt_log"
	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("failed to count commits: %s", output)
	}

	// Parse CSV output
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return 0, fmt.Errorf("failed to parse count output: %v", err)
	}

	if len(records) < 2 || len(records[1]) < 1 {
		return 0, nil
	}

	count, err := strconv.Atoi(records[1][0])
	if err != nil {
		return 0, fmt.Errorf("failed to parse commit count: %v", err)
	}

	return count, nil
}

// GetCommitHistory returns commit history for a database
func (s *Service) GetCommitHistory(dbName string, limit int) ([]CommitInfo, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Use dolt_log system table for reliable commit data
	query := "SELECT commit_hash, message, committer, email, date FROM dolt_log ORDER BY date DESC"
	if limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", limit)
	}

	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get commit history: %s", output)
	}

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	var commits []CommitInfo
	for i, record := range records {
		if i == 0 { // Skip CSV header
			continue
		}

		if len(record) < 5 {
			continue
		}

		commit := CommitInfo{
			Hash:    record[0],
			Message: record[1],
			Author:  record[2],
			Email:   record[3],
			Date:    record[4],
		}

		commits = append(commits, commit)
	}

	return commits, nil
}

// GetBranches returns all branches for a database
func (s *Service) GetBranches(dbName string) ([]BranchInfo, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Use dolt_branches system table for reliable branch data
	query := "SELECT name, hash FROM dolt_branches"

	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to get branches: %s", output)
	}

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	// Get current branch name
	currentCmd := exec.Command("dolt", "branch", "--show-current")
	currentCmd.Dir = dbPath
	currentOutput, _ := currentCmd.Output()
	currentBranch := strings.TrimSpace(string(currentOutput))

	var branches []BranchInfo
	for i, record := range records {
		if i == 0 { // Skip CSV header
			continue
		}

		if len(record) < 2 {
			continue
		}

		branch := BranchInfo{
			Name:      record[0],
			Hash:      record[1],
			IsCurrent: record[0] == currentBranch,
			IsRemote:  false, // dolt_branches table shows local branches
		}

		branches = append(branches, branch)
	}

	return branches, nil
}

// GetCommitDiff returns the diff for a specific commit
func (s *Service) GetCommitDiff(dbName, commitHash string) (*CommitChanges, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Get diff statistics
	cmd := exec.Command("dolt", "diff", "--stat", commitHash+"^", commitHash)
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get diff: %s", output)
	}

	changes := &CommitChanges{}

	// Parse diff output for table changes
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Parse table modifications, additions, deletions
		if strings.Contains(line, "rows modified") {
			// Extract table name and row counts
			// This is a simplified parser - could be enhanced
		}
	}

	return changes, nil
}

// CreateBranch creates a new branch
func (s *Service) CreateBranch(dbName, branchName string) error {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	cmd := exec.Command("dolt", "branch", branchName)
	cmd.Dir = dbPath
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to create branch: %s", output)
	}

	return nil
}

// SwitchBranch switches to a different branch
func (s *Service) SwitchBranch(dbName, branchName string) error {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	cmd := exec.Command("dolt", "checkout", branchName)
	cmd.Dir = dbPath
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to switch branch: %s", output)
	}

	return nil
}

// GetDoltStatus returns the current status of the database
func (s *Service) GetDoltStatus(dbName string) (map[string]interface{}, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Use dolt_status system table for reliable status data
	query := "SELECT table_name, staged, status FROM dolt_status"

	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		// If dolt_status fails, fall back to simple check
		return map[string]interface{}{
			"clean":       true,
			"modified":    []string{},
			"added":       []string{},
			"deleted":     []string{},
			"has_changes": false,
		}, nil
	}

	status := map[string]interface{}{
		"modified": []string{},
		"added":    []string{},
		"deleted":  []string{},
	}

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return map[string]interface{}{
			"clean":       false,
			"modified":    []string{},
			"added":       []string{},
			"deleted":     []string{},
			"has_changes": false,
		}, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	hasChanges := false

	for i, record := range records {
		if i == 0 { // Skip CSV header
			continue
		}

		if len(record) < 3 {
			continue
		}

		tableName := record[0]
		statusType := record[2]
		hasChanges = true

		switch statusType {
		case "modified":
			status["modified"] = append(status["modified"].([]string), tableName)
		case "new table":
			status["added"] = append(status["added"].([]string), tableName)
		case "deleted":
			status["deleted"] = append(status["deleted"].([]string), tableName)
		case "renamed":
			status["modified"] = append(status["modified"].([]string), tableName)
		}
	}

	status["has_changes"] = hasChanges
	status["clean"] = !hasChanges

	return status, nil
}

// DeleteDatabase deletes a Dolt database
func (s *Service) DeleteDatabase(name string) error {
	dbPath := filepath.Join(s.dataPath, name)

	if !s.isDoltDatabase(dbPath) {
		return fmt.Errorf("database '%s' not found or invalid", name)
	}

	return os.RemoveAll(dbPath)
}

// GetDataPath returns the data path for the dolt service
func (s *Service) GetDataPath() string {
	return s.dataPath
}

// ExecuteSQL executes a SQL query on a database
func (s *Service) ExecuteSQL(dbName, query string, isAuthenticated bool) (*TableResult, error) {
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

	// Parse CSV output properly
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse CSV output: %v", err)
	}

	if len(records) < 1 {
		return &TableResult{
			Headers: []string{},
			Rows:    [][]interface{}{},
			Data:    []map[string]interface{}{},
		}, nil
	}

	// If no data (only headers or empty), return empty result
	if len(records) < 2 {
		return &TableResult{
			Headers: records[0], // Still include headers even if no data
			Rows:    [][]interface{}{},
			Data:    []map[string]interface{}{},
		}, nil
	}

	// First record is the header
	headers := records[0]

	// Parse data rows preserving order
	var rows [][]interface{}
	var data []map[string]interface{}

	for i := 1; i < len(records); i++ {
		record := records[i]

		// Create ordered row
		row := make([]interface{}, len(headers))
		for j := range headers {
			if j < len(record) {
				row[j] = record[j]
			} else {
				row[j] = ""
			}
		}
		rows = append(rows, row)

		// Create map for backward compatibility
		rowMap := make(map[string]interface{})
		for j, header := range headers {
			if j < len(record) {
				rowMap[header] = record[j]
			} else {
				rowMap[header] = ""
			}
		}
		data = append(data, rowMap)
	}

	return &TableResult{
		Headers: headers,
		Rows:    rows,
		Data:    data,
	}, nil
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

// StartUserServer starts a Dolt server for a specific user
func (s *Service) StartUserServer(username string, host string, readOnly bool) (*UserServer, error) {
	s.serversMux.Lock()
	defer s.serversMux.Unlock()

	// Check if server already exists for this user
	if server, exists := s.userServers[username]; exists && server.Running {
		return server, nil
	}

	// Allocate a unique port
	port := s.nextPort
	s.nextPort++

	// Get absolute path to user directory
	userDir := filepath.Join(s.dataPath, username)
	absUserDir, err := filepath.Abs(userDir)
	if err != nil {
		return nil, fmt.Errorf("failed to get absolute user path: %w", err)
	}

	// Check if user directory exists
	if _, err := os.Stat(absUserDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("user directory not found: %s", username)
	}

	// Build command with remote API flags
	args := []string{
		"sql-server",
		"--host", host,
		"--port", fmt.Sprintf("%d", port+1000), // SQL server port
		"--remotesapi-port", fmt.Sprintf("%d", port), // Remote API port for cloning
	}

	if readOnly {
		args = append(args, "--remotesapi-readonly")
	}

	cmd := exec.Command("dolt", args...)
	cmd.Dir = absUserDir // Run from the user's directory

	// Create log file for this user's server
	logDir := filepath.Join(s.dataPath, "..", "logs", "user-servers")
	os.MkdirAll(logDir, 0755)

	logFile, err := os.Create(filepath.Join(logDir, fmt.Sprintf("%s.log", username)))
	if err != nil {
		log.Printf("Warning: Could not create log file for %s: %v", username, err)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	} else {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start Dolt server for user %s: %w", username, err)
	}

	// Create user server record
	server := &UserServer{
		Username: username,
		Port:     port,
		Process:  cmd,
		Running:  true,
	}

	s.userServers[username] = server

	log.Printf("🗄️  Started Dolt server for user '%s' on port %d (clone: %d, SQL: %d)",
		username, port, port, port+1000)

	// Monitor the process in a goroutine
	go func() {
		err := cmd.Wait()
		s.serversMux.Lock()
		if srv, exists := s.userServers[username]; exists {
			srv.Running = false
		}
		s.serversMux.Unlock()

		if logFile != nil {
			logFile.Close()
		}

		if err != nil {
			log.Printf("❌ Dolt server for user '%s' exited with error: %v", username, err)
		} else {
			log.Printf("🛑 Dolt server for user '%s' stopped", username)
		}
	}()

	return server, nil
}

// StopUserServer stops a specific user's Dolt server
func (s *Service) StopUserServer(username string) error {
	s.serversMux.Lock()
	defer s.serversMux.Unlock()

	server, exists := s.userServers[username]
	if !exists || !server.Running {
		return nil // Already stopped or doesn't exist
	}

	// Try graceful shutdown first
	if err := server.Process.Process.Signal(os.Interrupt); err != nil {
		// Force kill if graceful shutdown fails
		if killErr := server.Process.Process.Kill(); killErr != nil {
			return fmt.Errorf("failed to stop Dolt server for user %s: %w", username, killErr)
		}
	}

	// Wait for process to exit (with timeout)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- server.Process.Wait()
	}()

	select {
	case <-ctx.Done():
		// Timeout - force kill
		server.Process.Process.Kill()
		server.Process.Wait()
	case <-done:
		// Process exited gracefully
	}

	server.Running = false
	delete(s.userServers, username)

	return nil
}

// StopAllUserServers stops all running user servers
func (s *Service) StopAllUserServers() error {
	s.serversMux.RLock()
	usernames := make([]string, 0, len(s.userServers))
	for username := range s.userServers {
		usernames = append(usernames, username)
	}
	s.serversMux.RUnlock()

	var errors []string
	for _, username := range usernames {
		if err := s.StopUserServer(username); err != nil {
			errors = append(errors, err.Error())
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("failed to stop some user servers: %s", strings.Join(errors, "; "))
	}

	return nil
}

// GetUserServer returns the server info for a user, starting it if needed
func (s *Service) GetUserServer(username string, host string, readOnly bool) (*UserServer, error) {
	s.serversMux.RLock()
	if server, exists := s.userServers[username]; exists && server.Running {
		s.serversMux.RUnlock()
		return server, nil
	}
	s.serversMux.RUnlock()

	// Start the server if it doesn't exist or isn't running
	return s.StartUserServer(username, host, readOnly)
}

// ListRunningUsers returns a list of users with running servers
func (s *Service) ListRunningUsers() []string {
	s.serversMux.RLock()
	defer s.serversMux.RUnlock()

	var running []string
	for username, server := range s.userServers {
		if server.Running {
			running = append(running, username)
		}
	}
	return running
}

// ServeDatabaseHTTP starts an HTTP server for a specific database to enable cloning (deprecated)
// Use StartRemoteAPIServer instead for proper clone support
func (s *Service) ServeDatabaseHTTP(dbPath string, port int) error {
	log.Printf("⚠️  ServeDatabaseHTTP is deprecated. Use StartRemoteAPIServer for clone operations.")

	fullPath := filepath.Join(s.dataPath, dbPath)

	// Ensure it's a proper Dolt repository
	if err := s.InitializeDatabase(dbPath); err != nil {
		return err
	}

	// Start dolt sql-server for SQL access (not for cloning)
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
func (s *Service) GetCloneInfo(dbPath string, isPublic bool) *CloneInfo {
	parts := strings.Split(dbPath, "/")
	if len(parts) != 2 {
		return nil
	}

	owner := parts[0]
	database := parts[1]

	// Try to get the user server port for direct access
	s.serversMux.RLock()
	var directPort int
	if server, exists := s.userServers[owner]; exists && server.Running {
		directPort = server.Port
	}
	s.serversMux.RUnlock()

	var httpUrl, httpsUrl string

	// Use base URL from config if available, otherwise fallback to localhost
	baseURL := s.config.Server.BaseURL
	if baseURL == "" {
		baseURL = fmt.Sprintf("http://%s:%d", s.config.Server.Host, s.config.Server.Port+1)
	}

	// If user server is running, provide direct port access (for development)
	// Otherwise, provide reverse proxy URLs (for production)
	if directPort > 0 && s.config.Server.BaseURL == "" {
		// Development mode - direct port access
		httpUrl = fmt.Sprintf("http://%s:%d/%s", s.config.Server.Host, directPort, database)
		httpsUrl = fmt.Sprintf("https://%s:%d/%s", s.config.Server.Host, directPort, database)
	} else {
		// Production mode - use base URL with clone path
		httpUrl = fmt.Sprintf("%s/clone/%s/%s", strings.TrimRight(baseURL, "/"), owner, database)
		httpsUrl = strings.Replace(httpUrl, "http://", "https://", 1)
	}

	// For SSH, we'll need to implement SSH proxy later
	sshUrl := fmt.Sprintf("dolt@%s:%s/%s", strings.TrimPrefix(strings.TrimPrefix(baseURL, "https://"), "http://"), owner, database)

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
	cmd := exec.Command("dolt", "sql", "-q", "SELECT CONCAT(SUBSTRING(commit_hash, 1, 8), ' ', message) FROM dolt_log ORDER BY date DESC LIMIT 1", "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return "", err
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) < 2 {
		return "No commits", nil
	}

	// Skip CSV header and get first commit line
	line := strings.Trim(lines[1], `"`)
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

// getColumnNames gets column names using DESCRIBE query
func (s *Service) getColumnNames(dbPath, tableName string) ([]string, error) {
	cmd := exec.Command("dolt", "sql", "-q", fmt.Sprintf("DESCRIBE `%s`", tableName), "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to describe table: %s", output)
	}

	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse describe output: %v", err)
	}

	var columns []string
	for i, record := range records {
		if i == 0 || len(record) < 1 { // Skip header
			continue
		}
		columns = append(columns, record[0]) // First column is the column name
	}

	return columns, nil
}

// getColumnNamesAtCommit gets column names for a table at a specific commit
func (s *Service) getColumnNamesAtCommit(dbPath, tableName, commitHash string) ([]string, error) {
	query := fmt.Sprintf("DESCRIBE `%s` AS OF '%s'", tableName, commitHash)
	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to describe table at commit: %s", output)
	}

	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse describe output: %v", err)
	}

	var columns []string
	for i, record := range records {
		if i == 0 || len(record) < 1 { // Skip header
			continue
		}
		columns = append(columns, record[0]) // First column is the column name
	}

	return columns, nil
}

// getColumnDetails gets detailed information about table columns including types and sample data
func (s *Service) getColumnDetails(dbPath, tableName string) ([]ColumnDetail, error) {
	// Get column info using DESCRIBE with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "dolt", "sql", "-q", fmt.Sprintf("DESCRIBE `%s`", tableName), "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("failed to describe table: %s", output)
	}

	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse describe output: %v", err)
	}

	var details []ColumnDetail
	for i, record := range records {
		if i == 0 || len(record) < 2 { // Skip header and incomplete records
			continue
		}

		colName := record[0]
		colType := record[1]

		// Skip expensive top values query for performance
		// Can be loaded separately via AJAX if needed
		details = append(details, ColumnDetail{
			Name:      colName,
			Type:      colType,
			TopValues: []string{}, // Empty for performance
		})
	}

	return details, nil
}

// getTopValues gets the top 5 most frequent non-null values for a column
func (s *Service) getTopValues(dbPath, tableName, columnName string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	query := fmt.Sprintf("SELECT `%s`, COUNT(*) as freq FROM `%s` WHERE `%s` IS NOT NULL GROUP BY `%s` ORDER BY freq DESC LIMIT 5",
		columnName, tableName, columnName, columnName)

	cmd := exec.CommandContext(ctx, "dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return []string{}, nil // Return empty on error rather than failing
	}

	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return []string{}, nil
	}

	var values []string
	for i, record := range records {
		if i == 0 || len(record) < 1 { // Skip header
			continue
		}
		value := record[0]
		if len(value) > 20 { // Truncate long values
			value = value[:20] + "..."
		}
		values = append(values, value)
	}

	if len(values) == 0 {
		return []string{"(empty)"}, nil
	}

	return values, nil
}

// truncateCommitMessage truncates commit message to specified length with ellipsis
func (s *Service) truncateCommitMessage(message string, maxChars int) string {
	if len(message) <= maxChars {
		return message
	}

	// Find the first line
	lines := strings.Split(message, "\n")
	firstLine := lines[0]

	if len(firstLine) <= maxChars {
		return firstLine
	}

	// Truncate at word boundary if possible
	if maxChars > 3 {
		truncated := firstLine[:maxChars-3]
		if lastSpace := strings.LastIndex(truncated, " "); lastSpace > maxChars/2 {
			return truncated[:lastSpace] + "..."
		}
		return truncated + "..."
	}

	return firstLine[:maxChars]
}

// ExecuteQuery executes a SQL query on a database and returns the results
func (s *Service) ExecuteQuery(dbName, query string) ([]map[string]interface{}, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	cmd := exec.Command("dolt", "sql", "-q", query, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("query failed: %s", string(output))
	}

	// Parse CSV output
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse query output: %v", err)
	}

	if len(records) == 0 {
		return []map[string]interface{}{}, nil
	}

	// Convert to map format
	headers := records[0]
	var results []map[string]interface{}

	for i := 1; i < len(records); i++ {
		row := make(map[string]interface{})
		for j, value := range records[i] {
			if j < len(headers) {
				row[headers[j]] = value
			}
		}
		results = append(results, row)
	}

	return results, nil
}

// ExecuteQueryAtCommit executes a SQL query on a database at a specific commit
func (s *Service) ExecuteQueryAtCommit(dbName, query, commitHash string) ([]map[string]interface{}, error) {
	dbPath := filepath.Join(s.dataPath, dbName)

	if !s.isDoltDatabase(dbPath) {
		return nil, fmt.Errorf("database '%s' not found or invalid", dbName)
	}

	// Modify query to use AS OF syntax for historical data
	// This is a simple approach - for complex queries, might need more sophisticated parsing
	historicalQuery := strings.Replace(query, "FROM", fmt.Sprintf("FROM"), 1)
	if strings.Contains(strings.ToUpper(query), "FROM") {
		// Add AS OF clause to the first table reference
		historicalQuery = strings.Replace(query, "FROM `", fmt.Sprintf("FROM `"), 1)
		historicalQuery = strings.Replace(historicalQuery, "`", fmt.Sprintf("` AS OF '%s'", commitHash), 1)
	}

	cmd := exec.Command("dolt", "sql", "-q", historicalQuery, "-r", "csv")
	cmd.Dir = dbPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("historical query failed: %s", string(output))
	}

	// Parse CSV output
	reader := csv.NewReader(strings.NewReader(string(output)))
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("failed to parse query output: %v", err)
	}

	if len(records) == 0 {
		return []map[string]interface{}{}, nil
	}

	// Convert to map format
	headers := records[0]
	var results []map[string]interface{}

	for i := 1; i < len(records); i++ {
		row := make(map[string]interface{})
		for j, value := range records[i] {
			if j < len(headers) {
				row[headers[j]] = value
			}
		}
		results = append(results, row)
	}

	return results, nil
}

// GetColumnNames returns column names for a table
func (s *Service) GetColumnNames(dbName, tableName string) ([]string, error) {
	dbPath := filepath.Join(s.dataPath, dbName)
	return s.getColumnNames(dbPath, tableName)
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

// hasUncommittedChanges checks if database has uncommitted changes
func (s *Service) hasUncommittedChanges(dbPath string) (bool, error) {
	cmd := exec.Command("dolt", "status", "--porcelain")
	cmd.Dir = dbPath
	output, err := cmd.Output()
	if err != nil {
		return false, err
	}

	return len(strings.TrimSpace(string(output))) > 0, nil
}
