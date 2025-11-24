package web

import (
	"embed"
	"html/template"
	"io/fs"
)

//go:embed templates/*.html
var TemplateFS embed.FS

// GetTemplates returns parsed templates from embedded files
func GetTemplates() (*template.Template, error) {
	return template.ParseFS(TemplateFS, "templates/*.html")
}

// GetStaticFS returns nil since no static files are embedded
func GetStaticFS() (fs.FS, error) {
	return nil, nil
}
