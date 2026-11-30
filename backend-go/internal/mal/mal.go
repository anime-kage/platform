// Package mal talks to MyAnimeList's OFFICIAL API (api.myanimelist.net/v2).
//
// It exists because Jikan — the unofficial scraper the platform reached for
// first — keeps a separate cache entry per anime and serves 504 for whichever
// ones are cold. During the September 2026 degradation that meant eleven
// perfectly ordinary series could not be imported for hours while MAL itself
// was answering normally: every one of them loaded fine from myanimelist.net
// and from this API, and only Jikan's cache was broken.
//
// Authentication is a single Client ID header. Public anime data needs no
// OAuth, no secret and no token refresh, so an empty ClientID simply means
// this source is unavailable and the caller falls through to the next one.
//
// The official API does NOT expose an episode list, which is why Jikan is
// still queried first everywhere and why episode titles keep coming from
// Jikan and Kitsu. This package covers series metadata only.
package mal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"animekage/backend/internal/jikan"
)

const (
	baseURL = "https://api.myanimelist.net/v2"

	// The fields MAL returns are opt-in, and this list is exactly what
	// jikan.AnimeData carries — asking for more would only widen the payload.
	animeFields = "id,title,alternative_titles,synopsis,media_type,status," +
		"num_episodes,mean,start_season,genres,studios,main_picture,broadcast"

	// MAL publishes no rate limit for this API. This is the same pacing the
	// Jikan client uses, chosen so a catalogue import never looks like a
	// scrape rather than because a documented ceiling demands it.
	rateLimitDelay = 334 * time.Millisecond
	maxRetries     = 3
)

type Client struct {
	http     *http.Client
	baseURL  string // overridable in tests
	clientID string

	mu       sync.Mutex
	lastCall time.Time
}

// NewClient returns a client, or nil when no Client ID is configured. A nil
// *Client is safe to hold and reports Configured() == false, so callers can
// keep it in a struct without nil-checking every use site.
func NewClient(clientID string) *Client {
	return &Client{
		http:     &http.Client{Timeout: 15 * time.Second},
		baseURL:  baseURL,
		clientID: strings.TrimSpace(clientID),
	}
}

// Configured reports whether this source can be used at all.
func (c *Client) Configured() bool { return c != nil && c.clientID != "" }

var ErrNotConfigured = fmt.Errorf("mal: no MAL_CLIENT_ID configured")

func (c *Client) get(endpoint string, out any) error {
	if !c.Configured() {
		return ErrNotConfigured
	}
	for attempt := 0; ; attempt++ {
		c.mu.Lock()
		if wait := rateLimitDelay - time.Since(c.lastCall); wait > 0 {
			time.Sleep(wait)
		}
		c.lastCall = time.Now()
		c.mu.Unlock()

		req, err := http.NewRequest(http.MethodGet, c.baseURL+endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-MAL-CLIENT-ID", c.clientID)
		req.Header.Set("User-Agent", "Anime-Kage/1.0.0")

		resp, err := c.http.Do(req)
		if err != nil {
			if attempt < maxRetries {
				time.Sleep(time.Second)
				continue
			}
			return err
		}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests && attempt < maxRetries:
			resp.Body.Close()
			time.Sleep(2 * time.Second)
			continue
		case resp.StatusCode >= 500 && attempt < maxRetries:
			resp.Body.Close()
			time.Sleep(2 * time.Second)
			continue
		case resp.StatusCode == http.StatusNotFound:
			resp.Body.Close()
			return fmt.Errorf("mal: resource not found: %s", endpoint)
		case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
			resp.Body.Close()
			// Worth distinguishing: a bad or revoked Client ID looks nothing
			// like an outage and no amount of retrying fixes it.
			return fmt.Errorf("mal: client id rejected (%d)", resp.StatusCode)
		case resp.StatusCode != http.StatusOK:
			resp.Body.Close()
			return fmt.Errorf("mal: api error: %d", resp.StatusCode)
		}
		err = json.NewDecoder(resp.Body).Decode(out)
		resp.Body.Close()
		return err
	}
}

type named struct {
	Name string `json:"name"`
}

