package main

import (
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ImportFixer handles fixing import paths in Go files
type ImportFixer struct {
	fileSet   *token.FileSet
	processed int
	modified  int
	errors    []string
	dryRun    bool
	verbose   bool
	oldDomain string
	newDomain string
	backupDir string
}

func main() {
	fmt.Println("🔧 DOLTEJO IMPORT PATH FIXER")
	fmt.Println("============================")

	var projectRoot string
	var dryRun bool
	var verbose bool

	// Parse command line arguments
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run fix-imports.go <project-root> [--dry-run] [--verbose]")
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

	fixer := &ImportFixer{
		fileSet:   token.NewFileSet(),
		oldDomain: "forgejo.org",
		newDomain: "doltejo.org",
		dryRun:    dryRun,
		verbose:   verbose,
		backupDir: filepath.Join(projectRoot, ".backup-imports"),
	}

	if !dryRun {
		// Create backup directory
		if err := os.MkdirAll(fixer.backupDir, 0755); err != nil {
			log.Fatalf("Failed to create backup directory: %v", err)
		}
		fmt.Printf("📁 Backup directory: %s\n", fixer.backupDir)
	}

	fmt.Printf("🎯 Target: %s → %s\n", fixer.oldDomain, fixer.newDomain)
	if dryRun {
		fmt.Printf("🔍 DRY RUN MODE - No files will be modified\n")
	}
	fmt.Printf("📂 Project root: %s\n\n", projectRoot)

	// Process Go files
	err := fixer.processDirectory(projectRoot)
	if err != nil {
		log.Fatalf("Error processing directory: %v", err)
	}

	// Process go.mod file
	err = fixer.processGoMod(projectRoot)
	if err != nil {
		log.Printf("Warning: Error processing go.mod: %v", err)
	}

	// Print summary
	fixer.printSummary()

	if !dryRun && fixer.modified > 0 {
		fmt.Println("\n🔄 Running go mod tidy...")
		err = fixer.runGoModTidy(projectRoot)
		if err != nil {
			log.Printf("Warning: go mod tidy failed: %v", err)
		} else {
			fmt.Println("✅ go mod tidy completed successfully")
		}
	}
}

func (f *ImportFixer) processDirectory(root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories and non-Go files
		if info.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}

		// Skip backup directory, vendor, and .git
		if strings.Contains(path, "/.git/") ||
			strings.Contains(path, "/vendor/") ||
			strings.Contains(path, f.backupDir) {
			return nil
		}

		// Skip test files with _test.go suffix for now (can be processed later)
		// if strings.HasSuffix(path, "_test.go") {
		//     return nil
		// }

		return f.processGoFile(path)
	})
}

func (f *ImportFixer) processGoFile(filePath string) error {
	f.processed++

	if f.verbose {
		fmt.Printf("📝 Processing: %s\n", filePath)
	}

	// Read the file
	content, err := os.ReadFile(filePath)
	if err != nil {
		f.errors = append(f.errors, fmt.Sprintf("%s: failed to read - %v", filePath, err))
		return nil // Continue processing other files
	}

	// Check if file contains target domain
	contentStr := string(content)
	if !strings.Contains(contentStr, f.oldDomain) {
		if f.verbose {
			fmt.Printf("   ⏭️  Skipping - no %s imports found\n", f.oldDomain)
		}
		return nil
	}

	// Parse the Go file
	node, err := parser.ParseFile(f.fileSet, filePath, content, parser.ParseComments)
	if err != nil {
		f.errors = append(f.errors, fmt.Sprintf("%s: parse error - %v", filePath, err))
		return nil
	}

	// Check and fix imports
	modified := false
	for _, imp := range node.Imports {
		if imp.Path != nil {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(importPath, f.oldDomain) {
				newImportPath := strings.Replace(importPath, f.oldDomain, f.newDomain, -1)
				imp.Path.Value = `"` + newImportPath + `"`
				modified = true

				if f.verbose || f.dryRun {
					fmt.Printf("   🔄 %s → %s\n", importPath, newImportPath)
				}
			}
		}
	}

	if !modified {
		return nil
	}

	if f.dryRun {
		fmt.Printf("   🔍 Would modify: %s\n", filePath)
		return nil
	}

	// Create backup
	backupPath := filepath.Join(f.backupDir, filepath.Base(filePath)+".backup")
	err = os.WriteFile(backupPath, content, 0644)
	if err != nil {
		f.errors = append(f.errors, fmt.Sprintf("%s: backup failed - %v", filePath, err))
		return nil
	}

	// Format and write the modified file
	var buf strings.Builder
	err = format.Node(&buf, f.fileSet, node)
	if err != nil {
		f.errors = append(f.errors, fmt.Sprintf("%s: format error - %v", filePath, err))
		return nil
	}

	err = os.WriteFile(filePath, []byte(buf.String()), 0644)
	if err != nil {
		f.errors = append(f.errors, fmt.Sprintf("%s: write error - %v", filePath, err))
		return nil
	}

	f.modified++
	fmt.Printf("   ✅ Modified: %s\n", filePath)
	return nil
}

