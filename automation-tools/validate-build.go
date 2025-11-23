package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// BuildValidator handles validating and fixing build system issues
type BuildValidator struct {
	projectRoot    string
	dryRun         bool
	verbose        bool
	results        []ValidationResult
	buildTargets   []BuildTarget
	fixAttempts    int
	maxFixAttempts int
}

type ValidationResult struct {
	Target     string
	Status     string // "PASS", "FAIL", "WARNING", "FIXED"
	Message    string
	Duration   time.Duration
	Error      error
	FixApplied bool
}

type BuildTarget struct {
	Name        string
	Command     string
	Description string
	Required    bool
	Timeout     time.Duration
}

func main() {
	fmt.Println("🔨 DOLTEJO BUILD SYSTEM VALIDATOR")
	fmt.Println("=================================")

	var projectRoot string
	var dryRun bool
	var verbose bool

	// Parse command line arguments
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run validate-build.go <project-root> [--dry-run] [--verbose] [--fix]")
		fmt.Println("  --dry-run   Show what would be done without making changes")
		fmt.Println("  --verbose   Show detailed output")
		fmt.Println("  --fix       Attempt to fix common build issues automatically")
		os.Exit(1)
	}

	projectRoot = os.Args[1]
	autoFix := false

	for _, arg := range os.Args[2:] {
		switch arg {
		case "--dry-run":
			dryRun = true
		case "--verbose":
			verbose = true
		case "--fix":
			autoFix = true
		}
	}

	validator := &BuildValidator{
		projectRoot:    projectRoot,
		dryRun:         dryRun,
		verbose:        verbose,
		maxFixAttempts: 3,
	}

	validator.initializeBuildTargets()

	if dryRun {
		fmt.Printf("🔍 DRY RUN MODE - No changes will be made\n")
	}
	fmt.Printf("📂 Project root: %s\n", projectRoot)
	fmt.Printf("🔧 Auto-fix enabled: %v\n\n", autoFix)

	// Change to project directory
	originalDir, err := os.Getwd()
	if err != nil {
		log.Fatalf("Failed to get current directory: %v", err)
	}
	defer os.Chdir(originalDir)

	if err := os.Chdir(projectRoot); err != nil {
		log.Fatalf("Failed to change to project directory: %v", err)
	}

	// Run pre-build checks
	validator.runPreBuildChecks()

	// Validate build system
	validator.validateBuildSystem(autoFix)

	// Run build targets
	validator.runBuildTargets(autoFix)

	// Print summary
	validator.printSummary()

	// Exit with appropriate code
	if validator.hasFailures() {
		os.Exit(1)
	}
}

func (v *BuildValidator) initializeBuildTargets() {
	v.buildTargets = []BuildTarget{
		{
			Name:        "Clean Build",
			Command:     "make clean",
			Description: "Clean previous build artifacts",
			Required:    false,
			Timeout:     30 * time.Second,
		},
		{
			Name:        "Dependencies",
			Command:     "make deps",
			Description: "Install all dependencies",
			Required:    true,
			Timeout:     5 * time.Minute,
		},
		{
			Name:        "Go Mod Tidy",
			Command:     "make tidy",
			Description: "Clean up go.mod and go.sum",
			Required:    true,
			Timeout:     2 * time.Minute,
		},
		{
			Name:        "Backend Build",
			Command:     "make backend",
			Description: "Build backend Go application",
			Required:    true,
			Timeout:     10 * time.Minute,
		},
		{
			Name:        "Frontend Build",
			Command:     "make frontend",
			Description: "Build frontend assets",
			Required:    true,
			Timeout:     15 * time.Minute,
		},
		{
			Name:        "Full Build",
			Command:     "make build",
			Description: "Complete application build",
			Required:    true,
			Timeout:     20 * time.Minute,
		},
		{
			Name:        "Docker Build",
			Command:     "docker build -t doltejo-test .",
			Description: "Build Docker image",
			Required:    false,
			Timeout:     30 * time.Minute,
		},
		{
			Name:        "Unit Tests",
			Command:     "make test",
			Description: "Run unit tests",
			Required:    false,
			Timeout:     10 * time.Minute,
		},
	}
}