type malAnime struct {
	ID                int    `json:"id"`
	Title             string `json:"title"`
	AlternativeTitles *struct {
		EN string `json:"en"`
	} `json:"alternative_titles"`
	Synopsis    string  `json:"synopsis"`
	MediaType   string  `json:"media_type"`
	Status      string  `json:"status"`
	NumEpisodes *int    `json:"num_episodes"`
	Mean        float64 `json:"mean"`
	StartSeason *struct {
		Year   int    `json:"year"`
		Season string `json:"season"`
	} `json:"start_season"`
	Genres      []named `json:"genres"`
	Studios     []named `json:"studios"`
	MainPicture *struct {
		Large  string `json:"large"`
		Medium string `json:"medium"`
	} `json:"main_picture"`
	Broadcast *struct {
		DayOfWeek string `json:"day_of_the_week"`
		StartTime string `json:"start_time"`
	} `json:"broadcast"`
}

// The official API uses snake_case enums where Jikan echoes MAL's display
// strings, so these maps are deliberately separate from jikan's own.
var statusMap = map[string]string{
	"currently_airing": "airing",
	"finished_airing":  "completed",
	"not_yet_aired":    "upcoming",
}

// ona folds into ova exactly as it does in the Jikan client, so the catalogue
// keeps one bucket for "not a broadcast series". The short promotional kinds
// (music, cm, pv) and tv_special land in special for the same reason: nothing
// in the site treats them differently and inventing types would fragment the
// type filter.
var typeMap = map[string]string{
	"tv": "tv", "movie": "movie", "ova": "ova", "special": "special",
	"ona": "ova", "music": "special", "cm": "special", "pv": "special",
	"tv_special": "special",
}

func ptr[T any](v T) *T { return &v }

// toAnimeData renders MAL's shape into the one the repo already writes, so a
// series imported from here is indistinguishable from a Jikan import.
func toAnimeData(m malAnime) jikan.AnimeData {
	a := jikan.AnimeData{
		MalID:    m.ID,
		Title:    m.Title,
		Episodes: m.NumEpisodes,
		Status:   statusMap[m.Status],
		Type:     typeMap[m.MediaType],
	}
	if m.AlternativeTitles != nil && strings.TrimSpace(m.AlternativeTitles.EN) != "" {
		a.TitleEnglish = ptr(m.AlternativeTitles.EN)
	}
	if s := strings.TrimSpace(m.Synopsis); s != "" {
		a.Synopsis = ptr(s)
	}
	if m.Mean > 0 {
		a.Score = ptr(m.Mean)
	}
	if m.StartSeason != nil {
		if m.StartSeason.Year > 0 {
			a.Year = ptr(m.StartSeason.Year)
		}
		if m.StartSeason.Season != "" {
			a.Season = ptr(m.StartSeason.Season)
		}
	}
	for _, g := range m.Genres {
		a.Genres = append(a.Genres, g.Name)
	}
	for _, s := range m.Studios {
		a.Studios = append(a.Studios, s.Name)
	}
	if m.MainPicture != nil {
		if m.MainPicture.Large != "" {
			a.ImageURL = ptr(m.MainPicture.Large)
		} else if m.MainPicture.Medium != "" {
			a.ImageURL = ptr(m.MainPicture.Medium)
		}
	}
	if m.Broadcast != nil {
		if d := strings.TrimSpace(m.Broadcast.DayOfWeek); d != "" {
			a.BroadcastDay = ptr(d)
		}
		if t := strings.TrimSpace(m.Broadcast.StartTime); t != "" {
			a.BroadcastTime = ptr(t)
		}
	}
	return a
}

// AnimeByID fetches one series by MAL id.
func (c *Client) AnimeByID(malID int) (*jikan.AnimeData, error) {
	var m malAnime
	if err := c.get("/anime/"+strconv.Itoa(malID)+"?fields="+animeFields, &m); err != nil {
		return nil, err
	}
	if m.ID == 0 || strings.TrimSpace(m.Title) == "" {
		return nil, fmt.Errorf("mal: anime %d: empty payload", malID)
	}
	a := toAnimeData(m)
	return &a, nil
}

// SearchAnime looks titles up by name, for the admin's series-import search.
func (c *Client) SearchAnime(q string, limit int) ([]jikan.AnimeData, error) {
	if limit <= 0 || limit > 25 {
		limit = 8
	}
	var resp struct {
		Data []struct {
			Node malAnime `json:"node"`
		} `json:"data"`
	}
	endpoint := "/anime?q=" + url.QueryEscape(q) +
		"&limit=" + strconv.Itoa(limit) + "&fields=" + animeFields
	if err := c.get(endpoint, &resp); err != nil {
		return nil, err
	}
	out := make([]jikan.AnimeData, 0, len(resp.Data))
	for _, r := range resp.Data {
		if r.Node.ID == 0 || strings.TrimSpace(r.Node.Title) == "" {
			continue
		}
		out = append(out, toAnimeData(r.Node))
	}
	return out, nil
}
