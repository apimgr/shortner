package server

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestHeadMethodMiddlewareMatchesGETRepresentationWithoutBodyOrSideEffectHeaders(t *testing.T) {
	handler := headMethodMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("handler method = %q, want GET", r.Method)
		}
		if r.Header.Get("X-Test-Head") == "1" && !requestWasHEAD(r) {
			t.Error("HEAD request marker missing")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Representation", "same")
		w.Header().Add("Set-Cookie", "owner_token=secret; HttpOnly")
		w.Header().Set("Clear-Site-Data", `"cache", "storage"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("representation"))
	}))

	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/page", nil))
	head := httptest.NewRecorder()
	headRequest := httptest.NewRequest(http.MethodHead, "/page", nil)
	headRequest.Header.Set("X-Test-Head", "1")
	handler.ServeHTTP(head, headRequest)

	if head.Code != get.Code {
		t.Fatalf("HEAD status = %d, GET status = %d", head.Code, get.Code)
	}
	for _, name := range []string{"Content-Type", "X-Representation"} {
		if head.Header().Get(name) != get.Header().Get(name) {
			t.Errorf("HEAD %s = %q, GET %s = %q", name, head.Header().Get(name), name, get.Header().Get(name))
		}
	}
	if got := head.Header().Get("Content-Length"); got != strconv.Itoa(get.Body.Len()) {
		t.Errorf("HEAD Content-Length = %q, want %d", got, get.Body.Len())
	}
	if head.Body.Len() != 0 {
		t.Errorf("HEAD body = %q, want empty", head.Body.String())
	}
	if len(head.Header().Values("Set-Cookie")) != 0 || head.Header().Get("Clear-Site-Data") != "" {
		t.Errorf("HEAD emitted side-effect headers: %#v", head.Header())
	}
}

func TestHeadMethodMiddlewareUsesGETRouteResolution(t *testing.T) {
	router := http.NewServeMux()
	router.HandleFunc("GET /public", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := headMethodMiddleware(router)

	for _, tc := range []struct {
		path string
		want int
	}{{path: "/public", want: http.StatusNoContent}, {path: "/missing", want: http.StatusNotFound}} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, tc.path, nil))
		if rec.Code != tc.want || rec.Body.Len() != 0 {
			t.Errorf("HEAD %s = %d body %q, want %d and empty", tc.path, rec.Code, rec.Body.String(), tc.want)
		}
	}
}
