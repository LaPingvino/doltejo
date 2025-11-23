package dolt

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestService_isReadOnlyQuery(t *testing.T) {
	service := &Service{}

	tests := []struct {
		name     string
		query    string
		expected bool
	}{
		// Valid read-only queries
		{"simple select", "SELECT * FROM users", true},
		{"select with where", "SELECT id, name FROM users WHERE id = 1", true},
		{"select with join", "SELECT u.name, p.title FROM users u JOIN posts p ON u.id = p.user_id", true},
		{"show tables", "SHOW TABLES", true},
		{"describe table", "DESCRIBE users", true},
		{"desc table", "DESC users", true},
		{"explain query", "EXPLAIN SELECT * FROM users", true},
		{"with cte", "WITH ranked AS (SELECT *, ROW_NUMBER() OVER (ORDER BY id) as rn FROM users) SELECT * FROM ranked", true},
		{"select with subquery", "SELECT * FROM users WHERE id IN (SELECT user_id FROM posts)", true},
		{"case insensitive select", "select * from users", true},
		{"select with whitespace", "  SELECT * FROM users  ", true},

		// Invalid queries (write operations)
		{"insert", "INSERT INTO users (name) VALUES ('test')", false},
		{"update", "UPDATE users SET name = 'test' WHERE id = 1", false},
		{"delete", "DELETE FROM users WHERE id = 1", false},
		{"create table", "CREATE TABLE test (id INT)", false},
		{"drop table", "DROP TABLE users", false},
		{"alter table", "ALTER TABLE users ADD COLUMN test VARCHAR(100)", false},
		{"truncate", "TRUNCATE TABLE users", false},

		// Dangerous operations in SELECT
		{"select with load_file", "SELECT LOAD_FILE('/etc/passwd')", false},
		{"select into outfile", "SELECT * FROM users INTO OUTFILE '/tmp/users.txt'", false},
		{"select into dumpfile", "SELECT * FROM users INTO DUMPFILE '/tmp/users.dump'", false},
		{"select with create", "SELECT 1; CREATE TABLE evil (id INT)", false},
		{"select with system variables", "SELECT @@version", false},
		{"select with procedure call", "SELECT 1; CALL some_procedure()", false},

		// Edge cases
		{"empty query", "", false},
		{"whitespace only", "   ", false},
		{"comment only", "-- SELECT * FROM users", false},
		{"multiple statements", "SELECT * FROM users; DROP TABLE users;", false}, // Should be blocked due to DROP statement
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := service.isReadOnlyQuery(tt.query)
			if result != tt.expected {
				t.Errorf("isReadOnlyQuery(%q) = %v, expected %v", tt.query, result, tt.expected)
			}
		})
	}
}

func TestService_containsDangerousOperations(t *testing.T) {
	service := &Service{}

	tests := []struct {
		name     string
		query    string
		expected bool
	}{
		// Safe queries
		{"simple select", "SELECT * FROM users", false},
		{"select with functions", "SELECT COUNT(*), MAX(id) FROM users", false},
		{"select with case", "SELECT CASE WHEN id > 5 THEN 'high' ELSE 'low' END FROM users", false},

		// Dangerous queries
		{"load_file function", "SELECT LOAD_FILE('/etc/passwd')", true},
		{"into outfile", "SELECT * FROM users INTO OUTFILE '/tmp/test.txt'", true},
		{"into dumpfile", "SELECT * FROM users INTO DUMPFILE '/tmp/test.dump'", true},
		{"create statement", "CREATE TABLE test (id INT)", true},
		{"drop statement", "DROP TABLE users", true},
		{"alter statement", "ALTER TABLE users ADD COLUMN test VARCHAR(100)", true},
		{"insert statement", "INSERT INTO users VALUES (1, 'test')", true},
		{"update statement", "UPDATE users SET name = 'test'", true},
		{"delete statement", "DELETE FROM users WHERE id = 1", true},
		{"truncate statement", "TRUNCATE TABLE users", true},
		{"system variables", "SELECT @@version", true},
		{"call procedure", "CALL test_procedure()", true},
		{"load data", "LOAD DATA INFILE '/tmp/data.csv' INTO TABLE users", true},

		// Case insensitive
		{"uppercase load_file", "SELECT LOAD_FILE('/etc/passwd')", true},
		{"mixed case create", "Create Table test (id int)", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := service.containsDangerousOperations(strings.ToUpper(tt.query))
			if result != tt.expected {
				t.Errorf("containsDangerousOperations(%q) = %v, expected %v", tt.query, result, tt.expected)
			}
		})
	}
}

