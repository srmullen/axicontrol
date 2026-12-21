package api

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed templates/*.html
var templatesFS embed.FS

//go:embed static/*
var staticFS embed.FS

func parseTemplates() *template.Template {
	return template.Must(template.ParseFS(templatesFS, "templates/*.html"))
}

func staticHandler() http.Handler {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err)
	}
	return http.FileServerFS(sub)
}

// renderPage executes contentTemplate and wraps the result in the shared
// layout, for full browser navigations (GET requests to a page's own URL).
func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, contentTemplate string, data any) {
	var content bytes.Buffer
	if err := s.templates.ExecuteTemplate(&content, contentTemplate, data); err != nil {
		s.logger.Error("render content template failed", "template", contentTemplate, "error", err)
		writeError(w, http.StatusInternalServerError, "render failed")
		return
	}

	var page bytes.Buffer
	pageData := newLayoutView(r.URL.Path, template.HTML(content.String())) //nolint:gosec // content is server-rendered from our own templates, not user input
	if err := s.templates.ExecuteTemplate(&page, "layout", pageData); err != nil {
		s.logger.Error("render layout failed", "error", err)
		writeError(w, http.StatusInternalServerError, "render failed")
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = page.WriteTo(w)
}

// renderFragment executes a single named template and writes it directly,
// for htmx requests that swap one element rather than navigating.
func (s *Server) renderFragment(w http.ResponseWriter, status int, fragmentTemplate string, data any) {
	var buf bytes.Buffer
	if err := s.templates.ExecuteTemplate(&buf, fragmentTemplate, data); err != nil {
		s.logger.Error("render fragment template failed", "template", fragmentTemplate, "error", err)
		writeError(w, http.StatusInternalServerError, "render failed")
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// navLink is one entry in the layout's side navigation.
type navLink struct {
	Href   string
	Label  string
	Active bool
}

// navGroup is a headed list of navLinks in the side navigation.
type navGroup struct {
	Heading string
	Links   []navLink
}

// layoutView is what the shared layout renders around a page's content.
type layoutView struct {
	Content template.HTML
	Title   string
	Nav     []navGroup
}

// newLayoutView builds the layout for the page at path. A link is active when
// path is at or under its href, so a print page (/uploads/{id}/print) marks
// Uploads, the library it was opened from.
func newLayoutView(path string, content template.HTML) layoutView {
	v := layoutView{
		Content: content,
		Nav: []navGroup{
			{Heading: "Plot", Links: []navLink{
				{Href: "/uploads", Label: "Uploads"},
				{Href: "/jobs", Label: "Jobs"},
			}},
			{Heading: "Settings", Links: []navLink{
				{Href: "/presets", Label: "Presets"},
				{Href: "/device-config", Label: "Device"},
				{Href: "/webhooks", Label: "Webhooks"},
			}},
		},
	}
	for gi := range v.Nav {
		for li := range v.Nav[gi].Links {
			link := &v.Nav[gi].Links[li]
			if path == link.Href || strings.HasPrefix(path, link.Href+"/") {
				link.Active = true
				v.Title = link.Label
			}
		}
	}
	return v
}
