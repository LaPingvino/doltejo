package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// AutomationRunner orchestrates the execution of all automation scripts
type AutomationRunner struct {
	projectRoot string
	dryRun      bool
	verbose     bool
	fixMode     bool
	skipTests   bool
	phase       string
	results     []AutomationResult
	startTime   time.Time
}

type AutomationResult struct {
	Script   string
	Status   string // "SUCCESS", "FAILED", "SKIPPED", "WARNING"
	Duration time.Duration
	Message  string
	Error    error
}

type AutomationScript struct {
	Name         string
	Command      string
	Description  string
	Phase        string
	Required     bool
	Dependencies []string
	EstimatedMin int
}

func main() {
	fmt.Println("🚀 DOLTEJO MASTER AUTOMATION RUNNER")
	fmt.Println("===================================")

	runner := &AutomationRunner{
		startTime: time.Now(),
	}

	runner.parseArgs()
	runner.printHeader()

	// Run automation phases
	runner.runAutomationPhases()

	// Print final summary
	runner.printFinalSummary()

	// Exit with appropriate code
	if runner.hasFailures() {
		os.Exit(1)
	}
}

func (r *AutomationRunner) parseArgs() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run run-automation.go <project-root> [options]")
		fmt.Println("")
		fmt.Println("Options:")
		fmt.Println("  --dry-run        Show what would be done without making changes")
		fmt.Println("  --verbose        Show detailed output from all scripts")
		fmt.Println("  --fix            Enable automatic fixing of issues")
		fmt.Println("  --skip-tests     Skip test execution phases")
		fmt.Println("  --phase <name>   Run only specific phase (imports|configs|build|all)")
		fmt.Println("")
		fmt.Println("Phases:")
		fmt.Println("  imports  - Fix Go import paths only")
		fmt.Println("  configs  - Update configuration files only")
		fmt.Println("  build    - Validate build system only")
		fmt.Println("  all      - Run complete automation sequence (default)")
		fmt.Println("")
		fmt.Println("Examples:")
		fmt.Println("  go run run-automation.go . --dry-run")
		fmt.Println("  go run run-automation.go . --phase imports --fix")
		fmt.Println("  go run run-automation.go . --verbose --fix")
		os.Exit(1)
	}

	r.projectRoot = os.Args[1]
	r.phase = "all" // default

	for i, arg := range os.Args[2:] {
		switch arg {
		case "--dry-run":
			r.dryRun = true
		case "--verbose":
			r.verbose = true
		case "--fix":
			r.fixMode = true
		case "--skip-tests":
			r.skipTests = true
		case "--phase":
			if i+1 < len(os.Args[2:]) {
				r.phase = os.Args[i+3] // +3 because we're in Args[2:]
			}
		}
	}
}

func (r *AutomationRunner) printHeader() {
	fmt.Printf("📂 Project Root: %s\n", r.projectRoot)
	fmt.Printf("🎯 Phase: %s\n", r.phase)
	fmt.Printf("🔍 Dry Run: %v\n", r.dryRun)
	fmt.Printf("🔧 Fix Mode: %v\n", r.fixMode)
	fmt.Printf("📝 Verbose: %v\n", r.verbose)
	fmt.Printf("⏰ Started: %s\n", r.startTime.Format("15:04:05"))
	fmt.Println("")

	if r.dryRun {
		fmt.Println("🔍 DRY RUN MODE - No files will be modified")
		fmt.Println("   This will show you exactly what would be done")
		fmt.Println("")
	}

	if !r.fixMode {
		fmt.Println("💡 TIP: Use --fix to enable automatic issue resolution")
		fmt.Println("")
	}
}

