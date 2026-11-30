package server

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apimgr/shortner/src/config"
	"github.com/apimgr/shortner/src/db"
)

type performanceConnection struct {
	conn   net.Conn
	reader *bufio.Reader
}

type performanceSample struct {
	open       int64
	goroutines int
	runtimeSys uint64
}

type performanceSchedulerReporter struct{}

func (performanceSchedulerReporter) Healthy() bool { return true }

func TestPerformanceConnectionServerProcess(t *testing.T) {
	if os.Getenv("SHORTNER_PERF_SERVER_CHILD") != "1" {
		return
	}

	dataDir := t.TempDir()
	cfg := config.Default(filepath.Join(dataDir, "performance.sqlite"))
	cfg.Server.Listen = "127.0.0.1"
	cfg.Server.Port = "8090"
	cfg.Server.Limits.IdleTimeout = os.Getenv("SHORTNER_PERF_IDLE_TIMEOUT")
	if cfg.Server.Limits.IdleTimeout == "" {
		cfg.Server.Limits.IdleTimeout = "26h"
	}

	store, err := db.Open(filepath.Join(dataDir, "performance.sqlite"), db.DefaultPool(), nil)
	if err != nil {
		t.Fatalf("open performance database: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Errorf("close performance database: %v", err)
		}
	}()
	app := New(Options{
		Config: cfg, DataDir: dataDir, ConfigDir: t.TempDir(),
		DB: store, Store: store, CacheHealth: func(context.Context) string { return "ok" },
		Scheduler: performanceSchedulerReporter{},
	})
	expectedIdleTimeout, err := config.ParseDuration(cfg.Server.Limits.IdleTimeout, 120*time.Second)
	if err != nil {
		t.Fatalf("parse performance server idle timeout: %v", err)
	}
	if app.httpServer == nil {
		t.Fatal("performance server did not create its HTTP server")
	}
	if app.httpServer.IdleTimeout != expectedIdleTimeout {
		t.Fatalf("performance server idle timeout = %s, want %s", app.httpServer.IdleTimeout, expectedIdleTimeout)
	}
	if app.runtimeDeps != nil && app.runtimeDeps.rateLimiter != nil {
		app.runtimeDeps.rateLimiter.store = nil
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := app.runtimeDeps.rateLimiter.stopPersistence(ctx); err != nil {
			cancel()
			t.Fatalf("stop rate-limit persistence for the capacity fixture: %v", err)
		}
		cancel()
	}
	if app.reportLimiter != nil {
		app.reportLimiter.store = nil
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := app.reportLimiter.stopPersistence(ctx); err != nil {
			cancel()
			t.Fatalf("stop report rate-limit persistence for the capacity fixture: %v", err)
		}
		cancel()
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for the performance server: %v", err)
	}
	var openConnections atomic.Int64
	app.httpServer.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			openConnections.Add(1)
		case http.StateClosed, http.StateHijacked:
			openConnections.Add(-1)
		}
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- app.httpServer.Serve(listener) }()
	fmt.Printf("READY\t%s\t%d\tread=%s,write=%s,idle=%s\n", listener.Addr().String(), app.activeRequests.limit.Load(), app.httpServer.ReadTimeout, app.httpServer.WriteTimeout, app.httpServer.IdleTimeout)

	commands := make(chan string)
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			commands <- scanner.Text()
		}
		close(commands)
	}()
	for command := range commands {
		if command == "STOP" {
			break
		}
		if command == "SAMPLE" {
			emitPerformanceSample(openConnections.Load())
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.httpServer.Shutdown(ctx); err != nil {
		t.Fatalf("shut down performance server: %v", err)
	}
	if err := <-serveDone; err != nil && err != http.ErrServerClosed {
		t.Fatalf("serve performance server: %v", err)
	}
}

func TestPerformanceTwentyFourHourSoak(t *testing.T) {
	if os.Getenv("SHORTNER_PERF_SERVER_CHILD") == "1" {
		return
	}
	connectionCount, err := strconv.Atoi(os.Getenv("SHORTNER_PERF_CONNECTIONS"))
	if err != nil || connectionCount <= 0 {
		t.Skip("set SHORTNER_PERF_CONNECTIONS to run the isolated 24-hour soak")
	}
	if connectionCount < 500000 && os.Getenv("SHORTNER_PERF_ALLOW_SMALL") != "1" {
		t.Fatalf("SHORTNER_PERF_CONNECTIONS=%d is below the required 500000", connectionCount)
	}
	hold := 24 * time.Hour
	if value := os.Getenv("SHORTNER_PERF_SOAK_HOLD"); value != "" {
		hold, err = time.ParseDuration(value)
		if err != nil || hold <= 0 {
			t.Fatalf("invalid SHORTNER_PERF_SOAK_HOLD %q", value)
		}
	}
	idleTimeout := 26 * time.Hour
	if value := os.Getenv("SHORTNER_PERF_IDLE_TIMEOUT"); value != "" {
		idleTimeout, err = time.ParseDuration(value)
		if err != nil || idleTimeout <= hold {
			t.Fatalf("SHORTNER_PERF_IDLE_TIMEOUT must exceed the hold duration")
		}
	}

	command, lines, stdin := startPerformanceServer(t, idleTimeout)
	connections := make([]*performanceConnection, connectionCount)
	t.Cleanup(func() {
		for _, connection := range connections {
			if connection != nil {
				_ = connection.conn.Close()
			}
		}
		_, _ = io.WriteString(stdin, "STOP\n")
		_ = stdin.Close()
		if err := command.Wait(); err != nil {
			t.Errorf("performance server process exited with an error: %v", err)
		}
	})
	var opened atomic.Int64
	var firstError atomic.Pointer[error]
	workers := runtime.GOMAXPROCS(0)
	jobs := make(chan int)
	var dialers sync.WaitGroup
	dialers.Add(workers)
	for range workers {
		go func() {
			defer dialers.Done()
			for index := range jobs {
				conn, err := dialPerformanceConnection(lines.address)
				if err == nil {
					perfConn := performanceConnection{conn: conn, reader: bufio.NewReaderSize(conn, 1024)}
					err = conn.SetDeadline(time.Now().Add(30 * time.Second))
					if err == nil {
						err = exchangePerformanceRequest(perfConn, lines.address)
					}
					if resetErr := conn.SetDeadline(time.Time{}); err == nil {
						err = resetErr
					}
					if err == nil {
						connections[index] = &perfConn
						opened.Add(1)
						continue
					}
					_ = conn.Close()
				}
				if firstError.CompareAndSwap(nil, &err) {
					return
				}
			}
		}()
	}
	for index := range connectionCount {
		if firstError.Load() != nil {
			break
		}
		jobs <- index
	}
	close(jobs)
	dialers.Wait()
	if failure := firstError.Load(); failure != nil {
		t.Fatalf("opened %d of %d idle connections: %v", opened.Load(), connectionCount, *failure)
	}

	probePerformanceConnection(t, *connections[0], lines.address, connectionCount)
	initial := requestPerformanceSample(t, stdin, lines.samples)
	if initial.open != int64(connectionCount) {
		t.Fatalf("server reports %d open connections, want %d", initial.open, connectionCount)
	}
	t.Logf("server process opened %d connections; goroutines=%d runtime_sys=%d bytes; timeouts=%s", initial.open, initial.goroutines, initial.runtimeSys, lines.timeouts)
	workers = lines.activeRequests / 2
	if workers < 1 {
		workers = 1
	}
	if workers > 2048 {
		workers = 2048
	}
	if err := sweepPerformanceConnections(context.Background(), connections, lines.address, workers); err != nil {
		t.Fatalf("warm-up health sweep failed with %d idle connections open: %v", connectionCount, err)
	}
	baseline := requestPerformanceSample(t, stdin, lines.samples)
	if baseline.open != int64(connectionCount) {
		t.Fatalf("server reports %d open connections after warm-up, want %d", baseline.open, connectionCount)
	}
	t.Logf("steady-load baseline: open=%d goroutines=%d runtime_sys=%d bytes", baseline.open, baseline.goroutines, baseline.runtimeSys)
	deadline := time.NewTimer(hold)
	defer deadline.Stop()
	sampleTicker := time.NewTicker(30 * time.Second)
	defer sampleTicker.Stop()
	for {
		select {
		case <-sampleTicker.C:
			if err := sweepPerformanceConnections(context.Background(), connections, lines.address, workers); err != nil {
				t.Fatalf("health sweep failed with %d idle connections open: %v", connectionCount, err)
			}
			sample := requestPerformanceSample(t, stdin, lines.samples)
			t.Logf("soak sample: open=%d goroutines=%d runtime_sys=%d bytes", sample.open, sample.goroutines, sample.runtimeSys)
			if sample.open != baseline.open {
				t.Fatalf("open connections changed from %d to %d during soak", baseline.open, sample.open)
			}
			probePerformanceConnection(t, *connections[0], lines.address, connectionCount)
			maxGoroutines := baseline.goroutines + baseline.goroutines/100
			minGoroutines := baseline.goroutines - baseline.goroutines/100
			if sample.goroutines > maxGoroutines || sample.goroutines < minGoroutines {
				t.Fatalf("goroutines changed from %d to %d during soak", baseline.goroutines, sample.goroutines)
			}
			if sample.runtimeSys > baseline.runtimeSys+baseline.runtimeSys/5 {
				t.Fatalf("runtime memory grew by more than 20%% during soak: baseline=%d current=%d", baseline.runtimeSys, sample.runtimeSys)
			}
		case <-deadline.C:
			final := requestPerformanceSample(t, stdin, lines.samples)
			if final.open != int64(connectionCount) {
				t.Fatalf("final open connections = %d, want %d", final.open, connectionCount)
			}
			probePerformanceConnection(t, *connections[0], lines.address, connectionCount)
			t.Logf("soak complete: duration=%s open=%d goroutines=%d runtime_sys=%d bytes", hold, final.open, final.goroutines, final.runtimeSys)
			return
		}
	}
}

func TestPerformanceConnectionCapacity(t *testing.T) {
	if os.Getenv("SHORTNER_PERF_SERVER_CHILD") == "1" {
		return
	}
	connectionCount, err := strconv.Atoi(os.Getenv("SHORTNER_PERF_CONNECTIONS"))
	if os.Getenv("SHORTNER_PERF_CONNECTIONS") == "" {
		t.Skip("capacity acceptance requires SHORTNER_PERF_CONNECTIONS=500000 or greater")
	}
	if err != nil || connectionCount < 500000 {
		t.Fatalf("capacity acceptance requires at least 500000 connections; got %q", os.Getenv("SHORTNER_PERF_CONNECTIONS"))
	}
	hold, err := time.ParseDuration(os.Getenv("SHORTNER_PERF_CAPACITY_HOLD"))
	if err != nil || hold <= 0 {
		t.Fatal("SHORTNER_PERF_CAPACITY_HOLD must explicitly select a positive capacity-check duration")
	}
	idleTimeout, err := time.ParseDuration(os.Getenv("SHORTNER_PERF_IDLE_TIMEOUT"))
	if err != nil || idleTimeout <= 0 {
		t.Fatal("SHORTNER_PERF_IDLE_TIMEOUT must be a positive duration")
	}
	interval := idleTimeout/2 - time.Second
	if interval <= 0 {
		t.Fatal("configured idle timeout must exceed two seconds")
	}
	command, lines, stdin := startPerformanceServer(t, idleTimeout)
	workers := lines.activeRequests / 2
	if workers < 1 {
		workers = 1
	}
	if workers > 2048 {
		workers = 2048
	}
	t.Logf("capacity setup uses %d health workers for the configured active-request cap of %d", workers, lines.activeRequests)
	dialWorkers := lines.activeRequests / 4
	if dialWorkers < 1 {
		dialWorkers = 1
	}
	connections := make([]*performanceConnection, 0, connectionCount)
	var connectionsMu sync.RWMutex
	var opened atomic.Int64
	stopCtx, cancel := context.WithCancel(context.Background())
	monitorErr := make(chan error, 1)
	fullCapacity := make(chan struct{})
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		for {
			if err := stopCtx.Err(); err != nil {
				return
			}
			connectionsMu.RLock()
			snapshot := append([]*performanceConnection(nil), connections...)
			connectionsMu.RUnlock()
			if len(snapshot) == 0 {
				select {
				case <-time.After(10 * time.Millisecond):
					continue
				case <-stopCtx.Done():
					return
				}
			}
			started := time.Now()
			if err := sweepPerformanceConnections(stopCtx, snapshot, lines.address, workers); err != nil {
				select {
				case monitorErr <- fmt.Errorf("health sweep with %d established connections: %w", len(snapshot), err):
				default:
				}
				cancel()
				return
			}
			elapsed := time.Since(started)
			if elapsed >= interval {
				select {
				case monitorErr <- fmt.Errorf("health sweep took %s with %d connections; must remain below %s", elapsed, len(snapshot), interval):
				default:
				}
				cancel()
				return
			}
			if len(snapshot) == connectionCount && opened.Load() >= int64(connectionCount) {
				select {
				case <-fullCapacity:
				default:
					close(fullCapacity)
				}
			}
			pause := interval - elapsed
			if pause > 0 {
				timer := time.NewTimer(pause)
				select {
				case <-timer.C:
				case <-stopCtx.Done():
					timer.Stop()
					return
				}
			}
		}
	}()

	dialJobs := make(chan int, workers*2)
	var dialers sync.WaitGroup
	dialers.Add(dialWorkers)
	for range dialWorkers {
		go func() {
			defer dialers.Done()
			for index := range dialJobs {
				if stopCtx.Err() != nil {
					return
				}
				conn, dialErr := dialPerformanceConnectionContext(stopCtx, lines.address)
				if dialErr == nil {
					perfConn := &performanceConnection{conn: conn, reader: bufio.NewReaderSize(conn, 1024)}
					dialErr = conn.SetDeadline(time.Now().Add(10 * time.Second))
					if dialErr == nil {
						dialErr = exchangePerformanceRequest(*perfConn, lines.address)
					}
					_ = conn.SetDeadline(time.Time{})
					if dialErr == nil {
						connectionsMu.Lock()
						connections = append(connections, perfConn)
						opened.Add(1)
						connectionsMu.Unlock()
						continue
					}
					_ = conn.Close()
				}
				select {
				case monitorErr <- fmt.Errorf("open connection %d of %d: %w", index+1, connectionCount, dialErr):
				default:
				}
				cancel()
				return
			}
		}()
	}
	for index := range connectionCount {
		select {
		case dialJobs <- index:
		case <-stopCtx.Done():
		}
		if stopCtx.Err() != nil {
			break
		}
	}
	close(dialJobs)

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			cancel()
			dialers.Wait()
			connectionsMu.RLock()
			for _, connection := range connections {
				if connection != nil {
					_ = connection.conn.Close()
				}
			}
			connectionsMu.RUnlock()
			<-monitorDone
			_, _ = io.WriteString(stdin, "STOP\n")
			_ = stdin.Close()
			if err := command.Wait(); err != nil {
				t.Errorf("performance server process exited with an error: %v", err)
			}
		})
	}
	t.Cleanup(cleanup)
	select {
	case err := <-monitorErr:
		cleanup()
		t.Fatal(err)
	case <-fullCapacity:
	case <-time.After(2 * time.Hour):
		cleanup()
		t.Fatal("timed out opening the required HTTP health connections")
	}
	dialers.Wait()
	baseline := requestPerformanceSample(t, stdin, lines.samples)
	if baseline.open != int64(connectionCount) {
		cleanup()
		t.Fatalf("server reports %d open connections after valid initial health responses, want %d", baseline.open, connectionCount)
	}
	t.Logf("capacity target established: connections=%d idle_timeout=%s max_health_interval=%s goroutines=%d runtime_sys=%d bytes", baseline.open, idleTimeout, interval, baseline.goroutines, baseline.runtimeSys)

	deadline := time.NewTimer(hold)
	sampleTicker := time.NewTicker(30 * time.Second)
	defer deadline.Stop()
	defer sampleTicker.Stop()
	for {
		select {
		case err := <-monitorErr:
			cleanup()
			t.Fatal(err)
		case <-sampleTicker.C:
			sample := requestPerformanceSample(t, stdin, lines.samples)
			if sample.open != int64(connectionCount) {
				cleanup()
				t.Fatalf("server reports %d established connections during capacity hold, want %d", sample.open, connectionCount)
			}
		case <-deadline.C:
			final := requestPerformanceSample(t, stdin, lines.samples)
			cleanup()
			if final.open != int64(connectionCount) {
				t.Fatalf("server reports %d established connections at capacity-check end, want %d", final.open, connectionCount)
			}
			t.Logf("capacity check passed: duration=%s established=%d", hold, final.open)
			return
		}
	}
}

