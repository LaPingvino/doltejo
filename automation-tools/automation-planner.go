package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// AutomationTask represents a specific task that can be automated
type AutomationTask struct {
	Name           string
	Category       string
	Priority       int // 1-5, 5 being highest
	Difficulty     int // 1-5, 5 being hardest
	AutomationPct  int // 0-100, percentage automatable
	FilesAffected  int
	TimeEstimate   string
	Description    string
	Dependencies   []string
	ScriptName     string
	Implementation string
}

// AnalysisResult holds the results of our automation analysis
type AnalysisResult struct {
	Tasks         []AutomationTask
	TotalFiles    int
	ImportIssues  []string
	ConfigFiles   []string
	GitOperations []string
	UIComponents  []string
	GoModules     map[string]int
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: go run automation-planner.go <project-root>")
		os.Exit(1)
	}

	projectRoot := os.Args[1]

	fmt.Println("🤖 DOLTEJO AUTOMATION PLANNER")
	fmt.Println("=============================")
	fmt.Printf("📁 Analyzing project: %s\n\n", projectRoot)

	result := analyzeProject(projectRoot)

	// Generate automation tasks based on analysis
	result.Tasks = generateAutomationTasks(result)

	// Sort tasks by priority and automation potential
	sort.Slice(result.Tasks, func(i, j int) bool {
		if result.Tasks[i].Priority != result.Tasks[j].Priority {
			return result.Tasks[i].Priority > result.Tasks[j].Priority
		}
		return result.Tasks[i].AutomationPct > result.Tasks[j].AutomationPct
	})

	printReport(result)
	generateScripts(result)
}

func analyzeProject(root string) *AnalysisResult {
	result := &AnalysisResult{
		GoModules: make(map[string]int),
	}

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		result.TotalFiles++

		// Skip backup files and git
		if strings.Contains(path, ".git/") || strings.HasSuffix(path, ".backup") {
			return nil
		}

		analyzeFile(path, result)
		return nil
	})

	if err != nil {
		log.Printf("Error walking directory: %v", err)
	}

	return result
}

func analyzeFile(path string, result *AnalysisResult) {
	content, err := os.ReadFile(path)
	if err != nil {
		return
	}

	contentStr := string(content)
	ext := filepath.Ext(path)

	switch ext {
	case ".go":
		analyzeGoFile(contentStr, path, result)
	case ".json":
		if strings.Contains(path, "package.json") {
			result.ConfigFiles = append(result.ConfigFiles, path)
		}
	case ".ini", ".yaml", ".yml":
		result.ConfigFiles = append(result.ConfigFiles, path)
	case ".vue", ".js", ".ts":
		analyzeUIFile(contentStr, path, result)
	}

	// Look for Git operations in any file
	gitOps := findGitOperations(contentStr)
	for _, op := range gitOps {
		result.GitOperations = append(result.GitOperations, fmt.Sprintf("%s: %s", path, op))
	}
}

func analyzeGoFile(content, path string, result *AnalysisResult) {
	// Find import statements
	importRegex := regexp.MustCompile(`import\s+(?:\(\s*)?(?:"([^"]+)"|([^"\s]+))`)
	matches := importRegex.FindAllStringSubmatch(content, -1)

	for _, match := range matches {
		importPath := match[1]
		if importPath == "" {
			importPath = match[2]
		}

		// Check for problematic imports
		if strings.Contains(importPath, "forgejo.org") {
			result.ImportIssues = append(result.ImportIssues, fmt.Sprintf("%s: %s", path, importPath))
		}

		// Count module usage
		if strings.Contains(importPath, "/") {
			module := strings.Split(importPath, "/")[0]
			result.GoModules[module]++
		}
	}
}

func analyzeUIFile(content, path string, result *AnalysisResult) {
	// Look for UI components that need adaptation
	patterns := []string{
		"repository", "repo", "git", "commit", "branch", "pull.*request",
		"DashboardRepoList", "RepoList", "repo-", "repository-",
	}

	for _, pattern := range patterns {
		regex := regexp.MustCompile(`(?i)` + pattern)
		if regex.MatchString(content) {
			result.UIComponents = append(result.UIComponents, fmt.Sprintf("%s: %s", path, pattern))
		}
	}
}

