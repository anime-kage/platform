package handler

// The admin side of the automatic episode pipeline (see auto.go): the series
// it watches, the episodes it is working on, a retry for one that stopped, and
// a look at what a Nyaa search finds before a feed is saved.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"animekage/backend/internal/httpx"
	"animekage/backend/internal/middleware"
	"animekage/backend/internal/nyaa"
	"animekage/backend/internal/repo"
)

// GET /api/admin/auto: feeds and the latest jobs.
func (h *Handler) autoOverview(w http.ResponseWriter, r *http.Request) {
	feeds, err := h.repo.AutoFeeds(r.Context())
	if err != nil {
		httpx.Internal(w, "auto feeds", err)
		return
	}
	jobs, err := h.repo.AutoJobs(r.Context(), 500) // the page pages through them
	if err != nil {
		httpx.Internal(w, "auto jobs", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"feeds": feeds, "jobs": jobs, "enabled": h.cfg.AutoPipeline,
		"streamtapeReady": h.cfg.StreamtapeLogin != "" && h.cfg.StreamtapeKey != "",
	}})
}

type autoFeedBody struct {
	AnimeID       int    `json:"animeId"`
	Query         string `json:"query"`
	NextEpisode   int    `json:"nextEpisode"`
	EpisodeOffset int    `json:"episodeOffset"`
	Active        *bool  `json:"active"`
	MinSeeders    *int   `json:"minSeeders"`
	AudioLang     string `json:"audioLang"`
	Season        int    `json:"season"`
}

func (b autoFeedBody) input(uploader int) (repo.AutoFeedInput, string) {
	q := strings.TrimSpace(b.Query)
	switch {
	case b.AnimeID < 1:
		return repo.AutoFeedInput{}, "Alege seria."
	case len(q) < 3:
		return repo.AutoFeedInput{}, "Scrie căutarea de pe Nyaa."
	case b.NextEpisode < 1:
		return repo.AutoFeedInput{}, "Primul episod trebuie să fie cel puțin 1."
	}
	active := true
	if b.Active != nil {
		active = *b.Active
	}
	seeders := 10
	if b.MinSeeders != nil {
		seeders = *b.MinSeeders
	}
	if seeders < 0 || seeders > 10000 {
		return repo.AutoFeedInput{}, "Numărul minim de seederi nu e valid."
	}
	lang := b.AudioLang
	switch lang {
	case "":
		lang = "jpn"
	case "jpn", "eng":
	default:
		return repo.AutoFeedInput{}, "Limba audio trebuie să fie japoneză sau engleză."
	}
	if b.Season < 0 || b.Season > 99 {
		return repo.AutoFeedInput{}, "Sezonul trebuie să fie între 0 și 99."
	}
	return repo.AutoFeedInput{AnimeID: b.AnimeID, Query: q, NextEpisode: b.NextEpisode,
		EpisodeOffset: b.EpisodeOffset, UploaderID: uploader, Active: active,
		MinSeeders: seeders, AudioLang: lang, Season: b.Season}, ""
}

// POST /api/admin/auto/feeds: a new automated series, credited to whoever adds it.
func (h *Handler) createAutoFeed(w http.ResponseWriter, r *http.Request) {
	var b autoFeedBody
	if err := httpx.Decode(r, &b); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	in, msg := b.input(middleware.UserFrom(r).UserID)
	if msg == "" {
		msg = h.newestSeasonOnly(r.Context(), in.AnimeID)
	}
	if msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	id, err := h.repo.CreateAutoFeed(r.Context(), in)
	if err != nil {
		if repo.IsForeignKeyViolation(err) {
			httpx.Error(w, http.StatusNotFound, "Seria nu există.")
			return
		}
		httpx.Internal(w, "create auto feed", err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"data": map[string]any{"id": id}})
}

