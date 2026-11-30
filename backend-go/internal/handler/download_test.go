package handler

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// A download that takes longer than the server's WriteTimeout must still arrive
// whole. Without allowLongDownload the server cuts it mid-body, which is what
// stopped a 1.4 GB hardsub download at 78% on 26 Sep.
func TestLongDownloadOutlivesWriteTimeout(t *testing.T) {
	const chunk, chunks = 64 << 10, 6
	for _, c := range []struct {
		name  string
		allow bool
		whole bool
	}{{"with allowLongDownload", true, true}, {"without it", false, false}} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if c.allow {
					allowLongDownload(w)
				}
				buf := make([]byte, chunk)
				for i := 0; i < chunks; i++ {
					if _, err := w.Write(buf); err != nil {
						return
					}
					w.(http.Flusher).Flush()
					time.Sleep(100 * time.Millisecond)
				}
			}))
			srv.Config.WriteTimeout = 250 * time.Millisecond
			srv.Start()
			defer srv.Close()
			resp, err := http.Get(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			n, _ := io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if whole := n == chunk*chunks; whole != c.whole {
				t.Fatalf("received %d of %d bytes, whole=%v, want whole=%v", n, chunk*chunks, whole, c.whole)
			}
		})
	}
}
