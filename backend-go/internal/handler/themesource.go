package handler

// Which provider an OP/ED round starts on.
//
// The page can fall back from AnimeThemes to the backup by itself, but only by
// waiting: their outage on 26 Sep hung rather than failed, so every round spent
// its first seconds on a dead link, and a guess, which reloads the round, could
// send it back there. The server now checks every few minutes whether
// AnimeThemes' media answers and, while it does not, hands out the backup as the
// first source. The page's own fallback stays for anything this misses.

import (
	"context"
	"net/http"
	"sync"
	"time"
)

const (
	sourceCheckEvery   = 5 * time.Minute
	sourceProbeTimeout = 3 * time.Second
)

type sourceHealth struct {
	mu      sync.Mutex
	checked time.Time
	ok      bool
	probing bool
	probe   func(ctx context.Context, url string) bool
}

var themeSource = &sourceHealth{ok: true, probe: probeMedia}

// primaryOK reports whether the first provider answered at the last check. A
// stale answer is returned as it is while a new check runs in the background,
// so no request ever waits on a probe. Until the first check lands the answer
// is "yes", which is how the page behaved before this existed.
func (s *sourceHealth) primaryOK(url string) bool {
	if url == "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.checked) >= sourceCheckEvery && !s.probing {
		s.probing = true
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), sourceProbeTimeout)
			defer cancel()
			ok := s.probe(ctx, url)
			s.mu.Lock()
			s.ok, s.checked, s.probing = ok, time.Now(), false
			s.mu.Unlock()
		}()
	}
	return s.ok
}

// probeMedia asks for the first byte of a media file. Any answer that is not
// the file (a timeout, a refused connection, a 5xx from their CDN) counts as down.
func probeMedia(ctx context.Context, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent
}

// themeSources orders a round's audio and video so the first of each is the
// one expected to play. While AnimeThemes is down, the backup goes first and
// theirs becomes the fallback, so the page still recovers if the check is wrong.
func themeSources(audio, audioAlt, video, videoAlt string) (string, string, string, string) {
	if audioAlt == "" || themeSource.primaryOK(audio) {
		return audio, audioAlt, video, videoAlt
	}
	if videoAlt != "" {
		video, videoAlt = videoAlt, video
	}
	return audioAlt, audio, video, videoAlt
}
