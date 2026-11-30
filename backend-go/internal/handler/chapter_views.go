package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"animekage/backend/internal/httpx"
	"animekage/backend/internal/middleware"
	"animekage/backend/internal/repo"
)

// POST /api/chapters/{id}/view/time  (auth)
//
// The chapter page reports how long it was open and in view since its last
// report, the same way the episode page does (addEpisodeViewTime). The first
// report records the chapter as opened; Wrapped counts it as read from one
// minute on.
func (h *Handler) addChapterViewTime(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IntParam(chi.URLParam(r, "id"))
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "Invalid chapter ID")
		return
	}
	var body struct {
		Seconds int `json:"seconds"`
	}
	if err := httpx.Decode(r, &body); err != nil || body.Seconds < 1 || body.Seconds > 180 {
		httpx.Error(w, http.StatusBadRequest, "seconds must be between 1 and 180")
		return
	}
	u := middleware.UserFrom(r)
	// Not cancelled with the request: the last report is sent as the page
	// closes, and the browser does not wait for the answer.
	err := h.repo.AddChapterViewTime(context.WithoutCancel(r.Context()), u.UserID, id, body.Seconds)
	if errors.Is(err, repo.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "Chapter not found")
		return
	}
	if err != nil {
		httpx.Internal(w, "chapter view time", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
