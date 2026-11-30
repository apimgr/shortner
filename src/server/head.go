package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
)

type headRequestContextKey struct{}

func requestWasHEAD(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.Method == http.MethodHead {
		return true
	}
	wasHead, _ := r.Context().Value(headRequestContextKey{}).(bool)
	return wasHead
}

func headMethodMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}

		recorder := httptest.NewRecorder()
		ctx := context.WithValue(r.Context(), headRequestContextKey{}, true)
		headRequest := r.WithContext(ctx)
		headRequest.Method = http.MethodGet
		next.ServeHTTP(recorder, headRequest)

		for name, values := range recorder.Header() {
			if http.CanonicalHeaderKey(name) == "Set-Cookie" || http.CanonicalHeaderKey(name) == "Clear-Site-Data" {
				continue
			}
			for _, value := range values {
				w.Header().Add(name, value)
			}
		}
		if recorder.Header().Get("Content-Length") == "" && recorder.Code != http.StatusNoContent && recorder.Code != http.StatusNotModified {
			w.Header().Set("Content-Length", strconv.Itoa(recorder.Body.Len()))
		}
		w.WriteHeader(recorder.Code)
	})
}
