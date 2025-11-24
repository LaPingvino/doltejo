package web

import (
	"embed"
	"html/template"
	"io/fs"
	"strings"
)

//go:embed templates/*.html
var TemplateFS embed.FS

// GetTemplates returns parsed templates from embedded files with helper functions
func GetTemplates() (*template.Template, error) {
	funcMap := template.FuncMap{
		"truncateCommit": truncateCommitMessage,
		"truncateText":   truncateText,
		"firstLine":      firstLine,
		"add":            add,
		"sub":            sub,
		"mul":            mul,
		"eq":             eq,
		"gt":             gt,
	}

	tmpl := template.New("").Funcs(funcMap)
	return tmpl.ParseFS(TemplateFS, "templates/*.html")
}

// truncateCommitMessage truncates commit message to specified length with ellipsis
func truncateCommitMessage(message string, maxChars int) string {
	if message == "" {
		return ""
	}

	if len(message) <= maxChars {
		return message
	}

	// Find the first line
	lines := strings.Split(message, "\n")
	if len(lines) == 0 {
		return message
	}

	firstLine := lines[0]
	if len(firstLine) <= maxChars {
		return firstLine
	}

	// Truncate at word boundary if possible
	if maxChars > 3 {
		truncated := firstLine[:maxChars-3]
		if lastSpace := strings.LastIndex(truncated, " "); lastSpace > maxChars/2 {
			return truncated[:lastSpace] + "..."
		}
		return truncated + "..."
	}

	if maxChars > 0 {
		return firstLine[:maxChars]
	}

	return firstLine
}

// truncateText truncates any text to specified length with ellipsis
func truncateText(text string, maxChars int) string {
	if text == "" {
		return ""
	}

	if len(text) <= maxChars {
		return text
	}

	if maxChars > 3 {
		truncated := text[:maxChars-3]
		if lastSpace := strings.LastIndex(truncated, " "); lastSpace > maxChars/2 {
			return truncated[:lastSpace] + "..."
		}
		return truncated + "..."
	}

	if maxChars > 0 {
		return text[:maxChars]
	}

	return text
}

// firstLine returns the first line of a multi-line string
func firstLine(text string) string {
	if text == "" {
		return ""
	}

	lines := strings.Split(text, "\n")
	if len(lines) == 0 {
		return text
	}

	return lines[0]
}

// Arithmetic helper functions for templates
func add(a, b int) int {
	return a + b
}

func sub(a, b int) int {
	return a - b
}

func mul(a, b int) int {
	return a * b
}

func eq(a, b interface{}) bool {
	return a == b
}

func gt(a, b int) bool {
	return a > b
}

// GetStaticFS returns nil since no static files are embedded
func GetStaticFS() (fs.FS, error) {
	return nil, nil
}
