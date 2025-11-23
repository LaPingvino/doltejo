package main

import (
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// SelectiveImportFixer handles fixing internal module import paths
type SelectiveImportFixer struct {
	fileSet   *token.FileSet
	processed int
	modified  int
	errors    []string
	dryRun    bool
	verbose   bool
	backupDir string
}

func main() {
	fmt.Println("🔧 SELECTIVE IMPORT PATH FIXER")
	fmt.Println("===============================")

	var projectRoot string
	var dryRun bool
	var verbose bool

	// Parse command line arguments
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run fix-imports-selective.go <project-root> [--dry-run] [--verbose]")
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

	fixer := &SelectiveImportFixer{
		fileSet:   token.NewFileSet(),
		dryRun:    dryRun,
		verbose:   verbose,
		backupDir: filepath.Join(projectRoot, ".backup-selective-imports"),
	}

	if !dryRun {
		// Create backup directory
		if err := os.MkdirAll(fixer.backupDir, 0755); err != nil {
			log.Fatalf("Failed to create backup directory: %v", err)
		}
		fmt.Printf("📁 Backup directory: %s\n", fixer.backupDir)
	}

	fmt.Printf("🎯 Target: Change internal forgejo.org imports to doltejo.org\n")
	fmt.Printf("📍 Keep external dependencies unchanged\n")
	if dryRun {
		fmt.Printf("🔍 DRY RUN MODE - No files will be modified\n")
	}
	fmt.Printf("📂 Project root: %s\n\n", projectRoot)

	// Process Go files
	err := fixer.processDirectory(projectRoot)
	if err != nil {
		log.Fatalf("Error processing directory: %v", err)
	}

	// Print summary
	fixer.printSummary()
}

func (f *SelectiveImportFixer) processDirectory(root string) error {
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

		return f.processGoFile(path)
	})
}

func (f *SelectiveImportFixer) processGoFile(filePath string) error {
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
	if !strings.Contains(contentStr, "forgejo.org") {
		if f.verbose {
			fmt.Printf("   ⏭️  Skipping - no forgejo.org imports found\n")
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

			// Only change internal imports that start with "forgejo.org"
			// Keep external imports like "code.forgejo.org" unchanged
			if f.shouldChangeImport(importPath) {
				newImportPath := strings.Replace(importPath, "forgejo.org", "doltejo.org", 1)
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

func (f *SelectiveImportFixer) shouldChangeImport(importPath string) bool {
	// Only change imports that:
	// 1. Start with "forgejo.org" (internal module imports)
	// 2. Do NOT start with "code.forgejo.org" (external dependencies)
	// 3. Do NOT start with other external domains

	if strings.HasPrefix(importPath, "code.forgejo.org") {
		return false // Keep external dependencies unchanged
	}

	if strings.HasPrefix(importPath, "forgejo.org") {
		return true // Change internal module imports
	}

	return false
}

func (f *SelectiveImportFixer) printSummary() {
	fmt.Println("\n📊 SELECTIVE IMPORT FIXING SUMMARY")
	fmt.Println("==================================")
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
			fmt.Println("\n✅ Selective import path fixing completed!")
		}
	} else {
		fmt.Println("\n✨ No internal import paths needed fixing!")
	}

	fmt.Println("\n🎯 CHANGES MADE:")
	fmt.Println("• Updated internal module imports: forgejo.org → doltejo.org")
	fmt.Println("• Preserved external dependencies: code.forgejo.org, etc.")
	fmt.Println("• Module name in go.mod should be manually set to doltejo.org")

	fmt.Println("\n📋 NEXT STEPS:")
	fmt.Println("1. Ensure go.mod module name is set to 'doltejo.org'")
	fmt.Println("2. Run 'go mod tidy' to update dependencies")
	fmt.Println("3. Test compilation with 'make build'")
	fmt.Println("4. Fix any remaining compilation errors manually")
}