func findGitOperations(content string) []string {
	var operations []string

	gitPatterns := []string{
		`git\s+clone`, `git\s+commit`, `git\s+push`, `git\s+pull`,
		`git\s+branch`, `git\s+checkout`, `git\s+merge`, `git\s+add`,
		`git\s+status`, `git\s+log`, `git\s+diff`, `git\s+init`,
		`\.Git\(`, `gitCommand`, `GitRepository`, `modules/git`,
	}

	for _, pattern := range gitPatterns {
		regex := regexp.MustCompile(`(?i)` + pattern)
		matches := regex.FindAllString(content, -1)
		operations = append(operations, matches...)
	}

	return operations
}

func generateAutomationTasks(result *AnalysisResult) []AutomationTask {
	tasks := []AutomationTask{
		{
			Name:          "Fix Go Import Paths",
			Category:      "Build System",
			Priority:      5,
			Difficulty:    2,
			AutomationPct: 95,
			FilesAffected: len(result.ImportIssues),
			TimeEstimate:  "30 minutes",
			Description:   "Replace all forgejo.org imports with doltejo.org",
			ScriptName:    "fix-imports.go",
			Implementation: `
// Replace import paths in Go files
func fixImports() {
	find: forgejo.org -> doltejo.org
	update go.mod
	run go mod tidy
}`,
		},
		{
			Name:          "Update Configuration Files",
			Category:      "Configuration",
			Priority:      5,
			Difficulty:    2,
			AutomationPct: 90,
			FilesAffected: len(result.ConfigFiles),
			TimeEstimate:  "45 minutes",
			Description:   "Update all config files with Doltejo branding and Dolt settings",
			ScriptName:    "update-configs.go",
			Implementation: `
// Update configuration files
func updateConfigs() {
	replace URLs, environment variables
	add Dolt-specific settings
	update Docker configurations
}`,
		},
		{
			Name:          "Map Git Operations to Dolt",
			Category:      "Core Architecture",
			Priority:      4,
			Difficulty:    4,
			AutomationPct: 40,
			FilesAffected: len(result.GitOperations),
			TimeEstimate:  "2-3 days",
			Description:   "Analyze and create mapping plan for Git→Dolt operations",
			ScriptName:    "map-git-to-dolt.go",
			Implementation: `
// Create operation mapping
func mapOperations() {
	analyze all git calls
	create dolt equivalents
	generate transformation plan
}`,
		},
		{
			Name:          "Update UI Components",
			Category:      "Frontend",
			Priority:      3,
			Difficulty:    3,
			AutomationPct: 60,
			FilesAffected: len(result.UIComponents),
			TimeEstimate:  "1-2 days",
			Description:   "Update Vue/JS/TS components for database terminology",
			ScriptName:    "update-ui-components.go",
			Implementation: `
// Update UI components
func updateUI() {
	replace repository concepts with database
	update component names and props
	modify templates and styles
}`,
		},
		{
			Name:          "Build System Validation",
			Category:      "Build System",
			Priority:      5,
			Difficulty:    2,
			AutomationPct: 80,
			FilesAffected: 10,
			TimeEstimate:  "1 hour",
			Description:   "Verify all build targets work after changes",
			ScriptName:    "validate-build.go",
			Implementation: `
// Validate build system
func validateBuild() {
	run make build
	check for errors
	fix common issues
	verify Docker builds
}`,
		},
		{
			Name:          "Create Dolt CLI Integration",
			Category:      "Core Architecture",
			Priority:      4,
			Difficulty:    5,
			AutomationPct: 20,
			FilesAffected: 50,
			TimeEstimate:  "3-5 days",
			Description:   "Implement Dolt CLI wrapper and basic operations",
			Dependencies:  []string{"Fix Go Import Paths"},
			ScriptName:    "create-dolt-wrapper.go",
			Implementation: `
// Create Dolt integration
func createDoltWrapper() {
	implement modules/dolt/
	create CLI wrapper functions
	handle errors and edge cases
}`,
		},
	}

	// Calculate estimated files affected based on analysis
	for i := range tasks {
		if tasks[i].FilesAffected == 0 {
			// Estimate based on category
			switch tasks[i].Category {
			case "Build System":
				tasks[i].FilesAffected = result.TotalFiles / 20
			case "Configuration":
				tasks[i].FilesAffected = len(result.ConfigFiles)
			case "Frontend":
				tasks[i].FilesAffected = len(result.UIComponents)
			case "Core Architecture":
				tasks[i].FilesAffected = result.TotalFiles / 10
			}
		}
	}

	return tasks
}

