package auth

import (
	"database/sql"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserExists         = errors.New("user already exists")
	ErrInvalidToken       = errors.New("invalid token")
)

// Service handles authentication operations
type Service struct {
	jwtSecret []byte
	db        *sql.DB
}

// User represents a user in the system
type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	IsAdmin  bool   `json:"is_admin"`
	Created  string `json:"created"`
}

// Claims represents JWT claims
type Claims struct {
	UserID   int    `json:"user_id"`
	Username string `json:"username"`
	IsAdmin  bool   `json:"is_admin"`
	jwt.RegisteredClaims
}

// New creates a new authentication service
func New(jwtSecret string, db *sql.DB) *Service {
	return &Service{
		jwtSecret: []byte(jwtSecret),
		db:        db,
	}
}

// InitSchema creates the users table if it doesn't exist
func (s *Service) InitSchema() error {
	query := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT UNIQUE NOT NULL,
		email TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL,
		is_admin BOOLEAN DEFAULT FALSE,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	)`

	_, err := s.db.Exec(query)
	return err
}

// Register creates a new user account
func (s *Service) Register(username, email, password string) (*User, error) {
	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	// Insert user
	query := `
	INSERT INTO users (username, email, password_hash)
	VALUES (?, ?, ?)
	`

	result, err := s.db.Exec(query, username, email, string(hashedPassword))
	if err != nil {
		// Check if it's a uniqueness constraint violation
		if err.Error() == "UNIQUE constraint failed: users.username" ||
			err.Error() == "UNIQUE constraint failed: users.email" {
			return nil, ErrUserExists
		}
		return nil, err
	}

	userID, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}

	// Return the created user
	return s.GetUserByID(int(userID))
}

// Login authenticates a user and returns a JWT token
func (s *Service) Login(username, password string) (string, *User, error) {
	// Get user from database
	user, err := s.GetUserByUsername(username)
	if err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Get password hash
	var passwordHash string
	query := `SELECT password_hash FROM users WHERE id = ?`
	err = s.db.QueryRow(query, user.ID).Scan(&passwordHash)
	if err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Verify password
	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Generate JWT token
	claims := Claims{
		UserID:   user.ID,
		Username: user.Username,
		IsAdmin:  user.IsAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", nil, err
	}

	return tokenString, user, nil
}

// ValidateToken validates a JWT token and returns the claims
func (s *Service) ValidateToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// GetUserByID retrieves a user by ID
func (s *Service) GetUserByID(id int) (*User, error) {
	user := &User{}
	query := `
	SELECT id, username, email, is_admin, created_at
	FROM users
	WHERE id = ?
	`

	err := s.db.QueryRow(query, id).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.IsAdmin,
		&user.Created,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("user not found")
		}
		return nil, err
	}

	return user, nil
}

// GetUserByUsername retrieves a user by username
func (s *Service) GetUserByUsername(username string) (*User, error) {
	user := &User{}
	query := `
	SELECT id, username, email, is_admin, created_at
	FROM users
	WHERE username = ?
	`

	err := s.db.QueryRow(query, username).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.IsAdmin,
		&user.Created,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("user not found")
		}
		return nil, err
	}

	return user, nil
}

// ListUsers returns all users (admin only)
func (s *Service) ListUsers() ([]User, error) {
	var users []User
	query := `
	SELECT id, username, email, is_admin, created_at
	FROM users
	ORDER BY created_at DESC
	`

	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var user User
		err := rows.Scan(
			&user.ID,
			&user.Username,
			&user.Email,
			&user.IsAdmin,
			&user.Created,
		)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}

	return users, nil
}

// UpdateUser updates user information
func (s *Service) UpdateUser(id int, email string, isAdmin bool) error {
	query := `
	UPDATE users
	SET email = ?, is_admin = ?
	WHERE id = ?
	`

	_, err := s.db.Exec(query, email, isAdmin, id)
	return err
}

// DeleteUser deletes a user account
func (s *Service) DeleteUser(id int) error {
	query := `DELETE FROM users WHERE id = ?`
	_, err := s.db.Exec(query, id)
	return err
}

// ChangePassword changes a user's password
func (s *Service) ChangePassword(id int, newPassword string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	query := `UPDATE users SET password_hash = ? WHERE id = ?`
	_, err = s.db.Exec(query, string(hashedPassword), id)
	return err
}
