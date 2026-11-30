package server

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"strings"
)

type requestBaseURLKey struct{}

func baseURLMiddleware(resolver *ProxyResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			base := resolver.ResolveBaseURL(r)
			r = r.WithContext(context.WithValue(r.Context(), requestBaseURLKey{}, base))
			w = prefixLocationResponseWriter{ResponseWriter: w, base: base}
			if base != "/" && (r.URL.Path == base || strings.HasPrefix(r.URL.Path, base+"/")) {
				path := strings.TrimPrefix(r.URL.Path, base)
				if path == "" {
					path = "/"
				}
				cloned := r.Clone(r.Context())
				urlCopy := *r.URL
				urlCopy.Path = path
				urlCopy.RawPath = ""
				cloned.URL = &urlCopy
				r = cloned
			}
			next.ServeHTTP(w, r)
		})
	}
}

type prefixLocationResponseWriter struct {
	http.ResponseWriter
	base string
}

func (w prefixLocationResponseWriter) WriteHeader(status int) {
	if w.base != "/" {
		location := w.Header().Get("Location")
		if strings.HasPrefix(location, "/") && !strings.HasPrefix(location, w.base+"/") && location != w.base {
			w.Header().Set("Location", w.base+location)
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w prefixLocationResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w prefixLocationResponseWriter) Flush() {
	if flusher, ok := w.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (w prefixLocationResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hijacker.Hijack()
}

func (w prefixLocationResponseWriter) Push(target string, options *http.PushOptions) error {
	pusher, ok := w.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return pusher.Push(target, options)
}
