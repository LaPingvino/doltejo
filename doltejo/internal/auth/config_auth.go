package auth

import (
	"errors"
	"time"

	"doltejo.org/doltejo/internal/config"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// ConfigAuthService handles authentication using config file
type ConfigAuthService struct {
	config    *config.Config
	jwtSecret []byte
}

// NewConfigAuthService creates a new config-based authentication service
func NewConfigAuthService(cfg *config.Config) *ConfigAuthService {
	return &ConfigAuthService{
		config:    cfg,
		jwtSecret: []byte(cfg.Server.JWTSecret),
	}
}

// Login authenticates a user against the config file and returns a JWT token
func (s *ConfigAuthService) Login(username, password string) (string, *ConfigUser, error) {
	// Get user from config
	configUser, err := s.config.GetUserByUsername(username)
	if err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Verify password against bcrypt hash
	if err := bcrypt.CompareHashAndPassword([]byte(configUser.PasswordHash), []byte(password)); err != nil {
		return "", nil, ErrInvalidCredentials
	}

	// Create user object for response
	user := &ConfigUser{
		Username: configUser.Username,
		Email:    configUser.Email,
		IsAdmin:  configUser.IsAdmin(),
		Role:     configUser.Role,
		Enabled:  configUser.Enabled,
	}

	// Generate JWT token
	claims := ConfigClaims{
		Username: user.Username,
		IsAdmin:  user.IsAdmin,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.Username,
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
func (s *ConfigAuthService) ValidateToken(tokenString string) (*ConfigClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &ConfigClaims{}, func(token *jwt.Token) (interface{}, error) {
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(*ConfigClaims)
	if !ok || !token.Valid {
		return nil, ErrInvalidToken
	}

	// Verify user still exists and is enabled in config
	_, err = s.config.GetUserByUsername(claims.Username)
	if err != nil {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// GetUserByUsername retrieves a user by username from config
func (s *ConfigAuthService) GetUserByUsername(username string) (*ConfigUser, error) {
	configUser, err := s.config.GetUserByUsername(username)
	if err != nil {
		return nil, errors.New("user not found")
	}

	return &ConfigUser{
		Username: configUser.Username,
		Email:    configUser.Email,
		IsAdmin:  configUser.IsAdmin(),
		Role:     configUser.Role,
		Enabled:  configUser.Enabled,
	}, nil
}

// ListUsers returns all users from config
func (s *ConfigAuthService) ListUsers() ([]ConfigUser, error) {
	var users []ConfigUser

	for _, configUser := range s.config.Auth.Users {
		user := ConfigUser{
			Username: configUser.Username,
			Email:    configUser.Email,
			IsAdmin:  configUser.IsAdmin(),
			Role:     configUser.Role,
			Enabled:  configUser.Enabled,
		}
		users = append(users, user)
	}

	return users, nil
}

// ChangePassword is not supported for config-based auth
func (s *ConfigAuthService) ChangePassword(username, newPassword string) error {
	return errors.New("password changes not supported for config-based authentication")
}

// ConfigUser represents a user from config file
type ConfigUser struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	IsAdmin  bool   `json:"is_admin"`
	Role     string `json:"role"`
	Enabled  bool   `json:"enabled"`
}

// ConfigClaims represents JWT claims for config-based auth
type ConfigClaims struct {
	Username string `json:"username"`
	IsAdmin  bool   `json:"is_admin"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// HashPassword generates a bcrypt hash for a password (utility function)
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// ValidatePassword checks if a password meets security requirements
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return errors.New("password must be at least 8 characters long")
	}

	// Add more password complexity checks if needed
	hasUpper := false
	hasLower := false
	hasDigit := false

	for _, char := range password {
		switch {
		case 'A' <= char && char <= 'Z':
			hasUpper = true
		case 'a' <= char && char <= 'z':
			hasLower = true
		case '0' <= char && char <= '9':
			hasDigit = true
		}
	}

	if !hasUpper {
		return errors.New("password must contain at least one uppercase letter")
	}
	if !hasLower {
		return errors.New("password must contain at least one lowercase letter")
	}
	if !hasDigit {
		return errors.New("password must contain at least one digit")
	}

	return nil
}
