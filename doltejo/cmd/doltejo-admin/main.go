package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"syscall"

	"doltejo.org/doltejo/internal/auth"
	"doltejo.org/doltejo/internal/config"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "hash-password":
		handleHashPassword()
	case "generate-config":
		handleGenerateConfig()
	case "validate-config":
		handleValidateConfig()
	case "add-user":
		handleAddUser()
	case "help":
		printUsage()
	default:
		fmt.Printf("Unknown command: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Doltejo Admin - Configuration and User Management")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  doltejo-admin <command> [options]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  hash-password          Generate a bcrypt hash for a password")
	fmt.Println("  generate-config [file] Generate example configuration file")
	fmt.Println("  validate-config [file] Validate configuration file")
	fmt.Println("  add-user [file]        Add a user to configuration file")
	fmt.Println("  help                   Show this help message")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  doltejo-admin hash-password")
	fmt.Println("  doltejo-admin generate-config config.yml")
	fmt.Println("  doltejo-admin validate-config config.yml")
	fmt.Println("  doltejo-admin add-user config.yml")
}

func handleHashPassword() {
	fmt.Print("Enter password: ")
	password, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		fmt.Printf("Error reading password: %v\n", err)
		os.Exit(1)
	}
	fmt.Println()

	fmt.Print("Confirm password: ")
	confirmPassword, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		fmt.Printf("Error reading password: %v\n", err)
		os.Exit(1)
	}
	fmt.Println()

	if string(password) != string(confirmPassword) {
		fmt.Println("Passwords do not match")
		os.Exit(1)
	}

	// Validate password strength
	if err := auth.ValidatePassword(string(password)); err != nil {
		fmt.Printf("Password validation failed: %v\n", err)
		os.Exit(1)
	}

	hash, err := auth.HashPassword(string(password))
	if err != nil {
		fmt.Printf("Error hashing password: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Password hash generated successfully:")
	fmt.Printf("%s\n", hash)
	fmt.Println()
	fmt.Println("Add this hash to your config.yml file:")
	fmt.Printf("  password_hash: \"%s\"\n", hash)
}

func handleGenerateConfig() {
	filename := "config.yml"
	if len(os.Args) > 2 {
		filename = os.Args[2]
	}

	// Check if file already exists
	if _, err := os.Stat(filename); err == nil {
		fmt.Printf("Configuration file '%s' already exists.\n", filename)
		fmt.Print("Overwrite? (y/N): ")

		reader := bufio.NewReader(os.Stdin)
		response, _ := reader.ReadString('\n')
		response = strings.TrimSpace(strings.ToLower(response))

		if response != "y" && response != "yes" {
			fmt.Println("Operation cancelled.")
			return
		}
	}

	if err := config.GenerateExampleConfig(filename); err != nil {
		fmt.Printf("Error generating config file: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Example configuration file generated: %s\n", filename)
	fmt.Println()
	fmt.Println("IMPORTANT:")
	fmt.Println("1. Change the JWT secret to a secure random string")
	fmt.Println("2. Generate password hashes using: doltejo-admin hash-password")
	fmt.Println("3. Set file permissions to 600: chmod 600 " + filename)
}

func handleValidateConfig() {
	filename := "config.yml"
	if len(os.Args) > 2 {
		filename = os.Args[2]
	}

	cfg, err := config.LoadConfig(filename)
	if err != nil {
		fmt.Printf("Configuration validation failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Configuration file '%s' is valid!\n", filename)
	fmt.Println()
	fmt.Println("Configuration summary:")
	fmt.Printf("  Server: %s:%d\n", cfg.Server.Host, cfg.Server.Port)
	fmt.Printf("  Auth method: %s\n", cfg.Auth.Method)
	if cfg.Auth.Method == "config" {
		fmt.Printf("  Users configured: %d\n", len(cfg.Auth.Users))
		for _, user := range cfg.Auth.Users {
			status := "enabled"
			if !user.Enabled {
				status = "disabled"
			}
			fmt.Printf("    - %s (%s, %s)\n", user.Username, user.Role, status)
		}
	}
	fmt.Printf("  Dolt data path: %s\n", cfg.Dolt.DataPath)
}

func handleAddUser() {
	filename := "config.yml"
	if len(os.Args) > 2 {
		filename = os.Args[2]
	}

	// Load existing config
	cfg, err := config.LoadConfig(filename)
	if err != nil {
		fmt.Printf("Error loading config: %v\n", err)
		os.Exit(1)
	}

	if cfg.Auth.Method != "config" {
		fmt.Println("Config file is not using config-based authentication")
		os.Exit(1)
	}

	reader := bufio.NewReader(os.Stdin)

	// Get username
	fmt.Print("Username: ")
	username, _ := reader.ReadString('\n')
	username = strings.TrimSpace(username)

	if username == "" {
		fmt.Println("Username cannot be empty")
		os.Exit(1)
	}

	// Check if user already exists
	for _, user := range cfg.Auth.Users {
		if user.Username == username {
			fmt.Printf("User '%s' already exists\n", username)
			os.Exit(1)
		}
	}

	// Get email
	fmt.Print("Email: ")
	email, _ := reader.ReadString('\n')
	email = strings.TrimSpace(email)

	// Get role
	fmt.Print("Role (admin/user) [user]: ")
	role, _ := reader.ReadString('\n')
	role = strings.TrimSpace(role)
	if role == "" {
		role = "user"
	}
	if role != "admin" && role != "user" {
		fmt.Println("Role must be 'admin' or 'user'")
		os.Exit(1)
	}

	// Get password
	fmt.Print("Password: ")
	password, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		fmt.Printf("Error reading password: %v\n", err)
		os.Exit(1)
	}
	fmt.Println()

	fmt.Print("Confirm password: ")
	confirmPassword, err := term.ReadPassword(int(syscall.Stdin))
	if err != nil {
		fmt.Printf("Error reading password: %v\n", err)
		os.Exit(1)
	}
	fmt.Println()

	if string(password) != string(confirmPassword) {
		fmt.Println("Passwords do not match")
		os.Exit(1)
	}

	// Validate password
	if err := auth.ValidatePassword(string(password)); err != nil {
		fmt.Printf("Password validation failed: %v\n", err)
		os.Exit(1)
	}

	// Generate hash
	hash, err := auth.HashPassword(string(password))
	if err != nil {
		fmt.Printf("Error hashing password: %v\n", err)
		os.Exit(1)
	}

	// Add user to config
	newUser := config.User{
		Username:     username,
		PasswordHash: hash,
		Email:        email,
		Role:         role,
		Enabled:      true,
	}

	cfg.Auth.Users = append(cfg.Auth.Users, newUser)

	// Save config
	if err := cfg.SaveConfig(filename); err != nil {
		fmt.Printf("Error saving config: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("User '%s' added successfully to %s\n", username, filename)
}