// PUT /api/admin/auto/feeds/{id}
func (h *Handler) updateAutoFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IntParam(chi.URLParam(r, "id"))
	var b autoFeedBody
	if !ok || httpx.Decode(r, &b) != nil {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	cur, err := h.repo.AutoFeedByID(r.Context(), id)
	if err != nil {
		notFoundOr(w, err, "Nu există.", "load auto feed")
		return
	}
	in, msg := b.input(cur.UploaderID)
	if msg == "" && in.Active {
		msg = h.newestSeasonOnly(r.Context(), in.AnimeID)
	}
	if msg != "" {
		httpx.Error(w, http.StatusBadRequest, msg)
		return
	}
	if err := h.repo.UpdateAutoFeed(r.Context(), id, in); err != nil {
		notFoundOr(w, err, "Nu există.", "update auto feed")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{"id": id}})
}

// newestSeasonOnly answers why a series cannot be automated, "" when it can:
// only a season that is airing (or about to), and only the newest one in the
// catalog.
func (h *Handler) newestSeasonOnly(ctx context.Context, animeID int) string {
	a, err := h.repo.AnimeByID(ctx, animeID)
	if err != nil {
		return "Seria nu există."
	}
	if a.Status != "airing" && a.Status != "upcoming" {
		return "Se pot automatiza doar serii care rulează acum. Alege sezonul în curs."
	}
	newer, err := h.repo.NewerSeason(ctx, animeID)
	if err != nil {
		slog.Error("auto feed: newer season", "anime", animeID, "err", err)
		return ""
	}
	if newer != "" {
		return "Există deja un sezon mai nou în catalog: " + newer + ". Automatizează-l pe acela."
	}
	return ""
}

// DELETE /api/admin/auto/feeds/{id}
func (h *Handler) deleteAutoFeed(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IntParam(chi.URLParam(r, "id"))
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	if err := h.repo.DeleteAutoFeed(r.Context(), id); err != nil {
		httpx.Internal(w, "delete auto feed", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/admin/auto/jobs/{id}/retry: a stopped job, sent back to the step
// it can resume from.
func (h *Handler) retryAutoJob(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IntParam(chi.URLParam(r, "id"))
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	j, err := h.repo.AutoJobByID(r.Context(), id)
	if err != nil {
		notFoundOr(w, err, "Nu există.", "load auto job")
		return
	}
	stage := "found"
	switch {
	case j.SourceURL != nil:
		stage = "publishing"
	case j.ReleaseID != nil:
		rel, err := h.repo.ReleaseByID(r.Context(), *j.ReleaseID)
		switch {
		case errors.Is(err, repo.ErrNotFound):
			stage = "found" // the release was deleted: start over
		case err != nil:
			httpx.Internal(w, "load release", err)
			return
		case rel.State == "approved":
			stage = "burning"
		case rel.State == "draft":
			stage = "translating"
		default:
			stage = "review"
		}
	}
	if err := h.repo.RetryAutoJob(r.Context(), id, stage); err != nil {
		notFoundOr(w, err, "Doar un episod oprit poate fi reluat.", "retry auto job")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{"stage": stage}})
}

// GET /api/admin/auto/nyaa?q=: what a search finds, with the episode number
// read from each title, so a feed can be checked before it is saved.
func (h *Handler) previewNyaa(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 3 {
		httpx.Error(w, http.StatusBadRequest, "Scrie căutarea de pe Nyaa.")
		return
	}
	items, err := nyaa.Search(r.Context(), q)
	if err != nil {
		httpx.Error(w, http.StatusBadGateway, "Nyaa nu a răspuns: "+err.Error())
		return
	}
	type row struct {
		Title     string `json:"title"`
		Episode   int    `json:"episode"`
		Published string `json:"published"`
		Seeders   int    `json:"seeders"`
		Season    int    `json:"season"`
	}
	out := make([]row, 0, len(items))
	for _, it := range items {
		out = append(out, row{Title: it.Title, Episode: nyaa.EpisodeOf(it.Title), Published: it.Published.Format("2006-01-02 15:04"), Seeders: it.Seeders, Season: nyaa.SeasonOf(it.Title)})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}

// POST /api/admin/auto/feeds/{id}/active {active}: pause or resume a series.
func (h *Handler) setAutoFeedActive(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IntParam(chi.URLParam(r, "id"))
	var body struct {
		Active bool `json:"active"`
	}
	if !ok || httpx.Decode(r, &body) != nil {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	if err := h.repo.SetFeedActive(r.Context(), id, body.Active); err != nil {
		notFoundOr(w, err, "Seria nu există.", "set feed active")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{"active": body.Active}})
}
