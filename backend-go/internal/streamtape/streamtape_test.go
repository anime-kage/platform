package streamtape

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "ep.mp4")
	content := []byte(strings.Repeat("video", 1000))
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	want := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	damaged := false
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file/ul":
			if r.URL.Query().Get("sha256") != want || r.URL.Query().Get("login") != "me" || r.URL.Query().Get("folder") != "F1" {
				t.Errorf("bad upload request %s", r.URL.RawQuery)
			}
			fmt.Fprintf(w, `{"status":200,"result":{"url":%q}}`, srv.URL+"/up")
		case "/up":
			// Streamtape answers a chunked body with a 500
			if len(r.TransferEncoding) > 0 || r.ContentLength <= 0 {
				t.Errorf("upload sent without a length: %v %d", r.TransferEncoding, r.ContentLength)
			}
			f, fh, err := r.FormFile("file1")
			if err != nil {
				t.Fatal(err)
			}
			if fh.Filename != "Show-ep-01.ro-hardsub.mp4" {
				t.Errorf("uploaded as %q", fh.Filename)
			}
			got, _ := io.ReadAll(f)
			s := sha256.Sum256(got)
			digest := hex.EncodeToString(s[:])
			if damaged {
				digest = "0000"
			}
			fmt.Fprintf(w, `{"status":200,"result":{"id":"AbC123","sha256":%q}}`, digest)
		}
	}))
	defer srv.Close()
	API = srv.URL

	u, err := Upload(context.Background(), "me", "secret", path, "F1", "Show-ep-01.ro-hardsub.mp4")
	if err != nil || u != "https://streamtape.com/e/AbC123" {
		t.Fatalf("Upload = %q, %v", u, err)
	}
	damaged = true
	if _, err := Upload(context.Background(), "me", "secret", path, "F1", "Show-ep-01.ro-hardsub.mp4"); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("a damaged upload must fail, got %v", err)
	}
	if _, err := Upload(context.Background(), "", "", path, "", ""); err == nil {
		t.Fatal("missing credentials must fail")
	}
}

func TestFolder(t *testing.T) {
	created := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/file/listfolder":
			fmt.Fprint(w, `{"status":200,"result":{"folders":[{"id":"OP1","name":"one-piece"},{"id":"SD1","name":"sakamoto-days"}],"files":[]}}`)
		case "/file/createfolder":
			created = r.URL.Query().Get("name")
			fmt.Fprint(w, `{"status":200,"result":{"folderid":"NEW1"}}`)
		}
	}))
	defer srv.Close()
	API = srv.URL

	if id, err := Folder(context.Background(), "me", "secret", "sakamoto-days"); err != nil || id != "SD1" || created != "" {
		t.Fatalf("existing folder: %q %v (created %q)", id, err, created)
	}
	if id, err := Folder(context.Background(), "me", "secret", "meitantei-conan"); err != nil || id != "NEW1" || created != "meitantei-conan" {
		t.Fatalf("new folder: %q %v (created %q)", id, err, created)
	}
}

func TestGetJSONOutagePage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, "<html><body>502 Bad Gateway</body></html>")
	}))
	defer srv.Close()
	API = srv.URL
	_, err := Upload(context.Background(), "me", "secret", writeTemp(t), "", "")
	if err == nil || !strings.Contains(err.Error(), "pagină în loc de date (HTTP 502)") {
		t.Fatalf("want a readable outage error, got %v", err)
	}
}

func writeTemp(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.mp4")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