func sweepPerformanceConnections(ctx context.Context, connections []*performanceConnection, address string, workers int) error {
	workerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan *performanceConnection, workers*2)
	var firstErr error
	var firstErrOnce sync.Once
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for connection := range jobs {
				if workerCtx.Err() != nil {
					continue
				}
				if err := connection.conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
					firstErrOnce.Do(func() { firstErr = err; cancel() })
					continue
				}
				err := exchangePerformanceRequest(*connection, address)
				if resetErr := connection.conn.SetDeadline(time.Time{}); err == nil {
					err = resetErr
				}
				if err != nil {
					firstErrOnce.Do(func() { firstErr = err; cancel() })
				}
			}
		}()
	}
	for _, connection := range connections {
		select {
		case jobs <- connection:
		case <-workerCtx.Done():
		}
		if workerCtx.Err() != nil {
			break
		}
	}
	close(jobs)
	wg.Wait()
	return firstErr
}

func probePerformanceConnection(t *testing.T, connection performanceConnection, address string, connectionCount int) {
	t.Helper()
	started := time.Now()
	if err := exchangePerformanceRequest(connection, address); err != nil {
		t.Fatalf("HTTP probe failed with %d idle connections open: %v", connectionCount, err)
	}
	if elapsed := time.Since(started); elapsed >= 10*time.Second {
		t.Fatalf("HTTP probe took %s with %d idle connections open, limit is 10s", elapsed, connectionCount)
	}
}