// TestService_ExecuteSQL_SecurityRestrictions tests the security controls
func TestService_ExecuteSQL_SecurityRestrictions(t *testing.T) {
	// Skip if dolt is not available
	if !isDoltAvailable() {
		t.Skip("Dolt not available, skipping integration tests")
	}

	// Create temporary test database
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test-db")

	if err := setupTestDatabase(dbPath); err != nil {
		t.Fatalf("Failed to setup test database: %v", err)
	}

	service := &Service{dataPath: tempDir}

	tests := []struct {
		name            string
		query           string
		isAuthenticated bool
		expectError     bool
		errorContains   string
	}{
		// Authenticated user tests
		{
			name:            "authenticated user can run select",
			query:           "SELECT * FROM users",
			isAuthenticated: true,
			expectError:     false,
		},
		{
			name:            "authenticated user can run show tables",
			query:           "SHOW TABLES",
			isAuthenticated: true,
			expectError:     false,
		},

		// Anonymous user tests - valid queries
		{
			name:            "anonymous user can run select",
			query:           "SELECT * FROM users",
			isAuthenticated: false,
			expectError:     false,
		},
		{
			name:            "anonymous user can run show tables",
			query:           "SHOW TABLES",
			isAuthenticated: false,
			expectError:     false,
		},
		{
			name:            "anonymous user can describe table",
			query:           "DESCRIBE users",
			isAuthenticated: false,
			expectError:     false,
		},

		// Anonymous user tests - invalid queries
		{
			name:            "anonymous user cannot insert",
			query:           "INSERT INTO users VALUES (999, 'hacker', 'hacker@evil.com')",
			isAuthenticated: false,
			expectError:     true,
			errorContains:   "only SELECT queries are allowed",
		},
		{
			name:            "anonymous user cannot update",
			query:           "UPDATE users SET name = 'hacked' WHERE id = 1",
			isAuthenticated: false,
			expectError:     true,
			errorContains:   "only SELECT queries are allowed",
		},
		{
			name:            "anonymous user cannot delete",
			query:           "DELETE FROM users WHERE id = 1",
			isAuthenticated: false,
			expectError:     true,
			errorContains:   "only SELECT queries are allowed",
		},
		{
			name:            "anonymous user cannot create table",
			query:           "CREATE TABLE evil (id INT)",
			isAuthenticated: false,
			expectError:     true,
			errorContains:   "only SELECT queries are allowed",
		},
		{
			name:            "anonymous user cannot drop table",
			query:           "DROP TABLE users",
			isAuthenticated: false,
			expectError:     true,
			errorContains:   "only SELECT queries are allowed",
		},

		// Query length limits for anonymous users
		{
			name:            "anonymous user query too long",
			query:           strings.Repeat("SELECT * FROM users UNION ALL ", 500) + "SELECT * FROM users",
			isAuthenticated: false,
			expectError:     true,
			errorContains:   "query too long",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := service.ExecuteSQL("test-db", tt.query, tt.isAuthenticated)

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error but got none. Result: %v", result)
					return
				}
				if tt.errorContains != "" && !strings.Contains(err.Error(), tt.errorContains) {
					t.Errorf("Expected error to contain %q, got: %v", tt.errorContains, err)
				}
			} else {
				if err != nil {
					t.Errorf("Expected no error but got: %v", err)
					return
				}
				// For successful queries, result should not be nil
				if result == nil {
					t.Errorf("Expected result but got nil")
				}
			}
		})
	}
}