func (v *BuildValidator) runPreBuildChecks() {
	fmt.Println("🔍 PRE-BUILD CHECKS")
	fmt.Println("===================")

	checks := []struct {
		name    string
		checker func() ValidationResult
	}{
		{"Go Installation", v.checkGoInstallation},
		{"Node.js Installation", v.checkNodeInstallation},
		{"Make Utility", v.checkMakeUtility},
		{"Docker Installation", v.checkDockerInstallation},
		{"Project Structure", v.checkProjectStructure},
		{"Go Module File", v.checkGoModFile},
		{"Package.json File", v.checkPackageJsonFile},
		{"Makefile", v.checkMakefile},
		{"Environment Setup", v.checkEnvironmentSetup},
	}

	for _, check := range checks {
		result := check.checker()
		v.results = append(v.results, result)
		v.printResult(result)
	}

	fmt.Println()
}

func (v *BuildValidator) validateBuildSystem(autoFix bool) {
	fmt.Println("⚙️ BUILD SYSTEM VALIDATION")
	fmt.Println("==========================")

	// Check for common build issues
	issues := v.findBuildIssues()

	for _, issue := range issues {
		fmt.Printf("⚠️  Issue found: %s\n", issue.Message)

		if autoFix && !v.dryRun {
			if fix := v.getFixForIssue(issue); fix != nil {
				fmt.Printf("🔧 Attempting fix: %s\n", fix.description)
				if err := fix.apply(); err != nil {
					fmt.Printf("❌ Fix failed: %v\n", err)
					issue.Status = "FAIL"
				} else {
					fmt.Printf("✅ Fix applied successfully\n")
					issue.Status = "FIXED"
					issue.FixApplied = true
				}
			}
		}

		v.results = append(v.results, issue)
	}

	fmt.Println()
}

func (v *BuildValidator) runBuildTargets(autoFix bool) {
	fmt.Println("🎯 BUILD TARGET EXECUTION")
	fmt.Println("=========================")

	for _, target := range v.buildTargets {
		result := v.runBuildTarget(target)
		v.results = append(v.results, result)
		v.printResult(result)

		// If a required target fails and autoFix is enabled, try to fix common issues
		if result.Status == "FAIL" && target.Required && autoFix && !v.dryRun {
			fmt.Printf("🔧 Attempting to fix build issues for %s...\n", target.Name)
			if v.attemptBuildFix(target, result) {
				// Retry the build
				retryResult := v.runBuildTarget(target)
				if retryResult.Status == "PASS" {
					fmt.Printf("✅ Build fixed and now passing!\n")
					retryResult.FixApplied = true
					v.results[len(v.results)-1] = retryResult
				}
			}
		}

		// Stop on critical failures unless we're in analysis mode
		if result.Status == "FAIL" && target.Required && !autoFix {
			fmt.Printf("💥 Critical build target failed: %s\n", target.Name)
			fmt.Printf("   Run with --fix to attempt automatic fixes\n")
			break
		}
	}

	fmt.Println()
}

func (v *BuildValidator) runBuildTarget(target BuildTarget) ValidationResult {
	start := time.Now()
	result := ValidationResult{
		Target:  target.Name,
		Status:  "RUNNING",
		Message: target.Description,
	}

	if v.verbose {
		fmt.Printf("🏃 Running: %s (%s)\n", target.Name, target.Command)
	}

	if v.dryRun {
		result.Status = "SKIPPED"
		result.Message = fmt.Sprintf("Would run: %s", target.Command)
		result.Duration = time.Since(start)
		return result
	}

	// Create command with timeout
	cmd := exec.Command("sh", "-c", target.Command)
	cmd.Stdout = os.Stdout
	if !v.verbose {
		// Capture output for non-verbose mode
		cmd.Stdout = nil
		cmd.Stderr = nil
	}

	// Set timeout
	done := make(chan error, 1)
	go func() {
		done <- cmd.Run()
	}()

	select {
	case err := <-done:
		result.Duration = time.Since(start)
		if err != nil {
			result.Status = "FAIL"
			result.Error = err
			result.Message = fmt.Sprintf("Command failed: %s", err.Error())
		} else {
			result.Status = "PASS"
			result.Message = fmt.Sprintf("Completed in %v", result.Duration.Truncate(time.Second))
		}
	case <-time.After(target.Timeout):
		cmd.Process.Kill()
		result.Duration = target.Timeout
		result.Status = "FAIL"
		result.Error = fmt.Errorf("timeout after %v", target.Timeout)
		result.Message = fmt.Sprintf("Timeout after %v", target.Timeout)
	}

	return result
}