func (r *AutomationRunner) runAutomationPhases() {
	scripts := r.getAutomationScripts()

	// Filter scripts by phase
	scriptsToRun := r.filterScriptsByPhase(scripts)

	if len(scriptsToRun) == 0 {
		fmt.Printf("❌ No scripts found for phase: %s\n", r.phase)
		return
	}

	fmt.Printf("🎯 Running %d automation scripts for phase: %s\n", len(scriptsToRun), r.phase)
	fmt.Println("")

	// Check dependencies first
	if !r.checkDependencies(scriptsToRun) {
		return
	}

	// Run scripts in order
	for i, script := range scriptsToRun {
		fmt.Printf("📋 [%d/%d] %s\n", i+1, len(scriptsToRun), script.Name)
		fmt.Printf("    %s\n", script.Description)
		fmt.Printf("    Estimated time: %d minutes\n", script.EstimatedMin)

		if !r.dryRun {
			fmt.Printf("    Command: %s\n", script.Command)
		}
		fmt.Println("")

		result := r.runScript(script)
		r.results = append(r.results, result)

		r.printScriptResult(result)
		fmt.Println("")

		// Stop on critical failures unless in analysis mode
		if result.Status == "FAILED" && script.Required && !r.dryRun {
			fmt.Printf("💥 Critical script failed: %s\n", script.Name)
			if !r.fixMode {
				fmt.Printf("   💡 Try running with --fix to attempt automatic resolution\n")
			}
			break
		}
	}
}

func (r *AutomationRunner) getAutomationScripts() []AutomationScript {
	return []AutomationScript{
		{
			Name:         "Automation Analysis",
			Command:      "go run tools/automation-planner.go .",
			Description:  "Analyze project and generate automation recommendations",
			Phase:        "analysis",
			Required:     false,
			Dependencies: []string{},
			EstimatedMin: 1,
		},
		{
			Name:         "Import Path Fixing",
			Command:      r.buildScriptCommand("tools/fix-imports.go", "."),
			Description:  "Fix Go import paths from forgejo.org to doltejo.org",
			Phase:        "imports",
			Required:     true,
			Dependencies: []string{},
			EstimatedMin: 2,
		},
		{
			Name:         "Configuration Update",
			Command:      r.buildScriptCommand("tools/update-configs.go", "."),
			Description:  "Update configuration files with Doltejo settings",
			Phase:        "configs",
			Required:     true,
			Dependencies: []string{"Import Path Fixing"},
			EstimatedMin: 3,
		},
		{
			Name:         "Build Validation",
			Command:      r.buildScriptCommand("tools/validate-build.go", "."),
			Description:  "Validate build system and fix common issues",
			Phase:        "build",
			Required:     true,
			Dependencies: []string{"Import Path Fixing", "Configuration Update"},
			EstimatedMin: 5,
		},
		{
			Name:         "Git Operations Mapping",
			Command:      "go run tools/map-git-operations.go .",
			Description:  "Analyze Git operations for Dolt conversion mapping",
			Phase:        "analysis",
			Required:     false,
			Dependencies: []string{"Build Validation"},
			EstimatedMin: 10,
		},
		{
			Name:         "UI Component Analysis",
			Command:      "go run tools/analyze-ui-components.go .",
			Description:  "Analyze frontend components for database terminology",
			Phase:        "analysis",
			Required:     false,
			Dependencies: []string{},
			EstimatedMin: 5,
		},
	}
}

func (r *AutomationRunner) buildScriptCommand(scriptPath, projectRoot string) string {
	cmd := fmt.Sprintf("go run %s %s", scriptPath, projectRoot)

	if r.dryRun {
		cmd += " --dry-run"
	}
	if r.verbose {
		cmd += " --verbose"
	}
	if r.fixMode {
		cmd += " --fix"
	}

	return cmd
}

func (r *AutomationRunner) filterScriptsByPhase(scripts []AutomationScript) []AutomationScript {
	if r.phase == "all" {
		return scripts
	}

	var filtered []AutomationScript
	for _, script := range scripts {
		if script.Phase == r.phase {
			filtered = append(filtered, script)
		}
	}

	return filtered
}

