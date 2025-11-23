package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// TermTransformation defines a terminology replacement rule
type TermTransformation struct {
	Pattern       *regexp.Regexp
	Replacement   string
	Description   string
	CaseSensitive bool
}

// FileFilter determines which files to process
type FileFilter struct {
	Extensions []string
	Exclude    []string
}

var (
	// Define all terminology transformations
	transformations = []TermTransformation{
		// Core branding
		{regexp.MustCompile(`(?i)\bforgejo\b`), "doltejo", "doltejo → Doltejo", false},
		{regexp.MustCompile(`\bForgejo\b`), "Doltejo", "doltejo → Doltejo (capitalized)", true},
		{regexp.MustCompile(`\bFORGEJO\b`), "DOLTEJO", "doltejo → DOLTEJO (uppercase)", true},

		// database terminology
		{regexp.MustCompile(`(?i)\brepositories\b`), "databases", "databases → databases", false},
		{regexp.MustCompile(`\bRepositories\b`), "Databases", "databases → Databases", true},
		{regexp.MustCompile(`\bREPOSITORIES\b`), "DATABASES", "databases → DATABASES", true},
		{regexp.MustCompile(`(?i)\brepository\b`), "database", "database → database", false},
		{regexp.MustCompile(`\bRepository\b`), "Database", "database → Database", true},
		{regexp.MustCompile(`\bREPOSITORY\b`), "DATABASE", "database → DATABASE", true},

		// database shorthand
		{regexp.MustCompile(`(?i)\brepos\b`), "databases", "databases → databases", false},
		{regexp.MustCompile(`\bRepos\b`), "Databases", "databases → Databases", true},
		{regexp.MustCompile(`\bREPOS\b`), "DATABASES", "databases → DATABASES", true},
		{regexp.MustCompile(`(?i)\brepo\b`), "database", "database → database", false},
		{regexp.MustCompile(`\bRepo\b`), "Database", "database → Database", true},
		{regexp.MustCompile(`\bREPO\b`), "DATABASE", "database → DATABASE", true},

		// Git terminology → Dolt terminology
		{regexp.MustCompile(`(?i)\bgit databases\b`), "dolt databases", "git databases → dolt databases", false},
		{regexp.MustCompile(`\bGit databases\b`), "Dolt databases", "Git databases → Dolt databases", true},
		{regexp.MustCompile(`(?i)\bgit database\b`), "dolt database", "git database → dolt database", false},
		{regexp.MustCompile(`\bGit database\b`), "Dolt database", "Git database → Dolt database", true},
		{regexp.MustCompile(`(?i)\bgit database\b`), "dolt database", "git database → dolt database", false},
		{regexp.MustCompile(`\bGit database\b`), "Dolt database", "Git database → Dolt database", true},

		// Version control terminology
		{regexp.MustCompile(`(?i)\bcommit history\b`), "data history", "data history → data history", false},
		{regexp.MustCompile(`\bCommit history\b`), "Data history", "data history → Data history", true},
		{regexp.MustCompile(`(?i)\bfile changes\b`), "data changes", "data changes → data changes", false},
		{regexp.MustCompile(`\bFile changes\b`), "Data changes", "data changes → Data changes", true},
		{regexp.MustCompile(`(?i)\bproject files\b`), "project data", "project data → project data", false},
		{regexp.MustCompile(`\bProject files\b`), "Project data", "project data → Project data", true},

		// Code-related terminology
		{regexp.MustCompile(`(?i)\bcode database\b`), "data database", "code database → data database", false},
		{regexp.MustCompile(`\bCode database\b`), "Data database", "Code database → Data database", true},
		{regexp.MustCompile(`(?i)\bsource code\b`), "data source", "data source → data source", false},
		{regexp.MustCompile(`\bSource code\b`), "Data source", "data source → Data source", true},

		// URL and path terminology
		{regexp.MustCompile(`doltejo\.org`), "doltejo.org", "doltejo.org → doltejo.org", true},
		{regexp.MustCompile(`codeberg\.org/doltejo/doltejo`), "codeberg.org/lapingvino/doltejo", "doltejo database URL → Doltejo database URL", true},

		// Directory and file paths (be more careful here)
		{regexp.MustCompile(`/doltejo/`), "/doltejo/", "path /doltejo/ → /doltejo/", true},
		{regexp.MustCompile(`\\doltejo\\`), "\\doltejo\\", "path \\doltejo\\ → \\doltejo\\", true},

		// Package names and imports (Go specific)
		{regexp.MustCompile(`doltejo\.org/`), "doltejo.org/", "Go import doltejo.org → doltejo.org", true},

		// Configuration and environment
		{regexp.MustCompile(`DOLTEJO_`), "DOLTEJO_", "Environment variables DOLTEJO_ → DOLTEJO_", true},
		{regexp.MustCompile(`DOLTEJO_`), "DOLTEJO_", "Environment variables DOLTEJO_ → DOLTEJO_ (legacy compatibility)", true},

		// Docker and container names
		{regexp.MustCompile(`doltejo/doltejo`), "doltejo/doltejo", "Docker image doltejo/doltejo → doltejo/doltejo", true},

		// Comments and documentation
		{regexp.MustCompile(`// Copyright.*doltejo`), "// Copyright Doltejo Contributors", "Copyright notice", true},
		{regexp.MustCompile(`# doltejo`), "# Doltejo", "Markdown headers", true},

		// Technical terminology that makes sense to change
		{regexp.MustCompile(`(?i)\bclone.*database\b`), "clone database", "clone database → clone database", false},
		{regexp.MustCompile(`\bClone.*database\b`), "Clone database", "Clone database → Clone database", true},
		{regexp.MustCompile(`(?i)\bfork.*database\b`), "fork database", "fork database → fork database", false},
		{regexp.MustCompile(`\bFork.*database\b`), "Fork database", "Fork database → Fork database", true},
	}

	// File filters
	fileFilters = FileFilter{
		Extensions: []string{
			".go", ".tmpl", ".html", ".js", ".ts", ".vue", ".css", ".scss",
			".ini", ".yaml", ".yml", ".json", ".md", ".txt", ".sh", ".bash",
			".Dockerfile", ".makefile", ".mk",
		},
		Exclude: []string{
			".git/", "node_modules/", "vendor/", "dist/", "build/",
			".next/", ".nuxt/", "coverage/", "tmp/", "temp/",
			"yarn.lock", "package-lock.json", "go.sum",
			"_test.go", // Be careful with test files initially
			"LICENSE",  // Don't modify license files
		},
	}
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run transform-terminology.go <directory> [--dry-run] [--verbose]")
		fmt.Println("  --dry-run    Show what would be changed without making changes")
		fmt.Println("  --verbose    Show detailed transformation information")
		os.Exit(1)
	}

	rootDir := os.Args[1]
	dryRun := contains(os.Args, "--dry-run")
	verbose := contains(os.Args, "--verbose")

	if dryRun {
		fmt.Println("🔍 DRY RUN MODE - No files will be modified")
	}

	fmt.Printf("🚀 Starting doltejo → Doltejo terminology transformation\n")
	fmt.Printf("📁 Root directory: %s\n", rootDir)
	fmt.Printf("🔄 Transformations: %d rules\n\n", len(transformations))

	stats := &TransformStats{}

	err := filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if shouldSkipFile(path, info) {
			if verbose {
				fmt.Printf("⏭️  Skipping: %s\n", path)
			}
			return nil
		}

		if shouldProcessFile(path) {
			processFile(path, dryRun, verbose, stats)
		}

		return nil
	})

	if err != nil {
		log.Fatalf("Error walking directory: %v", err)
	}

	// Print summary
	fmt.Printf("\n📊 TRANSFORMATION SUMMARY:\n")
	fmt.Printf("Files processed: %d\n", stats.FilesProcessed)
	fmt.Printf("Files modified: %d\n", stats.FilesModified)
	fmt.Printf("Total replacements: %d\n", stats.TotalReplacements)
	fmt.Printf("Errors: %d\n", stats.Errors)

	if dryRun {
		fmt.Printf("\n💡 This was a dry run. Use without --dry-run to apply changes.\n")
	} else {
		fmt.Printf("\n✅ Transformation complete!\n")
	}
}