func (v *BuildValidator) checkGoInstallation() ValidationResult {
	cmd := exec.Command("go", "version")
	output, err := cmd.Output()

	if err != nil {
		return ValidationResult{
			Target:  "Go Installation",
			Status:  "FAIL",
			Message: "Go is not installed or not in PATH",
			Error:   err,
		}
	}

	version := strings.TrimSpace(string(output))
	return ValidationResult{
		Target:  "Go Installation",
		Status:  "PASS",
		Message: fmt.Sprintf("Found: %s", version),
	}
}

func (v *BuildValidator) checkNodeInstallation() ValidationResult {
	cmd := exec.Command("node", "--version")
	output, err := cmd.Output()

	if err != nil {
		return ValidationResult{
			Target:  "Node.js Installation",
			Status:  "WARNING",
			Message: "Node.js not found - frontend builds may fail",
			Error:   err,
		}
	}

	version := strings.TrimSpace(string(output))
	return ValidationResult{
		Target:  "Node.js Installation",
		Status:  "PASS",
		Message: fmt.Sprintf("Found: %s", version),
	}
}

func (v *BuildValidator) checkMakeUtility() ValidationResult {
	cmd := exec.Command("make", "--version")
	_, err := cmd.Output()

	if err != nil {
		return ValidationResult{
			Target:  "Make Utility",
			Status:  "FAIL",
			Message: "Make utility not found - required for build system",
			Error:   err,
		}
	}

	return ValidationResult{
		Target:  "Make Utility",
		Status:  "PASS",
		Message: "Make utility available",
	}
}

func (v *BuildValidator) checkDockerInstallation() ValidationResult {
	cmd := exec.Command("docker", "--version")
	output, err := cmd.Output()

	if err != nil {
		return ValidationResult{
			Target:  "Docker Installation",
			Status:  "WARNING",
			Message: "Docker not found - Docker builds will be skipped",
			Error:   err,
		}
	}

	version := strings.TrimSpace(string(output))
	return ValidationResult{
		Target:  "Docker Installation",
		Status:  "PASS",
		Message: fmt.Sprintf("Found: %s", version),
	}
}

func (v *BuildValidator) checkProjectStructure() ValidationResult {
	requiredDirs := []string{"cmd", "modules", "routers", "models"}
	requiredFiles := []string{"main.go", "Makefile", "go.mod"}

	missing := []string{}

	for _, dir := range requiredDirs {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			missing = append(missing, dir+"/")
		}
	}

	for _, file := range requiredFiles {
		if _, err := os.Stat(file); os.IsNotExist(err) {
			missing = append(missing, file)
		}
	}

	if len(missing) > 0 {
		return ValidationResult{
			Target:  "Project Structure",
			Status:  "FAIL",
			Message: fmt.Sprintf("Missing: %s", strings.Join(missing, ", ")),
		}
	}

	return ValidationResult{
		Target:  "Project Structure",
		Status:  "PASS",
		Message: "All required files and directories present",
	}
}

func (v *BuildValidator) checkGoModFile() ValidationResult {
	content, err := os.ReadFile("go.mod")
	if err != nil {
		return ValidationResult{
			Target:  "Go Module File",
			Status:  "FAIL",
			Message: "go.mod not found",
			Error:   err,
		}
	}

	contentStr := string(content)
	if !strings.Contains(contentStr, "doltejo.org") {
		return ValidationResult{
			Target:  "Go Module File",
			Status:  "WARNING",
			Message: "go.mod may still contain old module references",
		}
	}

	return ValidationResult{
		Target:  "Go Module File",
		Status:  "PASS",
		Message: "go.mod looks correct",
	}
}