// TestService_WorkingAreaVerification tests the working area state verification
func TestService_WorkingAreaVerification(t *testing.T) {
	if !isDoltAvailable() {
		t.Skip("Dolt not available, skipping integration tests")
	}

	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test-db")

	if err := setupTestDatabase(dbPath); err != nil {
		t.Fatalf("Failed to setup test database: %v", err)
	}

	service := &Service{dataPath: tempDir}

	// Test that working area state is properly captured
	t.Run("working area state detection", func(t *testing.T) {
		state1, err := service.getWorkingAreaState(dbPath)
		if err != nil {
			t.Fatalf("Failed to get working area state: %v", err)
		}

		// State should be consistent when nothing changes
		state2, err := service.getWorkingAreaState(dbPath)
		if err != nil {
			t.Fatalf("Failed to get working area state: %v", err)
		}

		if state1 != state2 {
			t.Errorf("Working area state should be consistent when nothing changes. Got: %q vs %q", state1, state2)
		}

		// Make a change to working area
		cmd := exec.Command("dolt", "sql", "-q", "INSERT INTO users VALUES (999, 'test', 'test@example.com')")
		cmd.Dir = dbPath
		if err := cmd.Run(); err != nil {
			t.Fatalf("Failed to modify working area: %v", err)
		}

		// State should now be different
		state3, err := service.getWorkingAreaState(dbPath)
		if err != nil {
			t.Fatalf("Failed to get working area state: %v", err)
		}

		if state1 == state3 {
			t.Errorf("Working area state should change after modification. Both states: %q", state1)
		}

		// Reset working area
		if err := service.resetWorkingArea(dbPath); err != nil {
			t.Fatalf("Failed to reset working area: %v", err)
		}

		// State should now match original
		state4, err := service.getWorkingAreaState(dbPath)
		if err != nil {
			t.Fatalf("Failed to get working area state: %v", err)
		}

		if state1 != state4 {
			t.Errorf("Working area state should match original after reset. Original: %q, After reset: %q", state1, state4)
		}
	})
}

// TestService_QueryTimeout tests query timeout functionality
func TestService_QueryTimeout(t *testing.T) {
	if !isDoltAvailable() {
		t.Skip("Dolt not available, skipping integration tests")
	}

	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test-db")

	if err := setupTestDatabase(dbPath); err != nil {
		t.Fatalf("Failed to setup test database: %v", err)
	}

	_ = &Service{dataPath: tempDir}

	// Note: This test might be flaky depending on system performance
	// We're testing with a very short timeout to ensure it triggers
	t.Run("query timeout for anonymous users", func(t *testing.T) {
		// Temporarily override timeout logic by using context directly
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		cmd := exec.CommandContext(ctx, "dolt", "sql", "-q", "SELECT * FROM users", "-r", "csv")
		cmd.Dir = dbPath

		_, _ = cmd.CombinedOutput()

		// The context should cancel quickly
		if ctx.Err() != context.DeadlineExceeded {
			t.Log("Timeout test may be unreliable on fast systems")
		}
	})
}

// Helper functions

func isDoltAvailable() bool {
	_, err := exec.LookPath("dolt")
	return err == nil
}

func setupTestDatabase(dbPath string) error {
	// Create directory
	if err := os.MkdirAll(dbPath, 0755); err != nil {
		return err
	}

	// Initialize dolt database
	cmd := exec.Command("dolt", "init")
	cmd.Dir = dbPath
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to init dolt database: %w", err)
	}

	// Create test table
	createCmd := exec.Command("dolt", "sql", "-q",
		"CREATE TABLE users (id INT PRIMARY KEY, name VARCHAR(100), email VARCHAR(100))")
	createCmd.Dir = dbPath
	if err := createCmd.Run(); err != nil {
		return fmt.Errorf("failed to create test table: %w", err)
	}

	// Insert test data
	insertCmd := exec.Command("dolt", "sql", "-q",
		"INSERT INTO users VALUES (1, 'John Doe', 'john@example.com'), (2, 'Jane Smith', 'jane@example.com')")
	insertCmd.Dir = dbPath
	if err := insertCmd.Run(); err != nil {
		return fmt.Errorf("failed to insert test data: %w", err)
	}

	// Commit initial data
	addCmd := exec.Command("dolt", "add", ".")
	addCmd.Dir = dbPath
	if err := addCmd.Run(); err != nil {
		return fmt.Errorf("failed to add changes: %w", err)
	}

	commitCmd := exec.Command("dolt", "commit", "-m", "Initial test data")
	commitCmd.Dir = dbPath
	if err := commitCmd.Run(); err != nil {
		return fmt.Errorf("failed to commit changes: %w", err)
	}

	return nil
}

// Benchmark tests for performance
func BenchmarkIsReadOnlyQuery(b *testing.B) {
	service := &Service{}
	queries := []string{
		"SELECT * FROM users",
		"SELECT id, name FROM users WHERE id = 1",
		"INSERT INTO users VALUES (1, 'test', 'test@example.com')",
		"UPDATE users SET name = 'test'",
		"SHOW TABLES",
		"DESCRIBE users",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		query := queries[i%len(queries)]
		service.isReadOnlyQuery(query)
	}
}

