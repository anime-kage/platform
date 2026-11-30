package handler

// Repairing a character portrait that stopped loading.
//
// Portraits are saved as the address MAL or AniList gave at import time. MAL
// gives a picture a new address when it is replaced and deletes the old file,
// so a saved address can start answering 404 months later: Miyu Suzuki's did on
// 27 Sep 2026 and the character round showed a blank card. When a portrait
// fails in the browser, the page asks here once. This checks the saved address
// itself (the failure may have been the player's connection), and only if it
// really is gone asks MAL, through Jikan, for the current picture, then AniList.
// A working replacement is saved, so the next player, and the Discord cards,
// get it without asking again.
//
// Outside services are only asked when a picture is really broken, and not
// often: once per character per charImageRetry, and at most charImageBudget
// lookups an hour across the site, so a broken page cannot turn players' browsers
// into a crawler that gets us flagged.

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"animekage/backend/internal/httpx"
)

const (
	charImageRetry  = 6 * time.Hour
	charImageBudget = 30 // lookups per hour, site-wide
	charImageProbe  = 8 * time.Second
)

// charImageLimiter decides whether a character may be looked up now.
type charImageLimiter struct {
	mu      sync.Mutex
	last    map[int]time.Time
	window  time.Time
	used    int
	retry   time.Duration
	budget  int
	nowFunc func() time.Time
}

var charImages = &charImageLimiter{
	last: map[int]time.Time{}, retry: charImageRetry, budget: charImageBudget, nowFunc: time.Now,
}

// allow reports whether id may be looked up, and if so counts it.
func (l *charImageLimiter) allow(id int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.nowFunc()
	if t, ok := l.last[id]; ok && now.Sub(t) < l.retry {
		return false
	}
	if now.Sub(l.window) >= time.Hour {
		l.window, l.used = now, 0
		// Forget characters whose wait is over, so the map does not grow forever.
		for k, t := range l.last {
			if now.Sub(t) >= l.retry {
				delete(l.last, k)
			}
		}
	}
	if l.used >= l.budget {
		return false
	}
	l.used++
	l.last[id] = now
	return true
}

var imageProbeClient = &http.Client{Timeout: charImageProbe}

// imageOK reports whether url answers with an image. Only the first byte is
// asked for; a server that ignores the range sends the file, which is small.
func imageOK(ctx context.Context, url string) bool {
	if url == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Range", "bytes=0-0")
	resp, err := imageProbeClient.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	ok := resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent
	return ok && strings.HasPrefix(resp.Header.Get("Content-Type"), "image/")
}

// POST /api/games/characters/{id}/image
//
// Answers with the portrait to show: a new one when the saved one was broken and
// a replacement was found, otherwise the saved one. Never an error for a
// portrait that cannot be repaired; the page just keeps its blank card.
func (h *Handler) gamesCharImage(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IntParam(chi.URLParam(r, "id"))
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "Personaj invalid")
		return
	}
	ctx := r.Context()
	c, err := h.repo.CharForImage(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "Personaj inexistent")
		return
	}
	if err != nil {
		httpx.Internal(w, "load character", err)
		return
	}
	reply := func(img string) {
		httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{"image": img}})
	}
	if !charImages.allow(id) || imageOK(ctx, c.ImageURL) {
		reply(c.ImageURL)
		return
	}

	found := ""
	if h.jikanUp() {
		if img, err := h.jikan.CharacterImage(id); err != nil {
			h.noteJikanDown()
			slog.Warn("character image: jikan", "char", id, "err", err)
		} else if img != c.ImageURL && imageOK(ctx, img) {
			found = img
		}
	}
	if found == "" {
		fam, err := h.repo.FamilyMalIDs(ctx, c.AnimeID)
		if err != nil {
			httpx.Internal(w, "character family", err)
			return
		}
		if img, err := h.anilist.CharacterImageByMal(c.Name, fam); err != nil {
			slog.Warn("character image: anilist", "char", id, "err", err)
		} else if img != "" && img != c.ImageURL && imageOK(ctx, img) {
			found = img
		}
	}
	if found == "" {
		slog.Warn("character image: no replacement found", "char", id, "name", c.Name)
		reply(c.ImageURL)
		return
	}
	if err := h.repo.SetCharImage(ctx, id, c.ImageURL, found); err != nil {
		httpx.Internal(w, "save character image", err)
		return
	}
	slog.Info("character image repaired", "char", id, "name", c.Name, "old", c.ImageURL, "new", found)
	reply(found)
}
