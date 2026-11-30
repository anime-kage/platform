package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func hits(t *testing.T, h http.Handler, path string, n int) (ok, limited int) {
	t.Helper()
	for i := 0; i < n; i++ {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "203.0.113.7:1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code == http.StatusTooManyRequests {
			limited++
		} else {
			ok++
		}
	}
	return ok, limited
}

// The bug: a chat window opens ~100 emotes from /uploads at once and they were
// counted against the same per-IP bucket as API calls, so the burst ran out
// and a member got rejected emote images. Under SkipPrefix the static path no
// longer spends the API allowance.
func TestSkipPrefixLeavesTheApiAllowanceAlone(t *testing.T) {
	var trusted []netip.Prefix
	h := SkipPrefix(RateLimit(300, 10, trusted), "/uploads/")(okHandler(t, false))

	// Well past the burst of 10, all on the exempt path.
	if ok, limited := hits(t, h, "/uploads/emotes/a.png", 50); limited != 0 {
		t.Errorf("/uploads: %d of 50 limited, want 0 (ok=%d)", limited, ok)
	}
	// The API bucket must still be full afterwards, which is the whole point.
	ok, limited := hits(t, h, "/api/anime", 10)
	if ok != 10 || limited != 0 {
		t.Errorf("after 50 upload requests the api bucket was already spent: ok=%d limited=%d", ok, limited)
	}
	// And it still limits once genuinely exceeded.
	if _, limited := hits(t, h, "/api/anime", 5); limited == 0 {
		t.Error("api path never limited past its burst")
	}
}

// An exemption from one limiter must not mean no limiter at all: the uploads
// route carries its own bucket, and this pins that such a bucket still bites.
func TestExemptPathStillLimitedByItsOwnBucket(t *testing.T) {
	var trusted []netip.Prefix
	// Mirrors the router: global limiter skips /uploads, uploads has its own.
	inner := RateLimit(600, 20, trusted)(okHandler(t, false))
	h := SkipPrefix(RateLimit(300, 10, trusted), "/uploads/")(inner)

	ok, limited := hits(t, h, "/uploads/emotes/a.png", 40)
	if limited == 0 {
		t.Errorf("uploads was unlimited: ok=%d limited=%d", ok, limited)
	}
	if ok < 20 {
		t.Errorf("uploads burst clears only %d, want at least its burst of 20", ok)
	}
}

func TestSkipPrefixMatchesOnlyThePrefix(t *testing.T) {
	var trusted []netip.Prefix
	h := SkipPrefix(RateLimit(300, 3, trusted), "/uploads/")(okHandler(t, false))
	// A path that merely contains the word must not be exempt.
	if _, limited := hits(t, h, "/api/uploads/list", 20); limited == 0 {
		t.Error("/api/uploads/list was treated as exempt; the match must be a prefix")
	}
}