func (r *AutomationRunner) checkDependencies(scripts []AutomationScript) bool {
	// For single-phase runs, skip dependency checking
	if r.phase != "all" {
		return true
	}

	scriptNames := make(map[string]bool)
	for _, script := range scripts {
		scriptNames[script.Name] = true
	}

	for _, script := range scripts {
		for _, dep := range script.Dependencies {
			if !scriptNames[dep] {
				fmt.Printf("❌ Dependency check failed: %s requires %s\n", script.Name, dep)
				fmt.Printf("   Consider running phase 'all' or include missing dependencies\n")
				return false
			}
		}
	}

	return true
}

func (r *AutomationRunner) runScript(script AutomationScript) AutomationResult {
	start := time.Now()

	result := AutomationResult{
		Script:   script.Name,
		Status:   "RUNNING",
		Duration: 0,
		Message:  "Starting execution...",
	}

	if r.dryRun {
		// Simulate execution time for dry run
		time.Sleep(100 * time.Millisecond)
		result.Status = "SKIPPED"
		result.Duration = time.Since(start)
		result.Message = fmt.Sprintf("Would execute: %s", script.Command)
		return result
	}

	// Change to project directory
	originalDir, err := os.Getwd()
	if err != nil {
		result.Status = "FAILED"
		result.Error = err
		result.Duration = time.Since(start)
		result.Message = fmt.Sprintf("Failed to get current directory: %v", err)
		return result
	}
	defer os.Chdir(originalDir)

	if err := os.Chdir(r.projectRoot); err != nil {
		result.Status = "FAILED"
		result.Error = err
		result.Duration = time.Since(start)
		result.Message = fmt.Sprintf("Failed to change directory: %v", err)
		return result
	}

	// Execute the command
	cmdParts := strings.Fields(script.Command)
	cmd := exec.Command(cmdParts[0], cmdParts[1:]...)

	if r.verbose {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}

	err = cmd.Run()
	result.Duration = time.Since(start)

	if err != nil {
		result.Status = "FAILED"
		result.Error = err
		result.Message = fmt.Sprintf("Command failed: %v", err)
	} else {
		result.Status = "SUCCESS"
		result.Message = fmt.Sprintf("Completed successfully in %v", result.Duration.Truncate(time.Second))
	}

	return result
}

func (r *AutomationRunner) printScriptResult(result AutomationResult) {
	switch result.Status {
	case "SUCCESS":
		fmt.Printf("✅ %s\n", result.Message)
	case "FAILED":
		fmt.Printf("❌ %s\n", result.Message)
		if result.Error != nil && r.verbose {
			fmt.Printf("   Error details: %v\n", result.Error)
		}
	case "SKIPPED":
		fmt.Printf("⏭️  %s\n", result.Message)
	case "WARNING":
		fmt.Printf("⚠️  %s\n", result.Message)
	}

	if result.Duration > 0 {
		fmt.Printf("⏱️  Duration: %v\n", result.Duration.Truncate(time.Second))
	}
}

func (r *AutomationRunner) hasFailures() bool {
	for _, result := range r.results {
		if result.Status == "FAILED" {
			return true
		}
	}
	return false
}

