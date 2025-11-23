package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ConfigUpdater handles updating configuration files for Doltejo
type ConfigUpdater struct {
	processed    int
	modified     int
	errors       []string
	dryRun       bool
	verbose      bool
	backupDir    string
	projectRoot  string
	replacements map[string]string
	filePatterns map[string][]ConfigPattern
}

type ConfigPattern struct {
	Pattern     string
	Replacement string
	FileTypes   []string
	Description string
}

func main() {
	fmt.Println("⚙️ DOLTEJO CONFIGURATION UPDATER")
	fmt.Println("================================")

	var projectRoot string
	var dryRun bool
	var verbose bool

	// Parse command line arguments
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run update-configs.go <project-root> [--dry-run] [--verbose]")
		fmt.Println("  --dry-run   Show what would be changed without modifying files")
		fmt.Println("  --verbose   Show detailed progress information")
		os.Exit(1)
	}

	projectRoot = os.Args[1]
	for _, arg := range os.Args[2:] {
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--verbose":
			verbose = true
		}
	}

	updater := &ConfigUpdater{
		projectRoot: projectRoot,
		dryRun:      dryRun,
		verbose:     verbose,
		backupDir:   filepath.Join(projectRoot, ".backup-configs"),
	}

	updater.initializePatterns()

	if !dryRun {
		// Create backup directory
		if err := os.MkdirAll(updater.backupDir, 0755); err != nil {
			log.Fatalf("Failed to create backup directory: %v", err)
		}
		fmt.Printf("📁 Backup directory: %s\n", updater.backupDir)
	}

	if dryRun {
		fmt.Printf("🔍 DRY RUN MODE - No files will be modified\n")
	}
	fmt.Printf("📂 Project root: %s\n\n", projectRoot)

	// Process configuration files
	err := updater.processConfigFiles()
	if err != nil {
		log.Fatalf("Error processing configuration files: %v", err)
	}

	// Print summary
	updater.printSummary()
}

func (c *ConfigUpdater) initializePatterns() {
	// Initialize basic replacements
	c.replacements = map[string]string{
		"forgejo":      "doltejo",
		"Forgejo":      "Doltejo",
		"FORGEJO":      "DOLTEJO",
		"forgejo.org":  "doltejo.org",
		"forgejo.com":  "doltejo.com",
		"gitea":        "doltejo", // Legacy gitea references
		"Gitea":        "Doltejo",
		"GITEA":        "DOLTEJO",
		"repository":   "database",
		"Repository":   "Database",
		"REPOSITORY":   "DATABASE",
		"repositories": "databases",
		"Repositories": "Databases",
		"REPOSITORIES": "DATABASES",
		"repo":         "db",
		"Repo":         "Database",
		"REPO":         "DATABASE",
		"repos":        "databases",
		"Repos":        "Databases",
		"REPOS":        "DATABASES",
	}

	// Initialize file-specific patterns
	c.filePatterns = map[string][]ConfigPattern{
		".ini": {
			{
				Pattern:     `APP_NAME\s*=.*`,
				Replacement: "APP_NAME = Doltejo: Database Collaboration Platform",
				Description: "Update application name",
			},
			{
				Pattern:     `BRAND_NAME\s*=.*`,
				Replacement: "BRAND_NAME = Doltejo",
				Description: "Update brand name",
			},
			{
				Pattern:     `RUN_USER\s*=\s*forgejo`,
				Replacement: "RUN_USER = doltejo",
				Description: "Update run user",
			},
			{
				Pattern:     `DEFAULT_BRANCH\s*=\s*main`,
				Replacement: "DEFAULT_BRANCH = main",
				Description: "Keep default branch as main",
			},
			{
				Pattern:     `REPO_`,
				Replacement: "DB_",
				Description: "Replace repo config keys with db",
			},
		},
		".yaml": {
			{
				Pattern:     `name:\s*forgejo`,
				Replacement: "name: doltejo",
				Description: "Update service names",
			},
			{
				Pattern:     `image:\s*.*forgejo.*`,
				Replacement: "image: doltejo/doltejo:latest",
				Description: "Update Docker image references",
			},
			{
				Pattern:     `FORGEJO_`,
				Replacement: "DOLTEJO_",
				Description: "Update environment variable prefixes",
			},
		},
		".json": {
			{
				Pattern:     `"name":\s*"forgejo"`,
				Replacement: `"name": "doltejo"`,
				Description: "Update package name",
			},
			{
				Pattern:     `"description":\s*"[^"]*"`,
				Replacement: `"description": "Database collaboration platform powered by Dolt"`,
				Description: "Update package description",
			},
			{
				Pattern:     `"forgejo\.org"`,
				Replacement: `"doltejo.org"`,
				Description: "Update domain references",
			},
		},
		"Dockerfile": {
			{
				Pattern:     `FROM.*forgejo.*`,
				Replacement: "FROM golang:1.21-alpine AS build",
				Description: "Update base image",
			},
			{
				Pattern:     `LABEL.*forgejo.*`,
				Replacement: "LABEL org.opencontainers.image.title=\"Doltejo\"",
				Description: "Update container labels",
			},
			{
				Pattern:     `/forgejo`,
				Replacement: "/doltejo",
				Description: "Update paths in container",
			},
		},
		"docker-compose": {
			{
				Pattern:     `forgejo:`,
				Replacement: "doltejo:",
				Description: "Update service names",
			},
			{
				Pattern:     `image:\s*.*forgejo.*`,
				Replacement: "image: doltejo/doltejo:latest",
				Description: "Update image references",
			},
		},
	}
}