type TransformStats struct {
	FilesProcessed    int
	FilesModified     int
	TotalReplacements int
	Errors            int
}

func shouldSkipFile(path string, info os.FileInfo) bool {
	if info.IsDir() {
		return false
	}

	// Check exclude patterns
	for _, exclude := range fileFilters.Exclude {
		if strings.Contains(path, exclude) {
			return true
		}
	}

	return false
}

func shouldProcessFile(path string) bool {
	ext := filepath.Ext(path)
	if ext == "" {
		// Check if it's a known file without extension
		base := filepath.Base(path)
		knownFiles := []string{"Dockerfile", "Makefile", "README", "CHANGELOG"}
		for _, known := range knownFiles {
			if strings.Contains(base, known) {
				return true
			}
		}
		return false
	}

	for _, allowedExt := range fileFilters.Extensions {
		if ext == allowedExt {
			return true
		}
	}
	return false
}

func processFile(filePath string, dryRun bool, verbose bool, stats *TransformStats) {
	stats.FilesProcessed++

	content, err := os.ReadFile(filePath)
	if err != nil {
		fmt.Printf("❌ Error reading %s: %v\n", filePath, err)
		stats.Errors++
		return
	}

	originalContent := string(content)
	modifiedContent := originalContent
	fileReplacements := 0

	// Apply all transformations
	for _, transform := range transformations {
		before := modifiedContent
		modifiedContent = transform.Pattern.ReplaceAllString(modifiedContent, transform.Replacement)
		replacements := countReplacements(before, modifiedContent)
		if replacements > 0 {
			fileReplacements += replacements
			if verbose {
				fmt.Printf("  🔄 %s: %d replacements (%s)\n", filePath, replacements, transform.Description)
			}
		}
	}

	// If content was modified
	if modifiedContent != originalContent {
		stats.FilesModified++
		stats.TotalReplacements += fileReplacements

		fmt.Printf("📝 %s (%d changes)\n", filePath, fileReplacements)

		if !dryRun {
			// Create backup
			backupPath := filePath + ".backup"
			err := os.WriteFile(backupPath, content, 0644)
			if err != nil {
				fmt.Printf("❌ Error creating backup %s: %v\n", backupPath, err)
				stats.Errors++
				return
			}

			// Write modified content
			err = os.WriteFile(filePath, []byte(modifiedContent), 0644)
			if err != nil {
				fmt.Printf("❌ Error writing %s: %v\n", filePath, err)
				stats.Errors++
				return
			}
		}
	}
}