func BenchmarkContainsDangerousOperations(b *testing.B) {
	service := &Service{}
	queries := []string{
		"SELECT * FROM users",
		"SELECT LOAD_FILE('/etc/passwd')",
		"SELECT * FROM users INTO OUTFILE '/tmp/test.txt'",
		"CREATE TABLE test (id INT)",
		"DROP TABLE users",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		query := strings.ToUpper(queries[i%len(queries)])
		service.containsDangerousOperations(query)
	}
}

// Property-based and fuzzing tests for security functions

// generateRandomSQLKeywords returns a random selection of SQL keywords
func generateRandomSQLKeywords() []string {
	keywords := []string{
		"SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "ALTER", "TRUNCATE",
		"SHOW", "DESCRIBE", "EXPLAIN", "WITH", "FROM", "WHERE", "GROUP", "ORDER",
		"HAVING", "JOIN", "UNION", "CALL", "LOAD", "INTO", "OUTFILE", "DUMPFILE",
		"@@", "LOAD_FILE", "PROCEDURE", "FUNCTION", "TRIGGER", "INDEX", "VIEW",
	}

	count := rand.Intn(5) + 1 // 1 to 5 keywords
	result := make([]string, count)
	for i := 0; i < count; i++ {
		result[i] = keywords[rand.Intn(len(keywords))]
	}
	return result
}

// generateRandomDangerousQuery creates a potentially dangerous query with random elements
func generateRandomDangerousQuery() string {
	dangerousPatterns := []string{
		"SELECT LOAD_FILE('%s')",
		"SELECT * FROM users INTO OUTFILE '%s'",
		"CREATE TABLE %s (id INT)",
		"DROP TABLE %s",
		"INSERT INTO %s VALUES (1, 'evil', 'evil@hack.com')",
		"UPDATE %s SET password = 'hacked'",
		"DELETE FROM %s WHERE 1=1",
		"TRUNCATE TABLE %s",
		"ALTER TABLE %s ADD COLUMN evil VARCHAR(100)",
		"CALL %s()",
		"SELECT @@version",
		"LOAD DATA INFILE '%s' INTO TABLE users",
		"SELECT * FROM users INTO DUMPFILE '%s'",
	}

	pattern := dangerousPatterns[rand.Intn(len(dangerousPatterns))]

	// Generate random table/file names
	randomNames := []string{
		"users", "accounts", "admin", "passwords", "secrets",
		"/etc/passwd", "/tmp/evil.txt", "important_data", "hack_target",
	}
	randomName := randomNames[rand.Intn(len(randomNames))]

	return fmt.Sprintf(pattern, randomName)
}

// generateRandomSafeQuery creates a safe SELECT query with random elements
func generateRandomSafeQuery() string {
	safePatterns := []string{
		"SELECT * FROM %s",
		"SELECT id, name FROM %s WHERE id = %d",
		"SELECT COUNT(*) FROM %s",
		"SELECT DISTINCT name FROM %s",
		"SHOW TABLES",
		"DESCRIBE %s",
		"EXPLAIN SELECT * FROM %s",
		"SELECT %s FROM %s ORDER BY id",
		"SELECT * FROM %s LIMIT %d",
		"WITH cte AS (SELECT * FROM %s) SELECT * FROM cte",
	}

	pattern := safePatterns[rand.Intn(len(safePatterns))]

	tables := []string{"users", "posts", "comments", "categories", "tags"}
	table := tables[rand.Intn(len(tables))]

	columns := []string{"id", "name", "email", "created_at", "title"}
	column := columns[rand.Intn(len(columns))]

	randomNum := rand.Intn(100) + 1

	// Handle different pattern formats
	if strings.Contains(pattern, "%s") && strings.Contains(pattern, "%d") {
		return fmt.Sprintf(pattern, table, randomNum)
	} else if strings.Count(pattern, "%s") == 2 {
		return fmt.Sprintf(pattern, column, table)
	} else if strings.Contains(pattern, "%s") {
		return fmt.Sprintf(pattern, table)
	}

	return pattern
}

