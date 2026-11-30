package server

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestHTTPEndpointSwapDrainsRequestsBehindListener(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serveErrors := make(chan error, 4)
	entered := make(chan struct{})
	release := make(chan struct{})
	oldServer := &http.Server{Addr: listener.Addr().String(), Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = fmt.Fprint(w, "old")
	})}
	endpoint := newHTTPSEndpoint(oldServer, listener, serveErrors)
	endpoint.start()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = endpoint.shutdown(ctx)
	})

	transport := &http.Transport{DisableKeepAlives: true}
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	t.Cleanup(transport.CloseIdleConnections)
	oldResponse := make(chan error, 1)
	go func() {
		response, requestErr := client.Get("http://" + listener.Addr().String())
		if requestErr != nil {
			oldResponse <- requestErr
			return
		}
		body, readErr := io.ReadAll(response.Body)
		if requestErr == nil {
			requestErr = readErr
		}
		if closeErr := response.Body.Close(); requestErr == nil {
			requestErr = closeErr
		}
		if requestErr == nil && string(body) != "old" {
			requestErr = fmt.Errorf("old response body = %q", body)
		}
		oldResponse <- requestErr
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("old request did not enter handler")
	}

	newServer := &http.Server{Addr: listener.Addr().String(), Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, "new")
	})}
	swapResult := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		swapResult <- endpoint.swap(newServer, ctx)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for {
		response, requestErr := client.Get("http://" + listener.Addr().String())
		if requestErr == nil {
			body, readErr := io.ReadAll(response.Body)
			if requestErr == nil {
				requestErr = readErr
			}
			_ = response.Body.Close()
			if requestErr == nil && string(body) == "new" {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("new generation did not serve request: %v", requestErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case err := <-swapResult:
		t.Fatalf("swap completed before the old request drained: %v", err)
	default:
	}
	close(release)
	if err := <-oldResponse; err != nil {
		t.Fatalf("old request: %v", err)
	}
	if err := <-swapResult; err != nil {
		t.Fatalf("swap: %v", err)
	}
}