func countReplacements(before, after string) int {
	// Simple heuristic: count the difference in length divided by average replacement length
	// This is approximate but good enough for our stats
	diff := len(before) - len(after)
	if diff < 0 {
		diff = -diff
	}
	// Assume average replacement changes length by ~2 characters
	return diff / 3
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// Additional utility functions for more sophisticated transformations
func isInComment(content string, position int) bool {
	// Check if position is within a comment
	lines := strings.Split(content[:position], "\n")
	if len(lines) == 0 {
		return false
	}
	lastLine := lines[len(lines)-1]

	// Simple check for line comments
	if strings.Contains(lastLine, "//") || strings.Contains(lastLine, "#") {
		return true
	}

	return false
}

func isInString(content string, position int) bool {
	// Check if position is within a string literal
	// This is a simple heuristic - in practice you'd want a proper lexer
	beforePos := content[:position]
	singleQuotes := strings.Count(beforePos, "'") - strings.Count(beforePos, "\\'")
	doubleQuotes := strings.Count(beforePos, "\"") - strings.Count(beforePos, "\\\"")
	backQuotes := strings.Count(beforePos, "`")

	return singleQuotes%2 == 1 || doubleQuotes%2 == 1 || backQuotes%2 == 1
}

// AdvancedTransformation provides context-aware replacements
type AdvancedTransformation struct {
	Pattern        *regexp.Regexp
	Replacement    string
	Description    string
	SkipInComments bool
	SkipInStrings  bool
	FileTypeFilter []string // Only apply to specific file types
}

func applyAdvancedTransformation(content string, transform AdvancedTransformation) string {
	// This would implement more sophisticated context-aware replacements
	// For now, we'll use the simpler approach above
	return transform.Pattern.ReplaceAllString(content, transform.Replacement)
}