func (v *BuildValidator) checkPackageJsonFile() ValidationResult {
	if _, err := os.Stat("package.json"); os.IsNotExist(err) {
		return ValidationResult{
			Target:  "Package.json File",
			Status:  "WARNING",
			Message: "package.json not found - frontend builds may not work",
		}
	}

	return ValidationResult{
		Target:  "Package.json File",
		Status:  "PASS",
		Message: "package.json found",
	}
}

func (v *BuildValidator) checkMakefile() ValidationResult {
	content, err := os.ReadFile("Makefile")
	if err != nil {
		return ValidationResult{
			Target:  "Makefile",
			Status:  "FAIL",
			Message: "Makefile not found",
			Error:   err,
		}
	}

	contentStr := string(content)
	requiredTargets := []string{"build", "clean", "test", "backend", "frontend", "deps", "tidy"}
	missing := []string{}

	for _, target := range requiredTargets {
		pattern := fmt.Sprintf(`^%s:`, target)
		matched, _ := regexp.MatchString(pattern, contentStr)
		if !matched {
			missing = append(missing, target)
		}
	}

	if len(missing) > 0 {
		return ValidationResult{
			Target:  "Makefile",
			Status:  "WARNING",
			Message: fmt.Sprintf("Missing targets: %s", strings.Join(missing, ", ")),
		}
	}

	return ValidationResult{
		Target:  "Makefile",
		Status:  "PASS",
		Message: "Makefile contains required targets",
	}
}

func (v *BuildValidator) checkEnvironmentSetup() ValidationResult {
	// Check common environment issues
	goPath := os.Getenv("GOPATH")
	goRoot := os.Getenv("GOROOT")

	if goPath == "" && goRoot == "" {
		return ValidationResult{
			Target:  "Environment Setup",
			Status:  "WARNING",
			Message: "Go environment variables not set - may cause issues",
		}
	}

	return ValidationResult{
		Target:  "Environment Setup",
		Status:  "PASS",
		Message: "Go environment appears configured",
	}
}

// Build issue detection and fixing
type BuildIssue struct {
	Type       string
	Target     string
	Status     string
	Message    string
	FixApplied bool
}

type BuildFix struct {
	description string
	apply       func() error
}

func (v *BuildValidator) findBuildIssues() []ValidationResult {
	var issues []ValidationResult

	// Check for import issues
	if v.hasImportIssues() {
		issues = append(issues, ValidationResult{
			Target:  "Import Issues",
			Status:  "WARNING",
			Message: "Found potential import path issues",
		})
	}

	// Check for dependency issues
	if v.hasDependencyIssues() {
		issues = append(issues, ValidationResult{
			Target:  "Dependencies",
			Status:  "WARNING",
			Message: "go.sum may be out of date",
		})
	}

	return issues
}

func (v *BuildValidator) hasImportIssues() bool {
	// Quick check for old import paths
	cmd := exec.Command("grep", "-r", "forgejo.org", ".", "--include=*.go")
	err := cmd.Run()
	return err == nil // If grep finds matches, there are still old imports
}

func (v *BuildValidator) hasDependencyIssues() bool {
	// Check if go.sum exists and go mod verify passes
	cmd := exec.Command("go", "mod", "verify")
	err := cmd.Run()
	return err != nil
}

func (v *BuildValidator) getFixForIssue(issue ValidationResult) *BuildFix {
	switch issue.Target {
	case "Dependencies":
		return &BuildFix{
			description: "Running go mod tidy to fix dependencies",
			apply: func() error {
				cmd := exec.Command("go", "mod", "tidy")
				return cmd.Run()
			},
		}
	case "Import Issues":
		return &BuildFix{
			description: "Running import fix script",
			apply: func() error {
				cmd := exec.Command("go", "run", "tools/fix-imports.go", ".")
				return cmd.Run()
			},
		}
	}
	return nil
}

