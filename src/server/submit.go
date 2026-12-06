package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"mime"
	"net/http"
	"net/http/httptest"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const formSubmissionRetention = 5 * time.Second

type formSubmissionBodyHashContextKey struct{}

type formSubmissionResponse struct {
	status  int
	headers http.Header
	body    []byte
}

type formSubmission struct {
	done      chan struct{}
	response  formSubmissionResponse
	expiresAt time.Time
}

type formSubmissionGuard struct {
	mu          sync.Mutex
	submissions map[string]*formSubmission
	resolver    *ProxyResolver
}

func formSubmitMiddleware(resolver *ProxyResolver, next http.Handler) http.Handler {
	guard := &formSubmissionGuard{
		submissions: make(map[string]*formSubmission),
		resolver:    resolver,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !stateChangingFormPost(r) {
			next.ServeHTTP(w, r)
			return
		}

		bodyHash, hasBodyHash := r.Context().Value(formSubmissionBodyHashContextKey{}).([32]byte)
		if !hasBodyHash {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			bodyHash = sha256.Sum256(body)
		}
		key := guard.keyWithBodyHash(r, bodyHash)
		submission, first := guard.begin(key)
		if !first {
			select {
			case <-submission.done:
				writeFormSubmissionResponse(w, submission.response)
			case <-r.Context().Done():
			}
			return
		}

		recorder := httptest.NewRecorder()
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic recovered: %v\n%s", recovered, debug.Stack())
				recorder = httptest.NewRecorder()
				renderFallbackError(recorder, r, http.StatusInternalServerError)
				response := formSubmissionResponseFromRecorder(recorder)
				guard.complete(key, submission, response)
				writeFormSubmissionResponse(w, response)
			}
		}()
		next.ServeHTTP(recorder, r)
		response := formSubmissionResponseFromRecorder(recorder)
		guard.complete(key, submission, response)
		writeFormSubmissionResponse(w, response)
	})
}

func formSubmissionResponseFromRecorder(recorder *httptest.ResponseRecorder) formSubmissionResponse {
	response := formSubmissionResponse{
		status:  recorder.Code,
		headers: recorder.Header().Clone(),
		body:    append([]byte(nil), recorder.Body.Bytes()...),
	}
	if response.status == 0 {
		response.status = http.StatusOK
	}
	return response
}

func (g *formSubmissionGuard) key(r *http.Request, body []byte) string {
	return g.keyWithBodyHash(r, sha256.Sum256(body))
}

func (g *formSubmissionGuard) keyWithBodyHash(r *http.Request, bodyHash [32]byte) string {
	var identity string
	if cookie, err := r.Cookie(ownerTokenCookieName); err == nil && cookie.Value != "" {
		identity = "owner:" + cookie.Value
	} else if g.resolver != nil {
		identity = "address:" + g.resolver.ResolveClientIP(r)
	} else {
		identity = "address:" + r.RemoteAddr
	}
	key := sha256.Sum256([]byte(identity + "\x00" + r.Method + "\x00" + r.URL.Path + "\x00" + hex.EncodeToString(bodyHash[:])))
	return hex.EncodeToString(key[:])
}

func (g *formSubmissionGuard) begin(key string) (*formSubmission, bool) {
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	for existingKey, existing := range g.submissions {
		if !existing.expiresAt.IsZero() && !now.Before(existing.expiresAt) {
			delete(g.submissions, existingKey)
		}
	}
	if submission, exists := g.submissions[key]; exists {
		return submission, false
	}
	submission := &formSubmission{done: make(chan struct{})}
	g.submissions[key] = submission
	return submission, true
}

func (g *formSubmissionGuard) complete(key string, submission *formSubmission, response formSubmissionResponse) {
	g.mu.Lock()
	submission.response = response
	submission.expiresAt = time.Now().Add(formSubmissionRetention)
	close(submission.done)
	g.submissions[key] = submission
	g.mu.Unlock()
	time.AfterFunc(formSubmissionRetention, func() {
		g.mu.Lock()
		if g.submissions[key] == submission {
			delete(g.submissions, key)
		}
		g.mu.Unlock()
	})
}

func stateChangingFormPost(r *http.Request) bool {
	if r.Method != http.MethodPost || r.URL == nil || len(r.URL.Path) == 0 || strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/server/docs/graphql" {
		return false
	}
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		return false
	}
	switch contentType {
	case "application/x-www-form-urlencoded", "multipart/form-data":
		return true
	default:
		return false
	}
}

func writeFormSubmissionResponse(w http.ResponseWriter, response formSubmissionResponse) {
	for key, values := range response.headers {
		w.Header()[key] = append([]string(nil), values...)
	}
	w.WriteHeader(response.status)
	_, _ = w.Write(response.body)
}