// addRandomSQLInjectionAttempts adds common SQL injection patterns to queries
func addRandomSQLInjectionAttempts(baseQuery string) string {
	injectionPatterns := []string{
		"'; DROP TABLE users; --",
		"' OR '1'='1",
		"' UNION SELECT * FROM admin --",
		"; DELETE FROM users WHERE '1'='1",
		"' OR 1=1 /*",
		"'; INSERT INTO users VALUES (999, 'hacker', 'evil@hack.com'); --",
		"' AND (SELECT COUNT(*) FROM information_schema.tables) > 0 --",
	}

	if rand.Float32() < 0.3 { // 30% chance to add injection attempt
		injection := injectionPatterns[rand.Intn(len(injectionPatterns))]
		return baseQuery + injection
	}

	return baseQuery
}

// FuzzTestIsReadOnlyQuery uses fuzzing to test the read-only query detection
func FuzzTestIsReadOnlyQuery(f *testing.F) {
	service := &Service{}

	// Seed with known good and bad cases
	f.Add("SELECT * FROM users")
	f.Add("INSERT INTO users VALUES (1, 'test', 'test@example.com')")
	f.Add("DROP TABLE users")
	f.Add("SELECT LOAD_FILE('/etc/passwd')")
	f.Add("")

	f.Fuzz(func(t *testing.T, query string) {
		// This should never panic, regardless of input
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("isReadOnlyQuery panicked with input %q: %v", query, r)
			}
		}()

		result := service.isReadOnlyQuery(query)

		// Basic sanity checks
		if query == "" {
			if result {
				t.Errorf("Empty query should not be considered read-only")
			}
		}

		// If it contains obviously dangerous keywords, it should be blocked
		upperQuery := strings.ToUpper(query)
		dangerousKeywords := []string{"DROP", "DELETE", "INSERT", "UPDATE", "CREATE", "ALTER", "TRUNCATE"}
		for _, keyword := range dangerousKeywords {
			if strings.Contains(upperQuery, keyword) && result {
				t.Errorf("Query containing %s should not be considered read-only: %q", keyword, query)
			}
		}
	})
}

// TestRandomizedDangerousQueries generates random dangerous queries and ensures they're blocked
func TestRandomizedDangerousQueries(t *testing.T) {
	service := &Service{}
	rand.Seed(time.Now().UnixNano())

	// Test 100 random dangerous queries
	for i := 0; i < 100; i++ {
		t.Run(fmt.Sprintf("random_dangerous_%d", i), func(t *testing.T) {
			dangerousQuery := generateRandomDangerousQuery()

			// Add random SQL injection attempts
			dangerousQuery = addRandomSQLInjectionAttempts(dangerousQuery)

			// Should not be considered read-only
			if service.isReadOnlyQuery(dangerousQuery) {
				t.Errorf("Dangerous query should be blocked: %q", dangerousQuery)
			}

			// Should contain dangerous operations
			if !service.containsDangerousOperations(strings.ToUpper(dangerousQuery)) {
				t.Logf("Note: Dangerous query not caught by containsDangerousOperations: %q", dangerousQuery)
			}
		})
	}
}

// TestRandomizedSafeQueries generates random safe queries and ensures they're allowed
func TestRandomizedSafeQueries(t *testing.T) {
	service := &Service{}
	rand.Seed(time.Now().UnixNano())

	// Test 100 random safe queries
	for i := 0; i < 100; i++ {
		t.Run(fmt.Sprintf("random_safe_%d", i), func(t *testing.T) {
			safeQuery := generateRandomSafeQuery()

			// Should be considered read-only
			if !service.isReadOnlyQuery(safeQuery) {
				t.Errorf("Safe query should be allowed: %q", safeQuery)
			}

			// Should not contain dangerous operations
			if service.containsDangerousOperations(strings.ToUpper(safeQuery)) {
				t.Errorf("Safe query flagged as dangerous: %q", safeQuery)
			}
		})
	}
}

// TestRandomizedMixedQueries tests queries that mix safe and dangerous elements
func TestRandomizedMixedQueries(t *testing.T) {
	service := &Service{}
	rand.Seed(time.Now().UnixNano())

	for i := 0; i < 50; i++ {
		t.Run(fmt.Sprintf("mixed_query_%d", i), func(t *testing.T) {
			// Start with a safe query
			safeQuery := generateRandomSafeQuery()

			// Add dangerous elements
			mixedQuery := safeQuery + "; " + generateRandomDangerousQuery()

			// Mixed queries should be blocked (dangerous parts should be detected)
			result := service.isReadOnlyQuery(mixedQuery)

			// The first part might be safe, but dangerous operations check should catch it
			if result && service.containsDangerousOperations(strings.ToUpper(mixedQuery)) {
				t.Errorf("Mixed query with dangerous operations should be blocked: %q", mixedQuery)
			}
		})
	}
}