func (v *BuildValidator) attemptBuildFix(target BuildTarget, result ValidationResult) bool {
	if v.fixAttempts >= v.maxFixAttempts {
		return false
	}

	v.fixAttempts++

	// Common fixes based on build target type
	switch target.Name {
	case "Backend Build":
		// Try fixing Go module issues
		fmt.Printf("   Attempting go mod tidy...\n")
		cmd := exec.Command("go", "mod", "tidy")
		if err := cmd.Run(); err == nil {
			return true
		}
	case "Frontend Build":
		// Try npm install
		fmt.Printf("   Attempting npm install...\n")
		cmd := exec.Command("npm", "install")
		if err := cmd.Run(); err == nil {
			return true
		}
	}

	return false
}

func (v *BuildValidator) printResult(result ValidationResult) {
	status := result.Status
	switch status {
	case "PASS":
		fmt.Printf("✅ %s: %s\n", result.Target, result.Message)
	case "FAIL":
		fmt.Printf("❌ %s: %s\n", result.Target, result.Message)
	case "WARNING":
		fmt.Printf("⚠️  %s: %s\n", result.Target, result.Message)
	case "FIXED":
		fmt.Printf("🔧 %s: %s (FIXED)\n", result.Target, result.Message)
	case "SKIPPED":
		fmt.Printf("⏭️  %s: %s\n", result.Target, result.Message)
	default:
		fmt.Printf("ℹ️  %s: %s\n", result.Target, result.Message)
	}

	if v.verbose && result.Duration > 0 {
		fmt.Printf("   Duration: %v\n", result.Duration.Truncate(time.Millisecond))
	}
}

func (v *BuildValidator) hasFailures() bool {
	for _, result := range v.results {
		if result.Status == "FAIL" {
			return true
		}
	}
	return false
}

func (v *BuildValidator) printSummary() {
	fmt.Println("📊 BUILD VALIDATION SUMMARY")
	fmt.Println("===========================")

	passed := 0
	failed := 0
	warnings := 0
	fixed := 0

	for _, result := range v.results {
		switch result.Status {
		case "PASS":
			passed++
		case "FAIL":
			failed++
		case "WARNING":
			warnings++
		case "FIXED":
			fixed++
		}
	}

	fmt.Printf("✅ Passed: %d\n", passed)
	fmt.Printf("❌ Failed: %d\n", failed)
	fmt.Printf("⚠️  Warnings: %d\n", warnings)
	fmt.Printf("🔧 Fixed: %d\n", fixed)

	if failed > 0 {
		fmt.Println("\n💥 FAILED TARGETS:")
		for _, result := range v.results {
			if result.Status == "FAIL" {
				fmt.Printf("   • %s: %s\n", result.Target, result.Message)
			}
		}
	}

	if warnings > 0 {
		fmt.Println("\n⚠️  WARNINGS:")
		for _, result := range v.results {
			if result.Status == "WARNING" {
				fmt.Printf("   • %s: %s\n", result.Target, result.Message)
			}
		}
	}

	fmt.Println("\n📋 NEXT STEPS:")
	if failed > 0 {
		fmt.Println("1. Fix the failed build targets listed above")
		fmt.Println("2. Run the validator again with --fix to auto-fix common issues")
		fmt.Println("3. Check the project documentation for specific build requirements")
	} else if warnings > 0 {
		fmt.Println("1. Review and address the warnings above")
		fmt.Println("2. Consider installing missing optional dependencies")
	} else {
		fmt.Println("🎉 All build targets are working correctly!")
		fmt.Println("1. The build system is ready for development")
		fmt.Println("2. You can proceed with running the application")
	}

	fmt.Println("\n🔧 BUILD OPTIMIZATION SUGGESTIONS:")
	fmt.Println("• Use 'make clean' before builds to avoid stale artifacts")
	fmt.Println("• Run 'go mod tidy' regularly to keep dependencies clean")
	fmt.Println("• Consider using Docker for consistent build environments")
	fmt.Println("• Set up CI/CD pipelines to catch build issues early")
}