func (c *ConfigUpdater) processConfigFiles() error {
	configExtensions := []string{".ini", ".yaml", ".yml", ".json", ".env", ".conf", ".config", ".toml"}
	dockerFiles := []string{"Dockerfile", "docker-compose.yml", "docker-compose.yaml"}

	return filepath.WalkDir(c.projectRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// Skip directories
		if d.IsDir() {
			// Skip certain directories
			if strings.Contains(path, "/.git/") ||
				strings.Contains(path, "/vendor/") ||
				strings.Contains(path, "/node_modules/") ||
				strings.Contains(path, c.backupDir) {
				return filepath.SkipDir
			}
			return nil
		}

		// Check if file should be processed
		shouldProcess := false
		fileType := ""

		// Check extensions
		for _, ext := range configExtensions {
			if strings.HasSuffix(strings.ToLower(path), ext) {
				shouldProcess = true
				fileType = ext
				break
			}
		}

		// Check Docker files
		if !shouldProcess {
			fileName := filepath.Base(path)
			for _, dockerFile := range dockerFiles {
				if strings.Contains(strings.ToLower(fileName), strings.ToLower(dockerFile)) ||
					fileName == dockerFile {
					shouldProcess = true
					fileType = "docker-compose"
					if strings.Contains(fileName, "Dockerfile") {
						fileType = "Dockerfile"
					}
					break
				}
			}
		}

		// Check specific config file names
		if !shouldProcess {
			fileName := strings.ToLower(filepath.Base(path))
			configFileNames := []string{
				"app.example.ini", "app.ini", "config.ini",
				"package.json", "package-lock.json",
				"makefile", ".env.example", ".env",
			}
			for _, configName := range configFileNames {
				if fileName == configName || strings.Contains(fileName, configName) {
					shouldProcess = true
					if strings.Contains(fileName, ".json") {
						fileType = ".json"
					} else if strings.Contains(fileName, ".ini") {
						fileType = ".ini"
					} else if strings.Contains(fileName, ".env") {
						fileType = ".env"
					}
					break
				}
			}
		}

		if shouldProcess {
			return c.processConfigFile(path, fileType)
		}

		return nil
	})
}

