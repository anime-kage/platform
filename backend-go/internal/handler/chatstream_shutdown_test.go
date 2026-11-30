package handler

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A stopping server must not wait on chat streams: they never end by
// themselves, and during a swap each one kept the old copy alive for the whole
// drain while its viewer missed everything sent through the new copy.
func TestChatStreamEndsOnShutdown(t *testing.T) {
	h := &Handler{chat: newChatHub(), streamsDone: make(chan struct{})}
	srv := httptest.NewServer(http.HandlerFunc(h.chatStream))
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	first, err := r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "retry: 1000") {
		t.Fatalf("first line %q, want the 1s reconnect hint", first)
	}

	done := make(chan error, 1)
	go func() { _, err := io.Copy(io.Discard, r); done <- err }()
	h.CloseStreams()
	h.CloseStreams() // twice must not panic
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("stream still open 2s after CloseStreams")
	}
}