type performanceServerProcess struct {
	address        string
	activeRequests int
	timeouts       string
	samples        chan performanceSample
}

func startPerformanceServer(t *testing.T, idleTimeout time.Duration) (*exec.Cmd, performanceServerProcess, io.WriteCloser) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test executable: %v", err)
	}
	command := exec.Command(executable, "-test.run=^TestPerformanceConnectionServerProcess$")
	command.Env = append(os.Environ(), "SHORTNER_PERF_SERVER_CHILD=1", "SHORTNER_PERF_IDLE_TIMEOUT="+idleTimeout.String())
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("open performance server output: %v", err)
	}
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatalf("open performance server input: %v", err)
	}
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		t.Fatalf("start performance server process: %v", err)
	}
	ready := false
	defer func() {
		if !ready {
			_ = stdin.Close()
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	}()
	lines := make(chan string, 4096)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()
	process := performanceServerProcess{samples: make(chan performanceSample, 4096)}
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("performance server process exited before it became ready")
			}
			if strings.HasPrefix(line, "READY\t") {
				fields := strings.SplitN(strings.TrimPrefix(line, "READY\t"), "\t", 3)
				if len(fields) != 3 {
					t.Fatalf("performance server reported malformed readiness: %q", line)
				}
				process.address = fields[0]
				process.activeRequests, err = strconv.Atoi(fields[1])
				if err != nil || process.activeRequests < 1 {
					t.Fatalf("performance server reported an invalid active-request limit: %q", fields[1])
				}
				process.timeouts = fields[2]
				go collectPerformanceSamples(lines, process.samples)
				ready = true
				return command, process, stdin
			}
		case <-time.After(30 * time.Second):
			t.Fatal("timed out waiting for performance server startup")
		}
	}
}

