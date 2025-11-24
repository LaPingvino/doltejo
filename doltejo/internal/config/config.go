package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the application configuration
type Config struct {
	Server ServerConfig `yaml:"server"`
	Auth   AuthConfig   `yaml:"auth"`
	Dolt   DoltConfig   `yaml:"dolt"`
}

// ServerConfig contains server-specific settings
type ServerConfig struct {
	Port         int    `yaml:"port"`
	Host         string `yaml:"host"`
	BaseURL      string `yaml:"base_url"` // Base URL for clone operations (e.g., "https://your-domain.com")
	JWTSecret    string `yaml:"jwt_secret"`
	SessionName  string `yaml:"session_name"`
	TemplateDir  string `yaml:"template_dir"`
	StaticDir    string `yaml:"static_dir"`
	DatabasePath string `yaml:"database_path"`
}

// AuthConfig contains authentication settings
type AuthConfig struct {
	Method            string `yaml:"method"`             // "config" or "database"
	AllowRegistration bool   `yaml:"allow_registration"` // Allow new user registrations
	Users             []User `yaml:"users"`
}

// User represents a user in the config file
type User struct {
	Username     string `yaml:"username"`
	PasswordHash string `yaml:"password_hash"`
	Email        string `yaml:"email"`
	Role         string `yaml:"role"` // "admin" or "user"
	Enabled      bool   `yaml:"enabled"`
}

// DoltConfig contains Dolt-specific settings
type DoltConfig struct {
	DataPath            string           `yaml:"data_path"`
	DefaultTimeout      time.Duration    `yaml:"default_timeout"`
	AnonymousTimeout    time.Duration    `yaml:"anonymous_timeout"`
	MaxQueryLength      int              `yaml:"max_query_length"`
	EnableLogging       bool             `yaml:"enable_logging"`
	SecurityLogPath     string           `yaml:"security_log_path"`
	WorkingAreaChecking bool             `yaml:"working_area_checking"`
	RemoteAPI           DoltRemoteConfig `yaml:"remote_api"`
}

// DoltRemoteConfig contains settings for Dolt remote API server (for clone operations)
type DoltRemoteConfig struct {
	Enabled   bool   `yaml:"enabled"`
	Port      int    `yaml:"port"`
	Host      string `yaml:"host"`
	ReadOnly  bool   `yaml:"read_only"`
	ConfigDir string `yaml:"config_dir"`
}

// DefaultConfig returns a config with sensible defaults
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Port:         3000,
			Host:         "localhost",
			JWTSecret:    "change-this-secret-in-production",
			SessionName:  "doltejo-session",
			TemplateDir:  "./web/templates",
			StaticDir:    "./web/static",
			DatabasePath: "./data/doltejo.db",
		},
		Auth: AuthConfig{
			Method:            "config",
			AllowRegistration: false,
			Users: []User{
				{
					Username:     "admin",
					PasswordHash: "$2a$10$dummy.hash.replace.with.real.bcrypt.hash",
					Email:        "admin@localhost",
					Role:         "admin",
					Enabled:      true,
				},
			},
		},
		Dolt: DoltConfig{
			DataPath:            "./data/databases",
			DefaultTimeout:      30 * time.Second,
			AnonymousTimeout:    10 * time.Second,
			MaxQueryLength:      10000,
			EnableLogging:       true,
			SecurityLogPath:     "./logs/security.log",
			WorkingAreaChecking: true,
			RemoteAPI: DoltRemoteConfig{
				Enabled:   true,
				Port:      50051,
				Host:      "0.0.0.0",
				ReadOnly:  false,
				ConfigDir: "./data/dolt-config",
			},
		},
	}
}

// LoadConfig loads configuration from a file, falling back to defaults
func LoadConfig(filename string) (*Config, error) {
	// Start with defaults
	config := DefaultConfig()

	// If file doesn't exist, return defaults
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		return config, nil
	}

	// Read config file
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// Parse YAML
	if err := yaml.Unmarshal(data, config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Validate config
	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return config, nil
}