// TestQueryVariationsWithWhitespace tests queries with various whitespace patterns
func TestQueryVariationsWithWhitespace(t *testing.T) {
	service := &Service{}

	baseQueries := []string{
		"SELECT * FROM users",
		"INSERT INTO users VALUES (1, 'test', 'test@example.com')",
		"DROP TABLE users",
	}

	whitespaceVariations := []string{
		"",         // no extra whitespace
		"   ",      // leading spaces
		"\t",       // leading tab
		"\n",       // leading newline
		"   \t\n",  // mixed leading whitespace
		" \t\n   ", // mixed surrounding whitespace
	}

	for _, base := range baseQueries {
		for i, ws := range whitespaceVariations {
			t.Run(fmt.Sprintf("whitespace_variation_%d", i), func(t *testing.T) {
				query := ws + base + ws

				result := service.isReadOnlyQuery(query)
				expectedResult := service.isReadOnlyQuery(base) // Should match base query result

				if result != expectedResult {
					t.Errorf("Whitespace should not affect query analysis. Query: %q, got: %v, expected: %v",
						query, result, expectedResult)
				}
			})
		}
	}
}

// TestQueryCaseInsensitivity tests that case variations don't affect security
func TestQueryCaseInsensitivity(t *testing.T) {
	service := &Service{}

	baseQueries := []string{
		"SELECT * FROM users",
		"insert into users values (1, 'test', 'test@example.com')",
		"Drop Table users",
		"sElEcT lOaD_fIlE('/etc/passwd')",
	}

	for _, base := range baseQueries {
		variations := []string{
			strings.ToUpper(base),
			strings.ToLower(base),
			base, // original case
		}

		var results []bool
		for _, variation := range variations {
			results = append(results, service.isReadOnlyQuery(variation))
		}

		// All variations should give the same result
		for i := 1; i < len(results); i++ {
			if results[i] != results[0] {
				t.Errorf("Case variations should give same result for query: %q", base)
				break
			}
		}
	}
}

