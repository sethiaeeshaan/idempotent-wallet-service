package main

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestShutdownDrainsRequest(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan struct{})
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-release
			w.WriteHeader(http.StatusNoContent)
		}))
	}()
	result := make(chan int, 1)
	go func() {
		client := http.Client{Timeout: 5 * time.Second}
		resp, err := client.Get("http://" + ln.Addr().String())
		if err != nil {
			result <- 0
			return
		}
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close response body: %v", err)
		}
		result <- resp.StatusCode
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach server")
	}
	cancel()
	// Shutdown closes the listener before waiting for active handlers.
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", ln.Addr().String(), 100*time.Millisecond)
		if err != nil {
			break
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("listener stayed open during shutdown")
		}
		time.Sleep(time.Millisecond)
	}
	release <- struct{}{}
	if status := <-result; status != http.StatusNoContent {
		t.Errorf("in-flight request status = %d, want 204", status)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
