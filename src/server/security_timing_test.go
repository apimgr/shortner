package server

import (
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"
)

func TestAuthTimingFloorAcrossValidAndInvalidTokens(t *testing.T) {
	handler := (&deps{operatorTok: "adm_GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG"}).authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsOperator(r.Context()) {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	latencies := map[string][]time.Duration{"valid": make([]time.Duration, 0, 200), "invalid": make([]time.Duration, 0, 200)}
	for i := 0; i < 400; i++ {
		outcome, token := "valid", "adm_GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG"
		if i%2 == 1 {
			outcome, token = "invalid", "wrong-secret"
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/server/auth/check", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		start := time.Now()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		latencies[outcome] = append(latencies[outcome], time.Since(start))
		want := http.StatusOK
		if outcome == "invalid" {
			want = http.StatusUnauthorized
		}
		if rec.Code != want {
			t.Fatalf("%s token status = %d, want %d", outcome, rec.Code, want)
		}
	}
	medians := make(map[string]time.Duration, 2)
	for outcome, values := range latencies {
		sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
		medians[outcome] = (values[99] + values[100]) / 2
		if medians[outcome] < 100*time.Millisecond {
			t.Errorf("%s token median = %s, want at least 100ms", outcome, medians[outcome])
		}
	}
	difference := medians["valid"] - medians["invalid"]
	if difference < 0 {
		difference = -difference
	}
	if difference > 25*time.Millisecond {
		t.Errorf("valid/invalid token median difference = %s, want at most 25ms", difference)
	}
}

func TestAuthTimingFloorSkipsRateLimitedResponse(t *testing.T) {
	handler := (&deps{operatorTok: "adm_GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG"}).authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/server/auth/check", nil)
	req.Header.Set("Authorization", "Bearer adm_GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG")
	start := time.Now()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if elapsed := time.Since(start); elapsed >= 100*time.Millisecond {
		t.Errorf("rate-limited response took %s, want no timing-floor sleep", elapsed)
	}
}

func TestAuthTimingFloorCoversMissingTokenUnauthorizedResponse(t *testing.T) {
	handler := (&deps{operatorTok: "adm_GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG"}).authMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/server/auth/check", nil)
	start := time.Now()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond {
		t.Errorf("missing-token unauthorized response took %s, want at least 100ms", elapsed)
	}
}

func TestAuthResponseBufferBoundsMemoryAndPreservesFlush(t *testing.T) {
	rec := httptest.NewRecorder()
	response := &authResponseBuffer{destination: rec, header: make(http.Header), started: time.Now(), maxBytes: 4}
	response.Header().Set("X-Test", "before")
	if _, err := response.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	if !response.passthrough || rec.Body.String() != "first" {
		t.Fatalf("oversized response was not streamed: passthrough=%v body=%q", response.passthrough, rec.Body.String())
	}
	response.Header().Set("X-After-Flush", "present")
	response.finish()
	if rec.Header().Get("X-Test") != "before" || rec.Header().Get("X-After-Flush") != "present" {
		t.Fatalf("response headers were lost across streaming: %v", rec.Header())
	}

	rec = httptest.NewRecorder()
	response = &authResponseBuffer{destination: rec, header: make(http.Header), started: time.Now(), maxBytes: 16}
	if _, err := response.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	response.Flush()
	if !rec.Flushed {
		t.Fatal("Flush did not reach the underlying response writer")
	}
	if _, err := response.Write([]byte("b")); err != nil {
		t.Fatal(err)
	}
	response.finish()
	if rec.Body.String() != "ab" {
		t.Fatalf("stream body = %q, want ab", rec.Body.String())
	}
}