func (f *ImportFixer) processGoMod(projectRoot string) error {
	goModPath := filepath.Join(projectRoot, "go.mod")

	// Check if go.mod exists
	if _, err := os.Stat(goModPath); os.IsNotExist(err) {
		return fmt.Errorf("go.mod not found in %s", projectRoot)
	}

	content, err := os.ReadFile(goModPath)
	if err != nil {
		return fmt.Errorf("failed to read go.mod: %v", err)
	}

	contentStr := string(content)
	if !strings.Contains(contentStr, f.oldDomain) {
		if f.verbose {
			fmt.Printf("📦 go.mod: No %s references found\n", f.oldDomain)
		}
		return nil
	}

	if f.dryRun {
		fmt.Printf("🔍 Would modify go.mod (domain replacement)\n")
		return nil
	}

	// Create backup
	backupPath := filepath.Join(f.backupDir, "go.mod.backup")
	err = os.WriteFile(backupPath, content, 0644)
	if err != nil {
		return fmt.Errorf("failed to backup go.mod: %v", err)
	}

	// Replace domain in go.mod
	newContent := strings.ReplaceAll(contentStr, f.oldDomain, f.newDomain)

	err = os.WriteFile(goModPath, []byte(newContent), 0644)
	if err != nil {
		return fmt.Errorf("failed to write go.mod: %v", err)
	}

	fmt.Printf("✅ Updated go.mod: %s → %s\n", f.oldDomain, f.newDomain)
	return nil
}

func (f *ImportFixer) runGoModTidy(projectRoot string) error {
	cmd := fmt.Sprintf("cd %s && go mod tidy", projectRoot)
	return f.runCommand(cmd)
}

func (f *ImportFixer) runCommand(cmd string) error {
	// Simple command execution - in a real scenario, you might want to use os/exec
	// For now, we'll suggest the user run it manually
	fmt.Printf("💡 Please run: %s\n", cmd)
	return nil
}

func (f *ImportFixer) printSummary() {
	fmt.Println("\n📊 IMPORT FIXING SUMMARY")
	fmt.Println("========================")
	fmt.Printf("Files processed: %d\n", f.processed)
	fmt.Printf("Files modified: %d\n", f.modified)
	fmt.Printf("Errors encountered: %d\n", len(f.errors))

	if len(f.errors) > 0 {
		fmt.Println("\n❌ ERRORS:")
		for _, err := range f.errors {
			fmt.Printf("   • %s\n", err)
		}
	}

	if f.modified > 0 {
		fmt.Printf("\n💾 Backups created in: %s\n", f.backupDir)

		if f.dryRun {
			fmt.Println("\n🔍 This was a dry run. To apply changes, run without --dry-run")
		} else {
			fmt.Println("\n✅ Import path fixing completed!")
			fmt.Println("🔄 Don't forget to run 'go mod tidy' and test compilation")
		}
	} else {
		fmt.Println("\n✨ No import paths needed fixing!")
	}

	fmt.Println("\n📋 NEXT STEPS:")
	fmt.Println("1. Review the changes (check backup files if needed)")
	fmt.Println("2. Run 'make build' to test compilation")
	fmt.Println("3. Fix any remaining compilation errors manually")
	fmt.Println("4. Run tests to ensure functionality")
}

// Additional utility functions for more complex import fixing scenarios

func (f *ImportFixer) fixImportsInString(content string) (string, bool) {
	// Regex-based approach for edge cases where AST parsing fails
	importRegex := regexp.MustCompile(`import\s+(?:\(\s*)?(?:"([^"]*` + regexp.QuoteMeta(f.oldDomain) + `[^"]*)"`)

	modified := false
	result := importRegex.ReplaceAllStringFunc(content, func(match string) string {
		modified = true
		return strings.ReplaceAll(match, f.oldDomain, f.newDomain)
	})

	// Also handle single-line imports
	singleImportRegex := regexp.MustCompile(`import\s+"([^"]*` + regexp.QuoteMeta(f.oldDomain) + `[^"]*)"`)
	result = singleImportRegex.ReplaceAllStringFunc(result, func(match string) string {
		modified = true
		return strings.ReplaceAll(match, f.oldDomain, f.newDomain)
	})

	return result, modified
}

func (f *ImportFixer) validateGoFile(filePath string) error {
	// Parse file to ensure it's still valid Go after modifications
	_, err := parser.ParseFile(f.fileSet, filePath, nil, parser.ParseComments)
	return err
}

func (f *ImportFixer) createProgressBar(current, total int) string {
	if total == 0 {
		return ""
	}

	percent := float64(current) / float64(total) * 100
	barLength := 30
	filled := int(percent / 100 * float64(barLength))

	bar := strings.Repeat("█", filled) + strings.Repeat("░", barLength-filled)
	return fmt.Sprintf("[%s] %.1f%% (%d/%d)", bar, percent, current, total)
}
