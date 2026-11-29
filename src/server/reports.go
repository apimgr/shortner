// The browser Reporting API collection endpoints, per AI.md PART 11
// "Reporting API (Modern + Legacy)".
package server

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/apimgr/shortner/src/apperr"
	"github.com/apimgr/shortner/src/applog"
	"github.com/apimgr/shortner/src/cache"
	"github.com/apimgr/shortner/src/config"
	"github.com/apimgr/shortner/src/db"
	"github.com/apimgr/shortner/src/security"
)

// maxReportBody caps a single report payload. Browsers send a few KB at
// most; anything larger is a misuse of a public unauthenticated endpoint.
const maxReportBody = 64 << 10

// reportDeps carries what the report endpoints need.
type reportDeps struct {
	cfg      *config.Config
	resolver *ProxyResolver
	audit    *applog.AuditLogger
	limiter  *reportLimiter
}

type reportLimiterOptions struct {
	secret  string
	store   db.Handle
	backend cache.Cache
}

// newReportDeps builds the report endpoints' dependencies.
func newReportDeps(cfg *config.Config, resolver *ProxyResolver, audit *applog.AuditLogger, options ...reportLimiterOptions) *reportDeps {
	var option reportLimiterOptions
	if len(options) > 0 {
		option = options[0]
	}
	return &reportDeps{
		cfg:      cfg,
		resolver: resolver,
		audit:    audit,
		limiter:  newReportLimiter(cfg.Web.Reports, option),
	}
}

// registerReportRoutes mounts the three report groups under the versioned
// API subtree. They are POST-only and unauthenticated by design — the
// browser sends them with no credentials.
func (rd *reportDeps) registerReportRoutes(r chi.Router) {
	r.Post("/server/reports/{name}", rd.handler(""))
}

