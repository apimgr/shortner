// Frontend HTML rendering, per AI.md PART 16 "Technology Stack": server-
// side Go html/template only, no client-side rendering framework.
package server

import (
	"bytes"
	"html/template"
	"net/http"
	"reflect"
	"strings"
	"sync"
)

var (
	pageTmplMu    sync.Mutex
	pageTmplCache = map[string]*template.Template{}
)

// baseTemplateFiles are parsed into every page's *template.Template — the
// shared layout, all partials, and all components.
var baseTemplateFiles = []string{
	"template/layout/base.tmpl",
	"template/layout/public.tmpl",
	"template/partial/*.tmpl",
	"template/partial/public/*.tmpl",
}

// pageTemplate returns the cached *template.Template for page name
// (without the .tmpl extension), parsing and caching it on first use.
func pageTemplate(name string) (*template.Template, error) {
	pageTmplMu.Lock()
	defer pageTmplMu.Unlock()

	if tmpl, ok := pageTmplCache[name]; ok {
		return tmpl, nil
	}

	// templateFuncs supplies the AI.md PART 30 translation functions (t, tf,
	// tp); they must be registered before any parse so templates that call
	// them resolve at parse time.
	tmpl := template.New("base").Funcs(templateFuncs)
	for _, pattern := range baseTemplateFiles {
		var err error
		tmpl, err = tmpl.ParseFS(TemplateFS, pattern)
		if err != nil {
			return nil, err
		}
	}
	tmpl, err := tmpl.ParseFS(TemplateFS, "template/page/"+name+".tmpl")
	if err != nil {
		return nil, err
	}
	pageTmplCache[name] = tmpl
	return tmpl, nil
}

// renderPage executes the "layout" template for page name with data into
// an in-memory buffer first, so a template execution error never leaves a
// half-written response with a 200 already sent — only once execution
// succeeds does it write the real status and body to w. Content-Type
// defaults to text/html; charset UTF-8, matching every server-rendered
// frontend response.
func renderPage(w http.ResponseWriter, status int, name string, data any) error {
	tmpl, err := pageTemplate(name)
	if err != nil {
		renderStatus := status
		if renderStatus < http.StatusBadRequest {
			renderStatus = http.StatusInternalServerError
		}
		renderTemplateFallback(w, renderStatus)
		return err
	}
	request := requestFromResponseWriter(w)
	baseURL := "/"
	if request != nil {
		if value, ok := request.Context().Value(requestBaseURLKey{}).(string); ok {
			baseURL = value
		}
	}
	tmpl, err = tmpl.Clone()
	if err != nil {
		renderTemplateFallback(w, http.StatusInternalServerError)
		return err
	}
	tmpl = tmpl.Funcs(template.FuncMap{
		"path": func(value string) string { return basePath(baseURL, value) },
		"href": func(value string) string {
			if strings.HasPrefix(value, "/") {
				return basePath(baseURL, value)
			}
			return value
		},
		"asset": func(value, stamp string) string { return assetWithBaseURL(baseURL, value, stamp) },
	})
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", data); err != nil {
		renderStatus := status
		if renderStatus < http.StatusBadRequest {
			renderStatus = http.StatusInternalServerError
		}
		renderTemplateFallback(w, renderStatus)
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if stamp := w.Header().Get("X-Build"); stamp != "" {
		w.Header().Set("ETag", buildETag(stamp))
	}
	if status == http.StatusOK && offlineCacheEligible(requestFromResponseWriter(w), name) {
		if value := offlineCacheVariant(data); value != "" {
			w.Header().Set("X-Offline-Cache", "public")
			w.Header().Set("X-Offline-Variant", value)
			addVary(w, "Cookie")
			addVary(w, "Accept-Language")
		}
	}
	w.WriteHeader(status)
	_, err = buf.WriteTo(w)
	return err
}

func offlineCacheVariant(data any) string {
	value := reflect.ValueOf(data)
	if !value.IsValid() {
		return ""
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return ""
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return ""
	}
	if base := value.FieldByName("Base"); base.IsValid() && base.Kind() == reflect.Struct {
		value = base
	}
	variant := value.FieldByName("OfflineVariant")
	if variant.IsValid() && variant.Kind() == reflect.String {
		return variant.String()
	}
	return ""
}

func offlineCacheEligible(r *http.Request, page string) bool {
	if r == nil || r.URL == nil || r.Method != http.MethodGet || ownerTokenCookiePresent(r) {
		return false
	}
	if fd, ok := r.Context().Value(frontendErrorRendererKey{}).(*frontendDeps); ok && fd.branding != nil {
		content := fd.branding.load(fd.cfg).Branding.Content
		if content.Header.Body.Has || content.Footer.Body.Has {
			return false
		}
	}
	for _, cookie := range r.Cookies() {
		if strings.Contains(strings.ToLower(cookie.Name), "session") {
			return false
		}
	}
	switch page {
	case "dpo":
		return r.URL.Path == "/server/dpo"
	case "list":
		return r.URL.Path == "/list"
	case "security":
		return r.URL.Path == "/server/security"
	case "security_thanks":
		return r.URL.Path == "/server/security/thanks"
	case "stats":
		return strings.Count(r.URL.Path, "/") == 2 && strings.HasSuffix(r.URL.Path, "/stats") && !strings.HasPrefix(r.URL.Path, "/server/")
	default:
		return false
	}
}

func renderTemplateFallback(w http.ResponseWriter, status int) {
	request := requestFromResponseWriter(w)
	if request == nil {
		request = &http.Request{}
	}
	renderFallbackError(w, request, status)
}

func requestFromResponseWriter(w http.ResponseWriter) *http.Request {
	for w != nil {
		if aware, ok := w.(interface{ Request() *http.Request }); ok {
			return aware.Request()
		}
		unwrapper, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return nil
		}
		w = unwrapper.Unwrap()
	}
	return nil
}