func (r *AutomationRunner) printFinalSummary() {
	totalDuration := time.Since(r.startTime)

	fmt.Println("🎉 FINAL AUTOMATION SUMMARY")
	fmt.Println("===========================")

	success := 0
	failed := 0
	skipped := 0
	warnings := 0

	for _, result := range r.results {
		switch result.Status {
		case "SUCCESS":
			success++
		case "FAILED":
			failed++
		case "SKIPPED":
			skipped++
		case "WARNING":
			warnings++
		}
	}

	fmt.Printf("✅ Successful: %d\n", success)
	fmt.Printf("❌ Failed: %d\n", failed)
	fmt.Printf("⏭️  Skipped: %d\n", skipped)
	fmt.Printf("⚠️  Warnings: %d\n", warnings)
	fmt.Printf("⏱️  Total Duration: %v\n", totalDuration.Truncate(time.Second))

	if failed > 0 {
		fmt.Println("\n💥 FAILED SCRIPTS:")
		for _, result := range r.results {
			if result.Status == "FAILED" {
				fmt.Printf("   • %s: %s\n", result.Script, result.Message)
			}
		}

		fmt.Println("\n🔧 TROUBLESHOOTING:")
		fmt.Println("1. Check the error messages above")
		fmt.Println("2. Ensure all required tools are installed (Go, Node.js, Make, Docker)")
		fmt.Println("3. Verify project structure and permissions")
		fmt.Println("4. Try running individual scripts for detailed error output")
		fmt.Println("5. Use --verbose flag for more detailed logging")
	}

	if success > 0 && failed == 0 {
		fmt.Println("\n🎊 AUTOMATION COMPLETED SUCCESSFULLY!")
		fmt.Println("")
		fmt.Println("📋 NEXT STEPS:")
		fmt.Println("1. Review the changes made by automation scripts")
		fmt.Println("2. Test the build system: make build")
		fmt.Println("3. Run tests to ensure functionality")
		fmt.Println("4. Start implementing Dolt integration")
		fmt.Println("5. Update documentation and deployment configs")
		fmt.Println("")
		fmt.Println("🚀 READY FOR PHASE 2: CORE ARCHITECTURE TRANSFORMATION")
		fmt.Println("   Run the Git operations mapping to plan Dolt integration:")
		fmt.Println("   go run tools/map-git-operations.go .")
	}

	if r.dryRun {
		fmt.Println("\n🔍 This was a dry run. To apply changes:")
		fmt.Printf("   go run run-automation.go %s", r.projectRoot)
		if r.fixMode {
			fmt.Printf(" --fix")
		}
		if r.verbose {
			fmt.Printf(" --verbose")
		}
		fmt.Println()
	}

	fmt.Printf("📊 AUTOMATION STATS:\n")
	fmt.Printf("• Scripts executed: %d\n", len(r.results))
	if len(r.results) > 0 {
		fmt.Printf("• Success rate: %.1f%%\n", float64(success)/float64(len(r.results))*100)
		fmt.Printf("• Average script duration: %v\n", totalDuration/time.Duration(len(r.results)))
	} else {
		fmt.Printf("• Success rate: N/A (no scripts executed)\n")
		fmt.Printf("• Average script duration: N/A\n")
	}

	if len(r.results) > 0 {
		fmt.Println("\n📈 PERFORMANCE BREAKDOWN:")
		for _, result := range r.results {
			status := "✅"
			if result.Status == "FAILED" {
				status = "❌"
			} else if result.Status == "SKIPPED" {
				status = "⏭️"
			}
			fmt.Printf("   %s %s: %v\n", status, result.Script, result.Duration.Truncate(time.Second))
		}
	}

	fmt.Println("")
	fmt.Println("🔗 Useful commands for next steps:")
	fmt.Println("   make build          # Test the build")
	fmt.Println("   make test           # Run tests")
	fmt.Println("   docker build .      # Test Docker build")
	fmt.Println("   git status          # Review changes")
}

// Helper function to check if required tools are available
func (r *AutomationRunner) checkPrerequisites() bool {
	fmt.Println("🔍 CHECKING PREREQUISITES")
	fmt.Println("=========================")

	tools := []struct {
		name     string
		command  string
		required bool
	}{
		{"Go", "go version", true},
		{"Make", "make --version", true},
		{"Node.js", "node --version", false},
		{"Docker", "docker --version", false},
	}

	allGood := true

	for _, tool := range tools {
		cmd := exec.Command("sh", "-c", tool.command)
		err := cmd.Run()

		if err != nil {
			status := "⚠️"
			if tool.required {
				status = "❌"
				allGood = false
			}
			fmt.Printf("%s %s: Not found\n", status, tool.name)
		} else {
			fmt.Printf("✅ %s: Available\n", tool.name)
		}
	}

	fmt.Println()
	return allGood
}

// Helper function to create progress bar
func (r *AutomationRunner) createProgressBar(current, total int, width int) string {
	if total == 0 {
		return ""
	}

	filled := int(float64(current) / float64(total) * float64(width))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
	percent := float64(current) / float64(total) * 100

	return fmt.Sprintf("[%s] %.1f%% (%d/%d)", bar, percent, current, total)
}