func (c *ConfigUpdater) processConfigFile(filePath, fileType string) error {
	c.processed++

	if c.verbose {
		fmt.Printf("📝 Processing [%s]: %s\n", fileType, filePath)
	}

	// Read the file
	content, err := os.ReadFile(filePath)
	if err != nil {
		c.errors = append(c.errors, fmt.Sprintf("%s: failed to read - %v", filePath, err))
		return nil
	}

	originalContent := string(content)
	modifiedContent := originalContent
	changesMade := false

	// Apply basic replacements
	for old, new := range c.replacements {
		// Use word boundary regex to avoid partial replacements
		pattern := `\b` + regexp.QuoteMeta(old) + `\b`
		regex := regexp.MustCompile(pattern)

		if regex.MatchString(modifiedContent) {
			modifiedContent = regex.ReplaceAllString(modifiedContent, new)
			changesMade = true

			if c.verbose {
				fmt.Printf("   🔄 Replaced: %s → %s\n", old, new)
			}
		}
	}

	// Apply file-specific patterns
	if patterns, exists := c.filePatterns[fileType]; exists {
		for _, pattern := range patterns {
			regex := regexp.MustCompile(pattern.Pattern)
			if regex.MatchString(modifiedContent) {
				modifiedContent = regex.ReplaceAllString(modifiedContent, pattern.Replacement)
				changesMade = true

				if c.verbose {
					fmt.Printf("   🎯 Applied pattern: %s\n", pattern.Description)
				}
			}
		}
	}

	// Add Dolt-specific configurations
	if strings.Contains(filePath, "app.ini") || strings.Contains(filePath, "app.example.ini") {
		doltConfig := c.generateDoltConfig()
		if !strings.Contains(modifiedContent, "[dolt]") {
			modifiedContent += "\n" + doltConfig
			changesMade = true

			if c.verbose {
				fmt.Printf("   ➕ Added Dolt configuration section\n")
			}
		}
	}

	// Add database-specific environment variables
	if strings.Contains(filePath, ".env") || strings.Contains(filePath, "docker-compose") {
		envVars := c.generateDoltEnvVars()
		for _, envVar := range envVars {
			if !strings.Contains(modifiedContent, strings.Split(envVar, "=")[0]) {
				modifiedContent += "\n" + envVar
				changesMade = true
			}
		}

		if changesMade && c.verbose {
			fmt.Printf("   🌍 Added Dolt environment variables\n")
		}
	}

	if !changesMade {
		if c.verbose {
			fmt.Printf("   ⏭️  No changes needed\n")
		}
		return nil
	}

	if c.dryRun {
		fmt.Printf("   🔍 Would modify: %s\n", filePath)
		return nil
	}

	// Create backup
	backupPath := filepath.Join(c.backupDir, strings.ReplaceAll(filePath, "/", "_")+".backup")
	err = os.WriteFile(backupPath, content, 0644)
	if err != nil {
		c.errors = append(c.errors, fmt.Sprintf("%s: backup failed - %v", filePath, err))
		return nil
	}

	// Write modified content
	err = os.WriteFile(filePath, []byte(modifiedContent), 0644)
	if err != nil {
		c.errors = append(c.errors, fmt.Sprintf("%s: write failed - %v", filePath, err))
		return nil
	}

	c.modified++
	fmt.Printf("   ✅ Modified: %s\n", filePath)
	return nil
}

func (c *ConfigUpdater) generateDoltConfig() string {
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	return fmt.Sprintf(`
; Dolt-specific configuration - Added by update-configs.go on %s
[dolt]
ENABLED = true
; Path to dolt binary
DOLT_PATH = dolt
; Default remote for database repositories
DEFAULT_REMOTE = origin
; Enable SQL interface
ENABLE_SQL = true
SQL_PORT = 3306
; Enable data diff views
ENABLE_DATA_DIFF = true
; Maximum rows to show in data preview
MAX_PREVIEW_ROWS = 100
; Enable schema visualization
ENABLE_SCHEMA_GRAPH = true

[database]
; Database-related settings
DEFAULT_BRANCH = main
ENABLE_MIGRATIONS = true
AUTO_MIGRATE = false
BACKUP_ENABLED = true
BACKUP_INTERVAL = 24h
`, timestamp)
}

