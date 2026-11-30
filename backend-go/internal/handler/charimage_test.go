package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCharImageLimiter(t *testing.T) {
	now := time.Date(2026, 9, 27, 10, 0, 0, 0, time.UTC)
	l := &charImageLimiter{last: map[int]time.Time{}, retry: 6 * time.Hour, budget: 3,
		nowFunc: func() time.Time { return now }}

	if !l.allow(1) {
		t.Fatal("first lookup of a character must be allowed")
	}
	if l.allow(1) {
		t.Fatal("the same character again within the retry time must wait")
	}
	if !l.allow(2) || !l.allow(3) {
		t.Fatal("other characters are allowed while the budget lasts")
	}
	if l.allow(4) {
		t.Fatal("the hourly budget is 3; the 4th character must wait")
	}
	now = now.Add(61 * time.Minute)
	if !l.allow(4) {
		t.Fatal("a new hour brings a new budget")
	}
	if l.allow(1) {
		t.Fatal("character 1 still waits: its 6 hours are not over")
	}
	now = now.Add(6 * time.Hour)
	if !l.allow(1) {
		t.Fatal("after the retry time the character may be looked up again")
	}
}

func TestImageOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			w.WriteHeader(http.StatusPartialContent)
		case "/full.png": // ignores the range
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("png"))
		case "/page": // a CDN error page that answers 200
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html>"))
		default: // MAL's answer for a replaced picture
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	for path, want := range map[string]bool{"/ok.jpg": true, "/full.png": true, "/page": false, "/gone.jpg": false} {
		if got := imageOK(ctx, srv.URL+path); got != want {
			t.Errorf("imageOK(%s) = %v, want %v", path, got, want)
		}
	}
	if imageOK(ctx, "") {
		t.Error("an empty address is not an image")
	}
}