// handler returns the collector for one report group. Accepted reports
// receive 204 and rate-limited attempts receive 429; neither response echoes
// user-controlled content (AI.md PART 11's Tier 2 rule for public reports).
func (rd *reportDeps) handler(group string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeGroup := group
		if routeGroup == "" {
			routeGroup = chi.URLParam(r, "name")
		}
		if routeGroup != "csp" && routeGroup != "nel" && routeGroup != "default" {
			sendError(w, r, apperr.New(apperr.CodeNotFound))
			return
		}
		defer func() { _, _ = io.Copy(io.Discard, r.Body) }()

		ip := rd.resolver.ResolveClientIP(r)
		allowed, retryAfter := rd.limiter.allow(ip, time.Now())
		if !allowed {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}

		mediaType, _, mediaErr := mime.ParseMediaType(r.Header.Get("Content-Type"))
		expectedMediaType := "application/reports+json"
		if routeGroup == "csp" {
			expectedMediaType = "application/csp-report"
		}
		if mediaErr != nil || mediaType != expectedMediaType {
			sendError(w, r, apperr.New(apperr.CodeUnsupportedMediaType))
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, maxReportBody))
		if err == nil && len(body) > 0 {
			rd.record(routeGroup, ip, body)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// cspReportEnvelope is the legacy `application/csp-report` shape.
type cspReportEnvelope struct {
	CSPReport struct {
		DocumentURI        string `json:"document-uri"`
		ViolatedDirective  string `json:"violated-directive"`
		EffectiveDirective string `json:"effective-directive"`
		BlockedURI         string `json:"blocked-uri"`
		Disposition        string `json:"disposition"`
		StatusCode         int    `json:"status-code"`
	} `json:"csp-report"`
}

// reportsJSONEntry is one entry of the modern `application/reports+json`
// array shared by CSP, NEL, and the default group.
type reportsJSONEntry struct {
	Type string         `json:"type"`
	URL  string         `json:"url"`
	Body map[string]any `json:"body"`
}

// record writes one sanitized audit entry per report. Only the small set
// of structural fields below is kept: a report body is attacker-supplied
// (any page can be made to violate a policy), so nothing else from it is
// ever persisted or logged.
func (rd *reportDeps) record(group, ip string, body []byte) {
	if rd.audit == nil {
		return
	}

	details := map[string]any{"group": group}
	event := "security.report_received"

	var legacy cspReportEnvelope
	if err := json.Unmarshal(body, &legacy); err == nil && legacy.CSPReport.ViolatedDirective != "" {
		event = "security.csp_violation"
		details["violated_directive"] = legacy.CSPReport.ViolatedDirective
		details["effective_directive"] = legacy.CSPReport.EffectiveDirective
		details["blocked_uri"] = legacy.CSPReport.BlockedURI
		details["disposition"] = legacy.CSPReport.Disposition
	} else {
		var modern []reportsJSONEntry
		if err := json.Unmarshal(body, &modern); err == nil && len(modern) > 0 {
			types := make([]string, 0, len(modern))
			for _, entry := range modern {
				types = append(types, entry.Type)
				if entry.Type == "csp-violation" {
					event = "security.csp_violation"
					if v, ok := entry.Body["effectiveDirective"].(string); ok {
						details["effective_directive"] = v
					}
					if v, ok := entry.Body["blockedURL"].(string); ok {
						details["blocked_uri"] = v
					}
				}
				if entry.Type == "network-error" {
					if v, ok := entry.Body["type"].(string); ok {
						details["network_error"] = v
					}
				}
			}
			details["types"] = types
		}
	}

	_ = rd.audit.Write(applog.Entry{
		Time:     time.Now().UTC(),
		Event:    event,
		Category: "security",
		Severity: applog.SeverityWarn,
		Actor:    applog.Actor{IP: ip},
		Details:  details,
		Result:   applog.ResultSuccess,
	})
}

// reportLimiter applies the two simultaneous weighted windows required by
// AI.md PART 11 and persists HMAC-keyed snapshots through PART 10.
type reportRateBackend interface {
	AllowReportRate(minuteKey, burstKey string, minuteLimit, burstLimit int, now time.Time) (bool, int, bool, cache.RateLimitState, cache.RateLimitState)
}

type reportLimiter struct {
	perMinute int
	burst     int
	secret    []byte
	store     db.Handle
	backend   reportRateBackend

	mu        sync.Mutex
	counters  map[string]weightedCounter
	dirty     map[string]struct{}
	dbReady   bool
	stop      chan struct{}
	done      chan struct{}
	stopOnce  sync.Once
	warnOnce  sync.Once
	lastSweep int64
}

// newReportLimiter builds the limiter from config.
func newReportLimiter(cfg config.Reports, options ...reportLimiterOptions) *reportLimiter {
	var option reportLimiterOptions
	if len(options) > 0 {
		option = options[0]
	}
	l := &reportLimiter{
		perMinute: cfg.RateLimitPerMinute,
		burst:     cfg.RateLimitPerIPBurst,
		secret:    []byte(option.secret),
		store:     option.store,
		counters:  map[string]weightedCounter{},
		dirty:     map[string]struct{}{},
		dbReady:   true,
	}
	if counter, ok := option.backend.(reportRateBackend); ok {
		l.backend = counter
	}
	if l.store != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		stored, err := db.LoadRateLimitCounters(ctx, l.store)
		cancel()
		if err != nil {
			log.Printf("rate_limit: could not restore persisted counters; enforcing report limits with empty in-process counters until storage recovers")
		} else {
			now := time.Now().Unix()
			for _, counter := range stored {
				if now-counter.WindowStart < int64((2 * time.Minute).Seconds()) {
					l.counters[counter.Key] = weightedCounter{count: counter.Count, prevCount: counter.PrevCount, windowStart: counter.WindowStart}
				}
			}
		}
		l.stop = make(chan struct{})
		l.done = make(chan struct{})
		go l.persistenceLoop()
	}
	return l
}