func printReport(result *AnalysisResult) {
	fmt.Printf("📊 PROJECT ANALYSIS SUMMARY\n")
	fmt.Printf("===========================\n")
	fmt.Printf("Total Files Analyzed: %d\n", result.TotalFiles)
	fmt.Printf("Import Issues Found: %d\n", len(result.ImportIssues))
	fmt.Printf("Config Files: %d\n", len(result.ConfigFiles))
	fmt.Printf("Git Operations: %d\n", len(result.GitOperations))
	fmt.Printf("UI Components: %d\n", len(result.UIComponents))
	fmt.Printf("\n")

	fmt.Printf("🎯 TOP GO MODULES USED\n")
	fmt.Printf("=======================\n")

	// Sort modules by usage
	type ModuleUsage struct {
		Name  string
		Count int
	}
	var modules []ModuleUsage
	for name, count := range result.GoModules {
		modules = append(modules, ModuleUsage{name, count})
	}
	sort.Slice(modules, func(i, j int) bool {
		return modules[i].Count > modules[j].Count
	})

	for i, mod := range modules {
		if i >= 10 { // Top 10
			break
		}
		fmt.Printf("  %s: %d usages\n", mod.Name, mod.Count)
	}
	fmt.Printf("\n")

	fmt.Printf("🤖 AUTOMATION TASKS (Prioritized)\n")
	fmt.Printf("==================================\n")

	totalAutomatable := 0
	totalTasks := len(result.Tasks)

	for _, task := range result.Tasks {
		priority := strings.Repeat("⭐", task.Priority)
		difficulty := strings.Repeat("🔥", task.Difficulty)

		fmt.Printf("📋 %s\n", task.Name)
		fmt.Printf("   Category: %s | Priority: %s | Difficulty: %s\n",
			task.Category, priority, difficulty)
		fmt.Printf("   Automation: %d%% | Files: %d | Time: %s\n",
			task.AutomationPct, task.FilesAffected, task.TimeEstimate)
		fmt.Printf("   Script: %s\n", task.ScriptName)
		fmt.Printf("   %s\n\n", task.Description)

		totalAutomatable += task.AutomationPct
	}

	averageAutomation := totalAutomatable / totalTasks
	fmt.Printf("📈 AUTOMATION SUMMARY\n")
	fmt.Printf("=====================\n")
	fmt.Printf("Average Automation Potential: %d%%\n", averageAutomation)
	fmt.Printf("High Automation Tasks (>70%%): %d\n",
		countTasksAboveThreshold(result.Tasks, 70))
	fmt.Printf("Medium Automation Tasks (30-70%%): %d\n",
		countTasksInRange(result.Tasks, 30, 70))
	fmt.Printf("Low Automation Tasks (<30%%): %d\n",
		countTasksBelowThreshold(result.Tasks, 30))

	fmt.Printf("\n🚀 RECOMMENDED NEXT ACTIONS\n")
	fmt.Printf("============================\n")
	highPriorityTasks := 0
	for _, task := range result.Tasks {
		if task.Priority >= 4 && task.AutomationPct >= 70 {
			fmt.Printf("1. %s (Script: %s)\n", task.Name, task.ScriptName)
			highPriorityTasks++
			if highPriorityTasks >= 5 {
				break
			}
		}
	}
}

func generateScripts(result *AnalysisResult) {
	fmt.Printf("\n🛠️ SCRIPT GENERATION PLAN\n")
	fmt.Printf("=========================\n")

	for _, task := range result.Tasks {
		if task.AutomationPct >= 70 && task.Priority >= 4 {
			fmt.Printf("📝 Next session: Generate %s\n", task.ScriptName)
			fmt.Printf("   Purpose: %s\n", task.Description)
			fmt.Printf("   Files to process: %d\n", task.FilesAffected)
			fmt.Printf("   Implementation outline:%s\n\n", task.Implementation)
		}
	}
}

func countTasksAboveThreshold(tasks []AutomationTask, threshold int) int {
	count := 0
	for _, task := range tasks {
		if task.AutomationPct > threshold {
			count++
		}
	}
	return count
}

func countTasksInRange(tasks []AutomationTask, min, max int) int {
	count := 0
	for _, task := range tasks {
		if task.AutomationPct >= min && task.AutomationPct <= max {
			count++
		}
	}
	return count
}

func countTasksBelowThreshold(tasks []AutomationTask, threshold int) int {
	count := 0
	for _, task := range tasks {
		if task.AutomationPct < threshold {
			count++
		}
	}
	return count
}