// SaveConfig saves the configuration to a file
func (c *Config) SaveConfig(filename string) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(filename, data, 0600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	return nil
}

// Validate checks if the configuration is valid
func (c *Config) Validate() error {
	// Validate server config
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("server port must be between 1 and 65535")
	}
	if c.Server.JWTSecret == "" || c.Server.JWTSecret == "change-this-secret-in-production" {
		return fmt.Errorf("jwt_secret must be set to a secure value")
	}

	// Validate auth config
	if c.Auth.Method != "config" && c.Auth.Method != "database" {
		return fmt.Errorf("auth method must be 'config' or 'database'")
	}

	if c.Auth.Method == "config" {
		if len(c.Auth.Users) == 0 {
			return fmt.Errorf("at least one user must be configured when using config auth")
		}

		for i, user := range c.Auth.Users {
			if user.Username == "" {
				return fmt.Errorf("user %d: username cannot be empty", i)
			}
			if user.PasswordHash == "" || user.PasswordHash == "$2a$10$dummy.hash.replace.with.real.bcrypt.hash" {
				return fmt.Errorf("user %s: password_hash must be set to a valid bcrypt hash", user.Username)
			}
			if user.Role != "admin" && user.Role != "user" {
				return fmt.Errorf("user %s: role must be 'admin' or 'user'", user.Username)
			}
		}
	}

	// Validate Dolt config
	if c.Dolt.DataPath == "" {
		return fmt.Errorf("dolt data_path cannot be empty")
	}
	if c.Dolt.DefaultTimeout <= 0 {
		return fmt.Errorf("dolt default_timeout must be positive")
	}
	if c.Dolt.AnonymousTimeout <= 0 {
		return fmt.Errorf("dolt anonymous_timeout must be positive")
	}

	return nil
}

// GetUserByUsername finds a user by username in the config
func (c *Config) GetUserByUsername(username string) (*User, error) {
	if c.Auth.Method != "config" {
		return nil, fmt.Errorf("config auth is not enabled")
	}

	for _, user := range c.Auth.Users {
		if user.Username == username && user.Enabled {
			return &user, nil
		}
	}

	return nil, fmt.Errorf("user not found")
}

// IsAdmin checks if a user has admin role
func (u *User) IsAdmin() bool {
	return u.Role == "admin"
}

// GenerateExampleConfig creates an example configuration file
func GenerateExampleConfig(filename string) error {
	// Add example comment
	exampleYAML := `# Doltejo Configuration File
#
# This file contains all configuration for the Doltejo database collaboration platform.
#
# IMPORTANT:
# - Change the jwt_secret in production!
# - Generate password hashes using: doltejo hash-password <password>
# - Keep this file secure (permissions 600)

server:
  port: 3000
  host: "localhost"
  jwt_secret: "CHANGE-THIS-TO-A-SECURE-RANDOM-STRING-IN-PRODUCTION"
  session_name: "doltejo-session"
  template_dir: "./web/templates"
  static_dir: "./web/static"
  database_path: "./data/doltejo.db"

auth:
  method: "config"  # Use "database" for database-based auth
  allow_registration: false  # Set to true to allow new user registrations
  users:
    - username: "admin"
      password_hash: "$2a$10$REPLACE.WITH.REAL.BCRYPT.HASH.FROM.doltejo.hash-password.COMMAND"
      email: "admin@localhost"
      role: "admin"
      enabled: true
    - username: "developer"
      password_hash: "$2a$10$REPLACE.WITH.REAL.BCRYPT.HASH.FROM.doltejo.hash-password.COMMAND"
      email: "dev@localhost"
      role: "user"
      enabled: true

dolt:
  data_path: "./data/databases"
  default_timeout: "30s"
  anonymous_timeout: "10s"
  max_query_length: 10000
  enable_logging: true
  security_log_path: "./logs/security.log"
  working_area_checking: true
  remote_api:
    enabled: true
    port: 50051
    host: "0.0.0.0"
    read_only: false
    config_dir: "./data/dolt-config"
`

	return os.WriteFile(filename, []byte(exampleYAML), 0600)
}
