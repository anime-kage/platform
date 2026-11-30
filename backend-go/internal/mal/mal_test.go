package mal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The payload MAL actually returned for Panlong (mal 63967) — the entry Jikan
// was serving 504 for while this answered fine. Trimmed to the fields asked
// for, values verbatim.
const panlongJSON = `{
  "id": 63967,
  "title": "Panlong",
  "alternative_titles": {"en": "Coiling Dragon", "ja": "盘龙"},
  "synopsis": "On Yulan Continent, a fantasy world.",
  "media_type": "ona",
  "status": "finished_airing",
  "num_episodes": 20,
  "mean": 7.34,
  "start_season": {"year": 2026, "season": "spring"},
  "genres": [{"id": 1, "name": "Action"}, {"id": 2, "name": "Adventure"}],
  "studios": [{"id": 1, "name": "CG Year"}],
  "main_picture": {"medium": "https://cdn/m.jpg", "large": "https://cdn/l.jpg"}
}`

func newTestClient(h http.Handler) (*Client, *httptest.Server) {
	srv := httptest.NewServer(h)
	c := NewClient("test-client-id")
	c.baseURL = srv.URL
	c.http = srv.Client()
	return c, srv
}

func TestAnimeByIDMapsOfficialShape(t *testing.T) {
	var gotClientID, gotPath string
	c, srv := newTestClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotClientID = r.Header.Get("X-MAL-CLIENT-ID")
		gotPath = r.URL.Path
		w.Write([]byte(panlongJSON))
	}))
	defer srv.Close()

	a, err := c.AnimeByID(63967)
	if err != nil {
		t.Fatalf("AnimeByID: %v", err)
	}
	if gotClientID != "test-client-id" {
		t.Errorf("X-MAL-CLIENT-ID = %q, want the configured id", gotClientID)
	}
	if gotPath != "/anime/63967" {
		t.Errorf("path = %q, want /anime/63967", gotPath)
	}
	if a.MalID != 63967 || a.Title != "Panlong" {
		t.Errorf("id/title = %d/%q", a.MalID, a.Title)
	}
	if a.TitleEnglish == nil || *a.TitleEnglish != "Coiling Dragon" {
		t.Errorf("TitleEnglish = %v", a.TitleEnglish)
	}
	// The official API uses snake_case enums, not MAL's display strings, so
	// these two are the mappings that would silently produce junk if wrong.
	if a.Status != "completed" {
		t.Errorf("Status = %q, want completed (from finished_airing)", a.Status)
	}
	if a.Type != "ova" {
		t.Errorf("Type = %q, want ova (ona folds into ova)", a.Type)
	}
	if a.Episodes == nil || *a.Episodes != 20 {
		t.Errorf("Episodes = %v", a.Episodes)
	}
	if a.Score == nil || *a.Score != 7.34 {
		t.Errorf("Score = %v", a.Score)
	}
	if a.Year == nil || *a.Year != 2026 {
		t.Errorf("Year = %v", a.Year)
	}
	if a.Season == nil || *a.Season != "spring" {
		t.Errorf("Season = %v", a.Season)
	}
	if len(a.Genres) != 2 || a.Genres[0] != "Action" {
		t.Errorf("Genres = %v", a.Genres)
	}
	if len(a.Studios) != 1 || a.Studios[0] != "CG Year" {
		t.Errorf("Studios = %v", a.Studios)
	}
	// large beats medium: the catalogue renders posters at card size.
	if a.ImageURL == nil || *a.ImageURL != "https://cdn/l.jpg" {
		t.Errorf("ImageURL = %v, want the large one", a.ImageURL)
	}
}

func TestTypeAndStatusMaps(t *testing.T) {
	for in, want := range map[string]string{
		"tv": "tv", "movie": "movie", "ova": "ova", "special": "special",
		"ona": "ova", "music": "special", "tv_special": "special",
	} {
		if got := typeMap[in]; got != want {
			t.Errorf("typeMap[%q] = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"currently_airing": "airing", "finished_airing": "completed",
		"not_yet_aired": "upcoming",
	} {
		if got := statusMap[in]; got != want {
			t.Errorf("statusMap[%q] = %q, want %q", in, got, want)
		}
	}
}

// An unset MAL_CLIENT_ID must be a clean "skip this source", not a panic and
// not a request that goes out and 403s.
func TestNotConfiguredIsSkippedNotCalled(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer srv.Close()
	c := NewClient("   ")
	c.baseURL = srv.URL
	c.http = srv.Client()

	if c.Configured() {
		t.Error("Configured() = true for a blank client id")
	}
	if _, err := c.AnimeByID(1); err != ErrNotConfigured {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
	if called {
		t.Error("a request went out despite no client id")
	}
}

func TestEmptyPayloadIsAnError(t *testing.T) {
	c, srv := newTestClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{})
	}))
	defer srv.Close()
	if _, err := c.AnimeByID(1); err == nil {
		t.Error("an empty payload must not import as a blank series")
	}
}

func TestBadClientIDIsNotRetriedAsAnOutage(t *testing.T) {
	calls := 0
	c, srv := newTestClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	if _, err := c.AnimeByID(1); err == nil {
		t.Fatal("a rejected client id must be an error")
	}
	if calls != 1 {
		t.Errorf("made %d calls; a bad credential is not worth retrying", calls)
	}
}
