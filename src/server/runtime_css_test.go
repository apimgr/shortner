package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/apimgr/shortner/src/config"
)

func TestRuntimeCSSIsGeneratedOnlyForRuntimeTokens(t *testing.T) {
	cfg := config.Default("shortner")
	fd := &frontendDeps{cfg: cfg, branding: newBrandingStateStore(cfg)}
	if css, stamp := fd.runtimeCSS(); css != "" || stamp != "" {
		t.Fatalf("default runtime CSS = (%q, %q), want no generated stylesheet", css, stamp)
	}
	cfg.Web.UI.Accent = "#336699"
	fd.branding.store(cfg)
	css, stamp := fd.runtimeCSS()
	if stamp == "" || !strings.Contains(css, "@layer tokens") || !strings.Contains(css, "--color-primary:") {
		t.Fatalf("accent runtime CSS = (%q, %q), want generated accent tokens", css, stamp)
	}
	cfg.Web.UI.Accent = "invalid"
	cfg.Server.Notifications.WebUI.WarningDuration = 8
	fd.branding.store(cfg)
	css, stamp = fd.runtimeCSS()
	if stamp == "" || strings.Contains(css, "--color-primary:") || !strings.Contains(css, "--toast-duration-warning:8s") {
		t.Fatalf("toast runtime CSS = (%q, %q), want warning token only", css, stamp)
	}
}

func TestRuntimeCSSHandlerETagAndNoConfig(t *testing.T) {
	cfg := config.Default("shortner")
	fd := &frontendDeps{cfg: cfg, branding: newBrandingStateStore(cfg)}
	rec := httptest.NewRecorder()
	fd.runtimeCSSHandler(rec, httptest.NewRequest("GET", "/static/css/runtime.css", nil))
	if rec.Code != 404 {
		t.Fatalf("default runtime CSS status = %d, want 404", rec.Code)
	}
	cfg.Server.Notifications.WebUI.Duration = 4
	fd.branding.store(cfg)
	rec = httptest.NewRecorder()
	fd.runtimeCSSHandler(rec, httptest.NewRequest("GET", "/static/css/runtime.css", nil))
	if rec.Code != 200 || rec.Header().Get("ETag") == "" {
		t.Fatalf("runtime CSS response = %d, ETag %q", rec.Code, rec.Header().Get("ETag"))
	}
	req := httptest.NewRequest("GET", "/static/css/runtime.css", nil)
	req.Header.Set("If-None-Match", rec.Header().Get("ETag"))
	rec304 := httptest.NewRecorder()
	fd.runtimeCSSHandler(rec304, req)
	if rec304.Code != 304 {
		t.Fatalf("conditional runtime CSS status = %d, want 304", rec304.Code)
	}
}
