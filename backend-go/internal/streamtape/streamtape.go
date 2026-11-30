// Package streamtape uploads a finished episode to Streamtape for the
// automatic pipeline, the same way scripts/streamtape-upload.py does by hand.
package streamtape

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// API is Streamtape's API address; a test points it elsewhere.
var API = "https://api.streamtape.com"

// Upload sends the file at path into folder (the account's root when empty),
// named name (the file's own name when empty), and answers its player (embed)
// URL.
//
// The file's sha256 goes with the request for an upload address, so Streamtape
// itself rejects bytes that arrive damaged, and the digest it reports back is
// checked too: a corrupted copy is an error here, not a broken episode a viewer
// finds.
func Upload(ctx context.Context, login, key, path, folder, name string) (string, error) {
	if login == "" || key == "" {
		return "", errors.New("streamtape: STREAMTAPE_LOGIN and STREAMTAPE_KEY are not set")
	}
	digest, err := fileSHA256(path)
	if err != nil {
		return "", err
	}
	var ul struct {
		Status int    `json:"status"`
		Msg    string `json:"msg"`
		Result struct {
			URL string `json:"url"`
		} `json:"result"`
	}
	q := url.Values{"login": {login}, "key": {key}, "sha256": {digest}}
	if folder != "" {
		q.Set("folder", folder)
	}
	if name == "" {
		name = filepath.Base(path)
	}
	if err := getJSON(ctx, API+"/file/ul?"+q.Encode(), &ul); err != nil {
		return "", err
	}
	if ul.Status != 200 || ul.Result.URL == "" {
		return "", fmt.Errorf("streamtape upload url: %d %s", ul.Status, ul.Msg)
	}

	// Streamed, not buffered: an episode is hundreds of megabytes. Streamtape
	// refuses a chunked body, so the length is worked out in advance: the
	// multipart head and tail are small and built in memory, the file between
	// them is read from disk as it is sent.
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	var head bytes.Buffer
	mw := multipart.NewWriter(&head)
	if _, err := mw.CreateFormFile("file1", name); err != nil {
		return "", err
	}
	headLen := head.Len()
	if err := mw.Close(); err != nil {
		return "", err
	}
	tail := append([]byte(nil), head.Bytes()[headLen:]...)
	head.Truncate(headLen)
	body := io.MultiReader(&head, f, bytes.NewReader(tail))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ul.Result.URL, body)
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(headLen) + info.Size() + int64(len(tail))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := (&http.Client{Timeout: 3 * time.Hour}).Do(req)
	if err != nil {
		return "", fmt.Errorf("streamtape upload: %w", err)
	}
	defer resp.Body.Close()
	var res struct {
		Status int    `json:"status"`
		Msg    string `json:"msg"`
		Result struct {
			ID     string `json:"id"`
			SHA256 string `json:"sha256"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&res); err != nil {
		return "", fmt.Errorf("streamtape upload: unreadable reply (%s): %w", resp.Status, err)
	}
	if res.Status != 200 || res.Result.ID == "" {
		return "", fmt.Errorf("streamtape upload: %d %s", res.Status, res.Msg)
	}
	if res.Result.SHA256 != "" && res.Result.SHA256 != digest {
		return "", fmt.Errorf("streamtape upload: file arrived damaged (sha256 %s, sent %s)", res.Result.SHA256, digest)
	}
	return "https://streamtape.com/e/" + res.Result.ID, nil
}

// Folder answers the id of the folder called name in the account's root,
// creating it when there is none. The upload scripts make one folder per
// series named after its slug, so the pipeline's episodes land beside the ones
// uploaded by hand.
func Folder(ctx context.Context, login, key, name string) (string, error) {
	if login == "" || key == "" {
		return "", errors.New("streamtape: STREAMTAPE_LOGIN and STREAMTAPE_KEY are not set")
	}
	var ls struct {
		Status int    `json:"status"`
		Msg    string `json:"msg"`
		Result struct {
			Folders []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"folders"`
		} `json:"result"`
	}
	q := url.Values{"login": {login}, "key": {key}}
	if err := getJSON(ctx, API+"/file/listfolder?"+q.Encode(), &ls); err != nil {
		return "", err
	}
	if ls.Status != 200 {
		return "", fmt.Errorf("streamtape folders: %d %s", ls.Status, ls.Msg)
	}
	for _, f := range ls.Result.Folders {
		if f.Name == name {
			return f.ID, nil
		}
	}
	var mk struct {
		Status int    `json:"status"`
		Msg    string `json:"msg"`
		Result struct {
			FolderID string `json:"folderid"`
		} `json:"result"`
	}
	q.Set("name", name)
	if err := getJSON(ctx, API+"/file/createfolder?"+q.Encode(), &mk); err != nil {
		return "", err
	}
	if mk.Status != 200 || mk.Result.FolderID == "" {
		return "", fmt.Errorf("streamtape create folder: %d %s", mk.Status, mk.Msg)
	}
	return mk.Result.FolderID, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		// An outage or maintenance page in place of the API's JSON: say that,
		// not "invalid character '<' looking for beginning of value".
		return fmt.Errorf("Streamtape a răspuns cu o pagină în loc de date (HTTP %d): de obicei o pană de scurtă durată la ei", resp.StatusCode)
	}
	return nil
}