func (c *ConfigUpdater) generateDoltEnvVars() []string {
	return []string{
		"# Dolt-specific environment variables",
		"DOLT_ROOT_PATH=/data/dolt",
		"DOLTEJO_DOLT_ENABLED=true",
		"DOLTEJO_SQL_SERVER_ENABLED=true",
		"DOLTEJO_SQL_SERVER_PORT=3306",
		"DOLTEJO_DEFAULT_DATABASE_TYPE=dolt",
		"DOLTEJO_ENABLE_DATA_DIFF=true",
		"DOLTEJO_MAX_PREVIEW_ROWS=100",
		"DOLTEJO_BACKUP_ENABLED=true",
		"DOLTEJO_BACKUP_INTERVAL=24h",
	}
}

func (c *ConfigUpdater) printSummary() {
	fmt.Println("\n📊 CONFIGURATION UPDATE SUMMARY")
	fmt.Println("===============================")
	fmt.Printf("Files processed: %d\n", c.processed)
	fmt.Printf("Files modified: %d\n", c.modified)
	fmt.Printf("Errors encountered: %d\n", len(c.errors))

	if len(c.errors) > 0 {
		fmt.Println("\n❌ ERRORS:")
		for _, err := range c.errors {
			fmt.Printf("   • %s\n", err)
		}
	}

	if c.modified > 0 {
		fmt.Printf("\n💾 Backups created in: %s\n", c.backupDir)

		if c.dryRun {
			fmt.Println("\n🔍 This was a dry run. To apply changes, run without --dry-run")
		} else {
			fmt.Println("\n✅ Configuration update completed!")
		}
	} else {
		fmt.Println("\n✨ No configuration files needed updating!")
	}

	fmt.Println("\n🎯 KEY CHANGES MADE:")
	fmt.Println("• Updated branding: Forgejo → Doltejo")
	fmt.Println("• Updated terminology: Repository → Database")
	fmt.Println("• Added Dolt-specific configuration sections")
	fmt.Println("• Updated Docker and environment configurations")
	fmt.Println("• Updated package.json and build configurations")

	fmt.Println("\n📋 NEXT STEPS:")
	fmt.Println("1. Review the changes (check backup files if needed)")
	fmt.Println("2. Update any custom configurations manually")
	fmt.Println("3. Test Docker builds with new configurations")
	fmt.Println("4. Verify environment variables work correctly")
	fmt.Println("5. Update documentation to reflect new settings")

	fmt.Println("\n⚠️  MANUAL REVIEW NEEDED:")
	fmt.Println("• Custom app.ini settings may need manual adjustment")
	fmt.Println("• Database connection strings in environment files")
	fmt.Println("• SSL/TLS configurations for production deployments")
	fmt.Println("• Third-party service integrations (webhooks, OAuth, etc.)")
}

// Utility function to check if a file is binary
func (c *ConfigUpdater) isBinaryFile(filePath string) bool {
	file, err := os.Open(filePath)
	if err != nil {
		return true // Assume binary if can't read
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	buffer := make([]byte, 512)
	n, err := reader.Read(buffer)
	if err != nil {
		return true
	}

	// Check for null bytes (common in binary files)
	for i := 0; i < n; i++ {
		if buffer[i] == 0 {
			return true
		}
	}

	return false
}

// Helper function to create a safe backup filename
func (c *ConfigUpdater) createBackupName(originalPath string) string {
	// Replace path separators with underscores and add timestamp
	safeName := strings.ReplaceAll(originalPath, string(filepath.Separator), "_")
	safeName = strings.ReplaceAll(safeName, ":", "_")
	timestamp := time.Now().Format("20060102_150405")
	return fmt.Sprintf("%s_%s.backup", safeName, timestamp)
}
