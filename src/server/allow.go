package server

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func allowedRouteMethods(router chi.Router, path string) []string {
	methods := []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions}
	allowed := make([]string, 0, len(methods)+1)
	for _, method := range methods {
		if router.Match(chi.NewRouteContext(), method, path) {
			allowed = append(allowed, method)
			if method == http.MethodGet {
				allowed = append(allowed, http.MethodHead)
			}
		}
	}
	if router.Match(chi.NewRouteContext(), http.MethodHead, path) {
		found := false
		for _, method := range allowed {
			if method == http.MethodHead {
				found = true
				break
			}
		}
		if !found {
			allowed = append(allowed, http.MethodHead)
		}
	}
	return allowed
}

func methodNotAllowedHandler(router chi.Router, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if allowed := allowedRouteMethods(router, r.URL.Path); len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
		}
		next(w, r)
	}
}