func collectPerformanceSamples(lines <-chan string, samples chan<- performanceSample) {
	defer close(samples)
	for line := range lines {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 || fields[0] != "SAMPLE" {
			continue
		}
		open, err1 := strconv.ParseInt(fields[1], 10, 64)
		goroutines, err2 := strconv.Atoi(fields[2])
		runtimeSys, err3 := strconv.ParseUint(fields[3], 10, 64)
		if err1 == nil && err2 == nil && err3 == nil {
			samples <- performanceSample{open: open, goroutines: goroutines, runtimeSys: runtimeSys}
		}
	}
}

func emitPerformanceSample(open int64) {
	runtime.GC()
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	fmt.Printf("SAMPLE\t%d\t%d\t%d\n", open, runtime.NumGoroutine(), memory.Sys)
}

func requestPerformanceSample(t *testing.T, stdin io.Writer, samples <-chan performanceSample) performanceSample {
	t.Helper()
	if _, err := io.WriteString(stdin, "SAMPLE\n"); err != nil {
		t.Fatalf("request server process metrics: %v", err)
	}
	select {
	case sample, ok := <-samples:
		if !ok {
			t.Fatal("performance server process stopped during sampling")
		}
		return sample
	case <-time.After(30 * time.Second):
		t.Fatal("timed out waiting for performance server metrics")
		return performanceSample{}
	}
}