// allow counts every attempt in both report windows before deciding.
func (l *reportLimiter) allow(ip string, now time.Time) (bool, int) {
	identity := "ip:" + ip
	minuteKey := security.RateLimitKey(string(l.secret), identity, "reports_minute")
	burstKey := security.RateLimitKey(string(l.secret), identity, "reports_burst")
	l.mu.Lock()
	minuteOK, minuteRetry := l.incrementLocked(minuteKey, time.Minute, l.perMinute, now)
	burstOK, burstRetry := l.incrementLocked(burstKey, 10*time.Second, l.burst, now)
	l.dirty[minuteKey] = struct{}{}
	l.dirty[burstKey] = struct{}{}
	if now.Unix()-l.lastSweep >= 60 {
		for key, counter := range l.counters {
			if counter.windowStart+int64((2*time.Minute).Seconds()) < now.Unix() {
				delete(l.counters, key)
				delete(l.dirty, key)
			}
		}
		l.lastSweep = now.Unix()
	}
	allowed := minuteOK && burstOK && l.dbReady
	retryAfter := minuteRetry
	if burstRetry > retryAfter {
		retryAfter = burstRetry
	}
	l.mu.Unlock()
	if l.backend != nil {
		if backendAllowed, backendRetry, decided, minuteState, burstState := l.backend.AllowReportRate(minuteKey, burstKey, l.perMinute, l.burst, now); decided {
			l.mu.Lock()
			l.counters[minuteKey] = weightedCounter{count: minuteState.Count, prevCount: minuteState.PrevCount, windowStart: minuteState.WindowStart}
			l.counters[burstKey] = weightedCounter{count: burstState.Count, prevCount: burstState.PrevCount, windowStart: burstState.WindowStart}
			l.dirty[minuteKey] = struct{}{}
			l.dirty[burstKey] = struct{}{}
			l.mu.Unlock()
			allowed = backendAllowed
			if backendRetry > retryAfter {
				retryAfter = backendRetry
			}
		} else {
			l.warnOnce.Do(func() {
				log.Printf("cache: external report rate-limit counter unavailable; using persisted in-process counters")
			})
		}
	}
	if !allowed && retryAfter < 1 {
		retryAfter = 1
	}
	return allowed, retryAfter
}

func (l *reportLimiter) incrementLocked(key string, window time.Duration, limit int, now time.Time) (bool, int) {
	return incrementWeighted(l.counters, key, window, limit, now)
}

func (l *reportLimiter) persistenceLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	defer close(l.done)
	for {
		select {
		case <-ticker.C:
			l.mu.Lock()
			dbReady := l.dbReady
			l.mu.Unlock()
			if !dbReady {
				if err := l.restore(context.Background()); err != nil {
					log.Printf("rate_limit: persisted counter restore retry failed: %v", err)
					continue
				}
			}
			if err := l.flush(context.Background()); err != nil {
				log.Printf("rate_limit: persisted counter flush failed: %v", err)
			}
		case <-l.stop:
			return
		}
	}
}

func (l *reportLimiter) restore(ctx context.Context) error {
	stored, err := db.LoadRateLimitCounters(ctx, l.store)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, counter := range stored {
		if now-counter.WindowStart >= int64((2 * time.Minute).Seconds()) {
			continue
		}
		current, ok := l.counters[counter.Key]
		if !ok || counter.WindowStart > current.windowStart || counter.WindowStart == current.windowStart && counter.Count > current.count {
			l.counters[counter.Key] = weightedCounter{count: counter.Count, prevCount: counter.PrevCount, windowStart: counter.WindowStart}
		}
	}
	l.dbReady = true
	return nil
}

func (l *reportLimiter) flush(ctx context.Context) error {
	if l.store == nil {
		return nil
	}
	l.mu.Lock()
	counters := make([]db.RateLimitCounter, 0, len(l.dirty))
	for key := range l.dirty {
		counter, ok := l.counters[key]
		if !ok {
			continue
		}
		counters = append(counters, db.RateLimitCounter{Key: key, Count: counter.count, PrevCount: counter.prevCount, WindowStart: counter.windowStart})
	}
	l.mu.Unlock()
	return db.SaveRateLimitCounters(ctx, l.store, counters)
}

func (l *reportLimiter) stopPersistence(ctx context.Context) error {
	if l.stop == nil {
		return nil
	}
	l.stopOnce.Do(func() { close(l.stop) })
	select {
	case <-l.done:
		return l.flush(ctx)
	case <-ctx.Done():
		return ctx.Err()
	}
}
