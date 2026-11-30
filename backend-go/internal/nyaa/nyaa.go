// Package nyaa reads Nyaa's RSS search, for the automatic episode pipeline:
// which episodes a release group has put out, and where their torrents are.
package nyaa

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

// Item is one upload in a search.
type Item struct {
	Title      string
	TorrentURL string
	Published  time.Time
	// Seeders is how many were sharing it when the feed was read.
	Seeders int
}

// Base is Nyaa's address; a test points it elsewhere.
var Base = "https://nyaa.si"

var client = &http.Client{Timeout: 30 * time.Second}

// Search answers the uploads matching query in "Anime - English-translated",
// newest first, as Nyaa's RSS lists them (75 at most).
func Search(ctx context.Context, query string) ([]Item, error) {
	u := Base + "/?page=rss&c=1_2&f=0&q=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Anime-Kage/1.0 (episode pipeline)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("nyaa: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseRSS(body)
}

func parseRSS(body []byte) ([]Item, error) {
	var doc struct {
		Items []struct {
			Title   string `xml:"title"`
			Link    string `xml:"link"`
			PubDate string `xml:"pubDate"`
			Seeders int    `xml:"seeders"` // nyaa:seeders
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("nyaa rss: %w", err)
	}
	out := make([]Item, 0, len(doc.Items))
	for _, it := range doc.Items {
		t, _ := time.Parse(time.RFC1123Z, it.PubDate)
		out = append(out, Item{Title: it.Title, TorrentURL: it.Link, Published: t, Seeders: it.Seeders})
	}
	return out, nil
}

// Season markers, as the groups write them: "S02E05", "Show S2 - 05",
// "Show Season 2 - 05", "Show 2nd Season - 05".
var (
	seasonEpRe  = regexp.MustCompile(`(?i)\bS(\d{1,2})E\d{1,4}\b`)
	seasonTagRe = regexp.MustCompile(`(?i)\bS(\d{1,2})\b`)
	seasonWord  = regexp.MustCompile(`(?i)\bSeason\s*(\d{1,2})\b`)
	seasonOrd   = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)\s+Season\b`)
)

// SeasonOf answers the season an upload names, 0 when it names none.
func SeasonOf(title string) int {
	for _, re := range []*regexp.Regexp{seasonEpRe, seasonWord, seasonOrd, seasonTagRe} {
		if m := re.FindStringSubmatch(title); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

// dubRe marks an English dub release ("[English Dub]", "...WEB-DL.DUB.AAC"):
// its audio is English and it often carries no full English subtitle track.
// A "Dual-Audio" release still has the Japanese track and is fine.
var dubRe = regexp.MustCompile(`(?i)(\bdub\b|\bdubbed\b)`)

// IsDub says whether an upload is an English dub, which the pipeline never
// takes: the team subtitles the Japanese audio.
func IsDub(title string) bool { return dubRe.MatchString(title) }

// episodeRe finds the episode number the way release groups write it:
// "[SubsPlease] Show - 05 (1080p)", "Show - 12v2", "Show S02E05". A batch
// ("01-12") or a movie has no single number and is skipped.
var (
	episodeRe = regexp.MustCompile(`\s-\s(\d{1,4})(?:v\d+)?(?:\s|\.[A-Za-z]|\[|\(|$)`) // "13.5" is a special, not 13
	seasonRe  = regexp.MustCompile(`(?i)\bS\d{1,2}E(\d{1,4})\b`)
	specialRe = regexp.MustCompile(`(?i)\bS0{1,2}E\d{1,4}\b`)
	epRe      = regexp.MustCompile(`(?i)\bEP\s?(\d{1,4})\b`) // "Show EP1215 1080p"
	batchRe   = regexp.MustCompile(`\s-\s\d{1,4}\s?[-~]\s?\d{1,4}\b|(?i)\bbatch\b`)
)

// EpisodeOf is the episode number in an upload's title, or 0 when it is not a
// single episode.
func EpisodeOf(title string) int {
	if batchRe.MatchString(title) {
		return 0
	}
	if specialRe.MatchString(title) {
		return 0 // season 0: a special, not an episode
	}
	for _, re := range []*regexp.Regexp{seasonRe, episodeRe, epRe} {
		if m := re.FindStringSubmatch(title); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}