func dialPerformanceConnection(address string) (net.Conn, error) {
	return dialPerformanceConnectionContext(context.Background(), address)
}

func dialPerformanceConnectionContext(ctx context.Context, address string) (net.Conn, error) {
	remote, err := net.ResolveTCPAddr("tcp4", address)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: -1,
		LocalAddr: &net.TCPAddr{IP: performanceSourceIP(int(openedPerformanceConnectionCount.Add(1)))},
	}
	return dialer.DialContext(ctx, "tcp4", remote.String())
}

var openedPerformanceConnectionCount atomic.Int64

func performanceSourceIP(index int) net.IP {
	const addressesPerBlock = 254 * 256
	index %= addressesPerBlock
	return net.IPv4(127, 0, byte(index/254), byte(index%254+1))
}

func exchangePerformanceRequest(connection performanceConnection, address string) error {
	if _, err := fmt.Fprintf(connection.conn, "GET /server/healthz HTTP/1.1\r\nHost: %s\r\nConnection: keep-alive\r\n\r\n", address); err != nil {
		return err
	}
	response, err := http.ReadResponse(connection.reader, &http.Request{Method: http.MethodGet})
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		_ = response.Body.Close()
		return fmt.Errorf("health endpoint returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	_, copyErr := io.Copy(io.Discard, response.Body)
	closeErr := response.Body.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if response.Close {
		return fmt.Errorf("server closed the idle connection after HTTP %d", response.StatusCode)
	}
	return nil
}
