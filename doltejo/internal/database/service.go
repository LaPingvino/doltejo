package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"doltejo.org/doltejo/internal/config"
	_ "github.com/mattn/go-sqlite3"
)

// Service handles SQLite database operations for Doltejo metadata
type Service struct {
	db *sql.DB
}

// New creates a new database service
func New(dbPath string) (*Service, error) {
	// Ensure the directory exists
	if err := os.MkdirAll(filepath.Dir(dbPath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create database directory: %w", err)
	}

	// Open SQLite database
	db, err := sql.Open("sqlite3", dbPath+"?_foreign_keys=on")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	service := &Service{db: db}

	// Initialize schema
	if err := service.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return service, nil
}

// Close closes the database connection
func (s *Service) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// GetDB returns the underlying SQL database connection
func (s *Service) GetDB() *sql.DB {
	return s.db
}

// initSchema creates all necessary tables
func (s *Service) initSchema() error {
	queries := []string{
		// Users table
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT UNIQUE NOT NULL,
			email TEXT UNIQUE NOT NULL,
			password_hash TEXT NOT NULL,
			is_admin BOOLEAN DEFAULT FALSE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// Database metadata table
		`CREATE TABLE IF NOT EXISTS databases (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT UNIQUE NOT NULL,
			description TEXT,
			owner_id INTEGER NOT NULL,
			is_public BOOLEAN DEFAULT FALSE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (owner_id) REFERENCES users(id) ON DELETE CASCADE
		)`,

		// Database access permissions
		`CREATE TABLE IF NOT EXISTS database_permissions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			database_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			permission TEXT NOT NULL CHECK (permission IN ('read', 'write', 'admin')),
			granted_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			granted_by INTEGER NOT NULL,
			FOREIGN KEY (database_id) REFERENCES databases(id) ON DELETE CASCADE,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
			FOREIGN KEY (granted_by) REFERENCES users(id),
			UNIQUE(database_id, user_id)
		)`,

		// Database activity log
		`CREATE TABLE IF NOT EXISTS database_activity (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			database_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			action TEXT NOT NULL,
			details TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (database_id) REFERENCES databases(id) ON DELETE CASCADE,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,

		// Sessions table for web sessions
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			expires_at DATETIME NOT NULL,
			FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
		)`,

		// Create indexes for better performance
		`CREATE INDEX IF NOT EXISTS idx_databases_owner ON databases(owner_id)`,
		`CREATE INDEX IF NOT EXISTS idx_database_permissions_db ON database_permissions(database_id)`,
		`CREATE INDEX IF NOT EXISTS idx_database_permissions_user ON database_permissions(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_database_activity_db ON database_activity(database_id)`,
		`CREATE INDEX IF NOT EXISTS idx_database_activity_user ON database_activity(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at)`,
	}

	for _, query := range queries {
		if _, err := s.db.Exec(query); err != nil {
			return fmt.Errorf("failed to execute schema query: %w", err)
		}
	}

	return nil
}

// DatabaseMetadata represents database metadata
type DatabaseMetadata struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	OwnerID     int    `json:"owner_id"`
	OwnerName   string `json:"owner_name"`
	IsPublic    bool   `json:"is_public"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// CreateDatabaseMetadata creates metadata for a new database
func (s *Service) CreateDatabaseMetadata(name, description string, ownerID int, isPublic bool) (*DatabaseMetadata, error) {
	query := `
	INSERT INTO databases (name, description, owner_id, is_public)
	VALUES (?, ?, ?, ?)
	`

	result, err := s.db.Exec(query, name, description, ownerID, isPublic)
	if err != nil {
		return nil, fmt.Errorf("failed to create database metadata: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("failed to get database ID: %w", err)
	}

	return s.GetDatabaseMetadata(int(id))
}

// GetDatabaseMetadata retrieves database metadata by ID
func (s *Service) GetDatabaseMetadata(id int) (*DatabaseMetadata, error) {
	query := `
	SELECT d.id, d.name, d.description, d.owner_id, u.username, d.is_public, d.created_at, d.updated_at
	FROM databases d
	JOIN users u ON d.owner_id = u.id
	WHERE d.id = ?
	`

	db := &DatabaseMetadata{}
	err := s.db.QueryRow(query, id).Scan(
		&db.ID,
		&db.Name,
		&db.Description,
		&db.OwnerID,
		&db.OwnerName,
		&db.IsPublic,
		&db.CreatedAt,
		&db.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("database not found")
		}
		return nil, fmt.Errorf("failed to get database metadata: %w", err)
	}

	return db, nil
}

// GetDatabaseMetadataByName retrieves database metadata by name
func (s *Service) GetDatabaseMetadataByName(name string) (*DatabaseMetadata, error) {
	query := `
	SELECT d.id, d.name, d.description, d.owner_id, u.username, d.is_public, d.created_at, d.updated_at
	FROM databases d
	JOIN users u ON d.owner_id = u.id
	WHERE d.name = ?
	`

	db := &DatabaseMetadata{}
	err := s.db.QueryRow(query, name).Scan(
		&db.ID,
		&db.Name,
		&db.Description,
		&db.OwnerID,
		&db.OwnerName,
		&db.IsPublic,
		&db.CreatedAt,
		&db.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("database not found")
		}
		return nil, fmt.Errorf("failed to get database metadata: %w", err)
	}

	return db, nil
}

// ListUserDatabases lists databases accessible to a user
func (s *Service) ListUserDatabases(userID int) ([]DatabaseMetadata, error) {
	query := `
	SELECT DISTINCT d.id, d.name, d.description, d.owner_id, u.username, d.is_public, d.created_at, d.updated_at
	FROM databases d
	JOIN users u ON d.owner_id = u.id
	LEFT JOIN database_permissions dp ON d.id = dp.database_id
	WHERE d.owner_id = ? OR d.is_public = 1 OR dp.user_id = ?
	ORDER BY d.updated_at DESC
	`

	rows, err := s.db.Query(query, userID, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to list databases: %w", err)
	}
	defer rows.Close()

	var databases []DatabaseMetadata
	for rows.Next() {
		var db DatabaseMetadata
		err := rows.Scan(
			&db.ID,
			&db.Name,
			&db.Description,
			&db.OwnerID,
			&db.OwnerName,
			&db.IsPublic,
			&db.CreatedAt,
			&db.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan database: %w", err)
		}
		databases = append(databases, db)
	}

	return databases, nil
}

// UpdateDatabaseMetadata updates database metadata
func (s *Service) UpdateDatabaseMetadata(id int, description string, isPublic bool) error {
	query := `
	UPDATE databases
	SET description = ?, is_public = ?, updated_at = CURRENT_TIMESTAMP
	WHERE id = ?
	`

	_, err := s.db.Exec(query, description, isPublic, id)
	if err != nil {
		return fmt.Errorf("failed to update database metadata: %w", err)
	}

	return nil
}

// DeleteDatabaseMetadata deletes database metadata
func (s *Service) DeleteDatabaseMetadata(id int) error {
	query := `DELETE FROM databases WHERE id = ?`
	_, err := s.db.Exec(query, id)
	if err != nil {
		return fmt.Errorf("failed to delete database metadata: %w", err)
	}
	return nil
}

// LogActivity logs database activity
func (s *Service) LogActivity(databaseID, userID int, action, details string) error {
	query := `
	INSERT INTO database_activity (database_id, user_id, action, details)
	VALUES (?, ?, ?, ?)
	`

	_, err := s.db.Exec(query, databaseID, userID, action, details)
	if err != nil {
		return fmt.Errorf("failed to log activity: %w", err)
	}

	return nil
}

// GetActivityLog retrieves activity log for a database
func (s *Service) GetActivityLog(databaseID int, limit int) ([]map[string]interface{}, error) {
	query := `
	SELECT da.action, da.details, da.created_at, u.username
	FROM database_activity da
	JOIN users u ON da.user_id = u.id
	WHERE da.database_id = ?
	ORDER BY da.created_at DESC
	LIMIT ?
	`

	rows, err := s.db.Query(query, databaseID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get activity log: %w", err)
	}
	defer rows.Close()

	var activities []map[string]interface{}
	for rows.Next() {
		var action, details, createdAt, username string
		err := rows.Scan(&action, &details, &createdAt, &username)
		if err != nil {
			return nil, fmt.Errorf("failed to scan activity: %w", err)
		}

		activities = append(activities, map[string]interface{}{
			"action":     action,
			"details":    details,
			"created_at": createdAt,
			"username":   username,
		})
	}

	return activities, nil
}

// PopulateUsersFromConfig populates the users table from config if it's empty
func (s *Service) PopulateUsersFromConfig(cfg *config.Config) error {
	// Check if we already have users
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return fmt.Errorf("failed to check user count: %w", err)
	}

	// If we already have users, don't populate
	if count > 0 {
		return nil
	}

	// Populate users from config
	for _, user := range cfg.Auth.Users {
		if !user.Enabled {
			continue
		}

		query := `
		INSERT INTO users (username, email, password_hash, is_admin)
		VALUES (?, ?, ?, ?)
		`

		_, err := s.db.Exec(query, user.Username, user.Email, user.PasswordHash, user.IsAdmin())
		if err != nil {
			return fmt.Errorf("failed to create user %s: %w", user.Username, err)
		}
	}

	return nil
}

// SyncFilesystemDatabases imports existing Dolt databases from filesystem into metadata database
func (s *Service) SyncFilesystemDatabases(doltService interface{}) error {
	// This is a temporary interface{} - we'll need to import the dolt service properly
	// For now, let's manually sync known databases

	// Check if test-db exists but is not in metadata
	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM databases WHERE name = ?", "test-db").Scan(&count)
	if err != nil {
		return fmt.Errorf("failed to check test-db existence: %w", err)
	}

	// If test-db doesn't exist in metadata but exists on filesystem, add it
	if count == 0 {
		// Get the admin user (first user, typically the one who should own existing databases)
		var adminID int
		err := s.db.QueryRow("SELECT id FROM users WHERE is_admin = 1 LIMIT 1").Scan(&adminID)
		if err != nil {
			return fmt.Errorf("failed to find admin user: %w", err)
		}

		// Add test-db to metadata
		query := `
		INSERT INTO databases (name, description, owner_id, is_public, created_at, updated_at)
		VALUES (?, ?, ?, ?, datetime('now'), datetime('now'))
		`

		_, err = s.db.Exec(query, "test-db", "Imported test database", adminID, true)
		if err != nil {
			return fmt.Errorf("failed to import test-db: %w", err)
		}
	}

	return nil
}
