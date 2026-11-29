package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/apimgr/shortner/src/applog"
	"github.com/apimgr/shortner/src/config"
	"github.com/go-chi/chi/v5"
)

func testReportDeps(t *testing.T) *reportDeps {
	t.Helper()
	auditPath := filepath.Join(t.TempDir(), "audit.log")
	audit, err := applog.NewAuditLogger(auditPath)
	if err != nil {
		t.Fatalf("applog.NewAuditLogger() error = %v", err)
	}
	t.Cleanup(func() {
		if err := audit.Close(); err != nil {
			t.Errorf("audit.Close() error = %v", err)
		}
	})
	cfg := config.Default(":memory:")
	return newReportDeps(cfg, NewProxyResolver(nil), audit)
}

// TestReportHandlerAlways204 proves supported media types receive an empty
// 204 response regardless of payload validity, per the reporting contract.
func TestReportHandlerAlways204(t *testing.T) {
	for _, tt := range []struct {
		group string
		body  string
	}{
		{"csp", `{"csp-report":{"violated-directive":"script-src","blocked-uri":"https://evil.example"}}`},
		{"nel", `[{"type":"network-error","body":{"type":"dns.name_not_resolved"}}]`},
		{"default", `not even valid json`},
		{"default", ``},
	} {
		rd := testReportDeps(t)
		h := rd.handler(tt.group)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/server/reports/"+tt.group, bytes.NewReader([]byte(tt.body)))
		if tt.group == "csp" {
			req.Header.Set("Content-Type", "application/csp-report")
		} else {
			req.Header.Set("Content-Type", "application/reports+json")
		}
		rec := httptest.NewRecorder()
		h(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Errorf("group %q body %q: status = %d, want 204", tt.group, tt.body, rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("group %q: expected empty body, got %q", tt.group, rec.Body.String())
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("handler set Access-Control-Allow-Origin without request origin: %q", got)
		}
	}
}

// TestReportHandlerRegistersRoutes proves registerReportRoutes mounts all
// three POST-only endpoints.
func TestReportHandlerRegistersRoutes(t *testing.T) {
	rd := testReportDeps(t)
	r := chi.NewRouter()
	rd.registerReportRoutes(r)

	for _, path := range []string{"/server/reports/csp", "/server/reports/nel", "/server/reports/default"} {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(nil))
		if strings.HasSuffix(path, "/csp") {
			req.Header.Set("Content-Type", "application/csp-report")
		} else {
			req.Header.Set("Content-Type", "application/reports+json")
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Errorf("POST %s: status = %d, want 204", path, rec.Code)
		}
	}
}

// TestReportLimiterAllow proves the independent minute and burst ceilings,
// shared IP identity, and weighted transition behavior.
func TestReportLimiterAllow(t *testing.T) {
	l := newReportLimiter(config.Reports{RateLimitPerMinute: 60, RateLimitPerIPBurst: 2}, reportLimiterOptions{secret: "test-secret"})
	now := time.Unix(120, 0)

	if allowed, _ := l.allow("1.1.1.1", now); !allowed {
		t.Fatal("expected the 1st request to be allowed")
	}
	if allowed, _ := l.allow("1.1.1.1", now); !allowed {
		t.Fatal("expected the 2nd request to be allowed (burst = 2)")
	}
	if allowed, retry := l.allow("1.1.1.1", now); allowed || retry < 1 {
		t.Error("expected the 3rd request to be denied (burst exceeded)")
	}

	// A different IP has its own independent counter.
	if allowed, _ := l.allow("2.2.2.2", now); !allowed {
		t.Error("expected a different IP to have its own counter")
	}

	// The burst window decays independently, while the minute counter remains.
	if allowed, _ := l.allow("1.1.1.1", now.Add(20*time.Second)); !allowed {
		t.Error("expected the burst window to reset independently")
	}
	for key, counter := range l.counters {
		if strings.Contains(key, "1.1.1.1") {
			t.Error("rate-limit state contains a raw IP address")
		}
		if counter.count == 0 {
			t.Errorf("counter %q does not include the rejected attempt", key)
		}
	}
}

// TestReportLimiterMinuteCeiling proves the minute counter is not collapsed
// into the burst counter.
func TestReportLimiterPerMinuteBelowBurst(t *testing.T) {
	l := newReportLimiter(config.Reports{RateLimitPerMinute: 1, RateLimitPerIPBurst: 10})
	now := time.Unix(120, 0)

	if allowed, _ := l.allow("1.1.1.1", now); !allowed {
		t.Fatal("expected the 1st request to be allowed")
	}
	if allowed, _ := l.allow("1.1.1.1", now); allowed {
		t.Error("expected the 2nd request to be denied once the lower per-minute value is reached")
	}
}

// TestReportLimiterZeroBurstDeniesEverything covers the disabled boundary.
func TestReportLimiterZeroBurstDeniesEverything(t *testing.T) {
	l := newReportLimiter(config.Reports{RateLimitPerMinute: 5, RateLimitPerIPBurst: 0})
	if allowed, _ := l.allow("1.1.1.1", time.Now()); allowed {
		t.Error("expected a zero burst to deny every request")
	}
}

// TestReportHandlerRateLimited proves a limited IP receives the endpoint's
// specified empty 429 response with Retry-After.
func TestReportHandlerRateLimited(t *testing.T) {
	rd := testReportDeps(t)
	rd.limiter = newReportLimiter(config.Reports{RateLimitPerMinute: 1, RateLimitPerIPBurst: 1})
	h := rd.handler("csp")

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/server/reports/csp", bytes.NewReader([]byte(`{"csp-report":{"violated-directive":"script-src"}}`)))
	req1.Header.Set("Content-Type", "application/csp-report")
	req1.RemoteAddr = "3.3.3.3:1234"
	h(httptest.NewRecorder(), req1)

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/server/reports/csp", bytes.NewReader([]byte(`{"csp-report":{"violated-directive":"script-src"}}`)))
	req2.Header.Set("Content-Type", "application/csp-report")
	req2.RemoteAddr = "3.3.3.3:1234"
	rec2 := httptest.NewRecorder()
	h(rec2, req2)

	if rec2.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429 when rate-limited", rec2.Code)
	}
	if rec2.Header().Get("Retry-After") == "" {
		t.Error("rate-limited response is missing Retry-After")
	}
	if rec2.Body.Len() != 0 {
		t.Errorf("rate-limited body = %q, want empty body", rec2.Body.String())
	}
}

func TestReportHandlerRejectsUnsupportedMediaType(t *testing.T) {
	rd := testReportDeps(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/server/reports/nel", strings.NewReader(`[]`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	rd.handler("nel")(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("status = %d, want 415", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "UNSUPPORTED_MEDIA_TYPE") {
		t.Errorf("unsupported media type response = %q, want canonical error envelope", rec.Body.String())
	}
}