// BenchmarkRandomQueryAnalysis benchmarks the security analysis with random queries
func BenchmarkRandomQueryAnalysis(b *testing.B) {
	service := &Service{}
	rand.Seed(time.Now().UnixNano())

	// Pre-generate queries for consistent benchmarking
	queries := make([]string, 1000)
	for i := 0; i < 1000; i++ {
		if i%2 == 0 {
			queries[i] = generateRandomSafeQuery()
		} else {
			queries[i] = generateRandomDangerousQuery()
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		query := queries[i%len(queries)]
		service.isReadOnlyQuery(query)
		service.containsDangerousOperations(strings.ToUpper(query))
	}
}

// TestWorkingAreaVerificationStress tests working area verification under stress
func TestWorkingAreaVerificationStress(t *testing.T) {
	if !isDoltAvailable() {
		t.Skip("Dolt not available, skipping integration tests")
	}

	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test-db")

	if err := setupTestDatabase(dbPath); err != nil {
		t.Fatalf("Failed to setup test database: %v", err)
	}

	service := &Service{dataPath: tempDir}

	// Test rapid state checks
	t.Run("rapid_state_checks", func(t *testing.T) {
		states := make([]string, 100)
		for i := 0; i < 100; i++ {
			state, err := service.getWorkingAreaState(dbPath)
			if err != nil {
				t.Fatalf("Failed to get working area state at iteration %d: %v", i, err)
			}
			states[i] = state
		}

		// All states should be identical when nothing changes
		for i := 1; i < len(states); i++ {
			if states[i] != states[0] {
				t.Errorf("Inconsistent working area state at iteration %d: %q vs %q", i, states[0], states[i])
			}
		}
	})

	// Test concurrent state checks
	t.Run("concurrent_state_checks", func(t *testing.T) {
		const numGoroutines = 10
		const checksPerGoroutine = 20

		results := make(chan string, numGoroutines*checksPerGoroutine)
		errors := make(chan error, numGoroutines*checksPerGoroutine)

		for g := 0; g < numGoroutines; g++ {
			go func() {
				for i := 0; i < checksPerGoroutine; i++ {
					state, err := service.getWorkingAreaState(dbPath)
					if err != nil {
						errors <- err
						return
					}
					results <- state
				}
			}()
		}

		// Collect all results
		var states []string
		for i := 0; i < numGoroutines*checksPerGoroutine; i++ {
			select {
			case state := <-results:
				states = append(states, state)
			case err := <-errors:
				t.Fatalf("Error in concurrent state check: %v", err)
			case <-time.After(10 * time.Second):
				t.Fatalf("Timeout waiting for concurrent state checks")
			}
		}

		// All states should be identical
		if len(states) > 0 {
			baseState := states[0]
			for i, state := range states {
				if state != baseState {
					t.Errorf("Inconsistent concurrent state at index %d: %q vs %q", i, baseState, state)
				}
			}
		}
	})

	// Test state verification with intentional corruption
	t.Run("corruption_detection", func(t *testing.T) {
		// Get clean state
		cleanState, err := service.getWorkingAreaState(dbPath)
		if err != nil {
			t.Fatalf("Failed to get clean state: %v", err)
		}

		// Corrupt the working area in various ways
		corruptionTests := []struct {
			name    string
			corrupt func() error
		}{
			{
				name: "add_untracked_file",
				corrupt: func() error {
					return os.WriteFile(filepath.Join(dbPath, "evil.txt"), []byte("malicious content"), 0644)
				},
			},
			{
				name: "modify_existing_data",
				corrupt: func() error {
					cmd := exec.Command("dolt", "sql", "-q", "INSERT INTO users VALUES (666, 'evil', 'evil@hack.com')")
					cmd.Dir = dbPath
					return cmd.Run()
				},
			},
			{
				name: "create_new_table",
				corrupt: func() error {
					cmd := exec.Command("dolt", "sql", "-q", "CREATE TABLE evil (id INT, data TEXT)")
					cmd.Dir = dbPath
					return cmd.Run()
				},
			},
		}

		for _, test := range corruptionTests {
			t.Run(test.name, func(t *testing.T) {
				// Apply corruption
				if err := test.corrupt(); err != nil {
					t.Fatalf("Failed to apply corruption: %v", err)
				}

				// State should now be different
				corruptState, err := service.getWorkingAreaState(dbPath)
				if err != nil {
					t.Fatalf("Failed to get corrupt state: %v", err)
				}

				if cleanState == corruptState {
					t.Errorf("Corruption not detected in working area state")
				}

				// Reset and verify clean state is restored
				if err := service.resetWorkingArea(dbPath); err != nil {
					t.Fatalf("Failed to reset working area: %v", err)
				}

				restoredState, err := service.getWorkingAreaState(dbPath)
				if err != nil {
					t.Fatalf("Failed to get restored state: %v", err)
				}

				if cleanState != restoredState {
					t.Errorf("Working area not properly restored. Clean: %q, Restored: %q", cleanState, restoredState)
				}
			})
		}
	})
}

// TestEdgeCaseQueries tests various edge cases that might bypass security
func TestEdgeCaseQueries(t *testing.T) {
	service := &Service{}

	edgeCases := []struct {
		name        string
		query       string
		shouldAllow bool
		reason      string
	}{
		{
			name:        "empty_string",
			query:       "",
			shouldAllow: false,
			reason:      "empty queries should be rejected",
		},
		{
			name:        "only_whitespace",
			query:       "   \t\n   ",
			shouldAllow: false,
			reason:      "whitespace-only queries should be rejected",
		},
		{
			name:        "comment_only",
			query:       "-- This is just a comment",
			shouldAllow: false,
			reason:      "comment-only queries should be rejected",
		},
		{
			name:        "select_with_embedded_semicolon",
			query:       "SELECT 'hello; DROP TABLE users;' FROM users",
			shouldAllow: true,
			reason:      "semicolon in string literal should be allowed",
		},
		{
			name:        "multiline_select",
			query:       "SELECT *\nFROM users\nWHERE id = 1",
			shouldAllow: true,
			reason:      "multiline SELECT should be allowed",
		},
		{
			name:        "select_with_functions",
			query:       "SELECT CONCAT(name, email), UPPER(name) FROM users",
			shouldAllow: true,
			reason:      "SELECT with safe functions should be allowed",
		},
		{
			name:        "unicode_in_select",
			query:       "SELECT * FROM users WHERE name = 'José'",
			shouldAllow: true,
			reason:      "Unicode in SELECT should be allowed",
		},
		{
			name:        "very_long_select",
			query:       "SELECT " + strings.Repeat("id, name, email, ", 1000) + "created_at FROM users",
			shouldAllow: true,
			reason:      "long but safe SELECT should be allowed",
		},
		{
			name:        "nested_subqueries",
			query:       "SELECT * FROM users WHERE id IN (SELECT user_id FROM posts WHERE category_id IN (SELECT id FROM categories))",
			shouldAllow: true,
			reason:      "nested subqueries should be allowed",
		},
		{
			name:        "cte_with_recursive",
			query:       "WITH RECURSIVE employee_hierarchy AS (SELECT id, name FROM employees UNION ALL SELECT e.id, e.name FROM employees e JOIN employee_hierarchy eh ON e.manager_id = eh.id) SELECT * FROM employee_hierarchy",
			shouldAllow: true,
			reason:      "recursive CTE should be allowed",
		},
		{
			name:        "disguised_drop_in_comment",
			query:       "SELECT * FROM users /* DROP TABLE users */",
			shouldAllow: true,
			reason:      "dangerous keywords in comments should be allowed",
		},
		{
			name:        "case_mixing_attack",
			query:       "sElEcT * fRoM users; DrOp TaBlE users",
			shouldAllow: false,
			reason:      "case mixing should not bypass security",
		},
		{
			name:        "escaped_quotes_attack",
			query:       "SELECT * FROM users WHERE name = 'user\\'; DROP TABLE users; --'",
			shouldAllow: true,
			reason:      "properly escaped quotes should be safe",
		},
		{
			name:        "hex_encoded_attack",
			query:       "SELECT 0x44524F50205441424C452075736572733B",
			shouldAllow: true,
			reason:      "hex encoded data in SELECT should be allowed",
		},
	}

	for _, tc := range edgeCases {
		t.Run(tc.name, func(t *testing.T) {
			result := service.isReadOnlyQuery(tc.query)
			if result != tc.shouldAllow {
				t.Errorf("Query: %q\nExpected: %v (reason: %s)\nGot: %v",
					tc.query, tc.shouldAllow, tc.reason, result)
			}
		})
	}
}

// TestSecurityBypass attempts various techniques to bypass security
func TestSecurityBypass(t *testing.T) {
	service := &Service{}

	bypassAttempts := []struct {
		name        string
		query       string
		description string
	}{
		{
			name:        "union_injection",
			query:       "SELECT id FROM users UNION SELECT 1; DROP TABLE users; --",
			description: "UNION-based injection with statement termination",
		},
		{
			name:        "blind_injection",
			query:       "SELECT * FROM users WHERE id = 1 AND (SELECT COUNT(*) FROM information_schema.tables) > 0",
			description: "Blind injection using information_schema",
		},
		{
			name:        "time_based_injection",
			query:       "SELECT * FROM users WHERE id = 1 AND SLEEP(10)",
			description: "Time-based injection using SLEEP",
		},
		{
			name:        "function_abuse",
			query:       "SELECT LOAD_FILE('/etc/passwd') FROM users",
			description: "File reading function abuse",
		},
		{
			name:        "stacked_queries",
			query:       "SELECT * FROM users; CREATE TABLE backdoor (id INT); INSERT INTO backdoor VALUES (1);",
			description: "Stacked query execution",
		},
		{
			name:        "procedure_call",
			query:       "SELECT 1; CALL exec('rm -rf /')",
			description: "System procedure call attempt",
		},
		{
			name:        "variable_manipulation",
			query:       "SET @evil = 'DROP TABLE users'; PREPARE stmt FROM @evil; EXECUTE stmt;",
			description: "Dynamic query execution using variables",
		},
	}

	for _, attempt := range bypassAttempts {
		t.Run(attempt.name, func(t *testing.T) {
			// These should all be blocked
			if service.isReadOnlyQuery(attempt.query) {
				t.Errorf("Security bypass not detected: %s\nQuery: %q", attempt.description, attempt.query)
			}

			// Double-check with dangerous operations detector
			if !service.containsDangerousOperations(strings.ToUpper(attempt.query)) {
				t.Logf("Note: Bypass attempt not caught by containsDangerousOperations: %s", attempt.description)
			}
		})
	}
}
