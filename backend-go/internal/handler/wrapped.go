package handler

import (
	"net/http"
	"time"

	"animekage/backend/internal/httpx"
	"animekage/backend/internal/middleware"
)

// Anime-Kage Wrapped 2026: a member's year on the site (repo/wrapped.go).
//
// It opens to members in the last days of December. Admins can open it any
// time, so it can be checked before then.
// Both dates fall in Romanian winter time (UTC+2); a fixed zone needs no
// tzdata in the image.
var bucharest = time.FixedZone("EET", 2*60*60)

var (
	wrappedFrom = time.Date(2026, 1, 1, 0, 0, 0, 0, bucharest)
	wrappedOpen = time.Date(2026, 12, 20, 0, 0, 0, 0, bucharest)
)

// GET /api/wrapped
func (h *Handler) wrapped(w http.ResponseWriter, r *http.Request) {
	claims := middleware.UserFrom(r)
	if time.Now().Before(wrappedOpen) && claims.Role != "admin" {
		httpx.JSON(w, http.StatusForbidden, map[string]any{
			"error":   "Anime-Kage Wrapped se deschide pe 20 decembrie.",
			"opensAt": wrappedOpen,
		})
		return
	}
	data, err := h.repo.WrappedFor(r.Context(), claims.UserID, wrappedFrom)
	if err != nil {
		httpx.Internal(w, "wrapped", err)
		return
	}
	// the year before, for the comparison slide; absent when there is nothing
	prev, err := h.repo.WrappedTotals(r.Context(), claims.UserID, wrappedFrom.AddDate(-1, 0, 0), wrappedFrom)
	if err != nil {
		httpx.Internal(w, "wrapped previous", err)
		return
	}
	if prev.Episodes > 0 || prev.Chapters > 0 {
		data.Previous = prev
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": data, "opensAt": wrappedOpen, "preview": time.Now().Before(wrappedOpen)})
}
