package handler

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"animekage/backend/internal/httpx"
	"animekage/backend/internal/repo"
)

// Public series pages: the catalog is members-only, but a few hand-picked
// series (anime.public_page) have a page anyone can read, so search engines
// can index them and a visitor can find the way in.
//
// What is served is deliberately the brochure and not the shop: poster,
// description, episode titles and the season list. No player link, no source,
// no subtitle ever goes out through here; watching still needs an account.
// Anything added to these shapes is readable by every scraper.

type publicEpisode struct {
	Number  int     `json:"number"`
	Title   *string `json:"title,omitempty"`
	AirDate *string `json:"airDate,omitempty"`
}

type publicSeason struct {
	Slug   *string `json:"slug,omitempty"`
	Title  string  `json:"title"`
	Year   *int    `json:"year,omitempty"`
	Public bool    `json:"public"`
	// Current marks the series this page is about.
	Current bool `json:"current"`
}

type publicSeries struct {
	Slug          string          `json:"slug"`
	Title         string          `json:"title"`
	TitleEnglish  *string         `json:"titleEnglish,omitempty"`
	TitleRomanian *string         `json:"titleRomanian,omitempty"`
	Synopsis      *string         `json:"synopsis,omitempty"`
	ImageURL      *string         `json:"imageUrl,omitempty"`
	Year          *int            `json:"year,omitempty"`
	Season        *string         `json:"season,omitempty"`
	Type          string          `json:"type"`
	Status        string          `json:"status"`
	Genres        []string        `json:"genres"`
	Studios       []string        `json:"studios"`
	Episodes      []publicEpisode `json:"episodes"`
	Seasons       []publicSeason  `json:"seasons"`
	UpdatedAt     string          `json:"updatedAt"`
}

// GET /api/public/series — the public pages, for the sitemap.
func (h *Handler) publicSeriesList(w http.ResponseWriter, r *http.Request) {
	rows, err := h.repo.PublicSeriesPages(r.Context())
	if err != nil {
		httpx.Internal(w, "public series list", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": rows})
}

// GET /api/public/series/{slug} — one public page; 404 for any series that is
// not public, so this cannot be used to probe the rest of the catalog.
func (h *Handler) publicSeries(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	a, err := h.repo.PublicAnimeBySlug(ctx, chi.URLParam(r, "slug"))
	if errors.Is(err, repo.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "Pagină negăsită")
		return
	}
	if err != nil {
		httpx.Internal(w, "public series", err)
		return
	}

	eps, err := h.repo.EpisodesByAnime(ctx, a.ID)
	if err != nil {
		httpx.Internal(w, "public series episodes", err)
		return
	}
	out := publicSeries{
		Slug: *a.Slug, Title: a.Title, TitleEnglish: a.TitleEnglish, TitleRomanian: a.TitleRomanian,
		Synopsis: a.SynopsisRo, ImageURL: a.ImageURL,
		Year: a.Year, Season: a.Season, Type: a.Type, Status: a.Status,
		Genres: a.Genres, Studios: a.Studios,
		Episodes:  make([]publicEpisode, 0, len(eps)),
		Seasons:   []publicSeason{},
		UpdatedAt: a.UpdatedAt.UTC().Format("2006-01-02"),
	}
	// The Romanian description is the point of the page; English only when
	// nobody has written one yet.
	if out.Synopsis == nil || *out.Synopsis == "" {
		out.Synopsis = a.Synopsis
	}
	for _, e := range eps {
		out.Episodes = append(out.Episodes, publicEpisode{Number: e.EpisodeNumber, Title: e.Title, AirDate: e.AirDate})
	}

	chain, err := h.repo.SeasonChain(ctx, a.ID)
	if err != nil {
		httpx.Internal(w, "public series seasons", err)
		return
	}
	ids := make([]int, 0, len(chain))
	for _, s := range chain {
		ids = append(ids, s.ID)
	}
	pub, err := h.repo.PublicSlugs(ctx, ids)
	if err != nil {
		httpx.Internal(w, "public series seasons", err)
		return
	}
	for _, s := range chain {
		ps := publicSeason{Title: s.Title, Year: s.Year, Public: pub[s.ID], Current: s.ID == a.ID}
		// only a public season gets a link target
		if ps.Public {
			ps.Slug = s.Slug
		}
		out.Seasons = append(out.Seasons, ps)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}
