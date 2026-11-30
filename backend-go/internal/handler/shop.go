package handler

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"animekage/backend/internal/games"
	"animekage/backend/internal/httpx"
	"animekage/backend/internal/middleware"
	"animekage/backend/internal/repo"
)

// shopEntry is an item as the shop shows it to one member.
type shopEntry struct {
	games.ShopItem
	Owned bool `json:"owned"`
}

// GET /api/games/shop: everything on sale, what the member already owns, and
// their gold, so the page can tell what they can afford.
func (h *Handler) gamesShop(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	ctx := r.Context()
	prof, err := h.repo.EnsureProfile(ctx, u.UserID)
	if err != nil {
		httpx.Internal(w, "load profile", err)
		return
	}
	owned, err := h.repo.OwnedItems(ctx, u.UserID)
	if err != nil {
		httpx.Internal(w, "load purchases", err)
		return
	}
	has := map[string]bool{}
	for _, it := range owned {
		has[it] = true
	}
	items := make([]shopEntry, 0, len(games.Shop))
	for _, it := range games.Shop {
		items = append(items, shopEntry{ShopItem: it, Owned: has[it.Code]})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{"items": items, "gold": prof.Gold}})
}

// POST /api/games/shop/{code}/buy: pay and own. Answers the gold left and the
// themes now unlocked, so the page can offer the new theme straight away.
func (h *Handler) gamesShopBuy(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	ctx := r.Context()
	item, ok := games.ShopItemByCode(chi.URLParam(r, "code"))
	if !ok {
		httpx.Error(w, http.StatusNotFound, "Produsul nu există.")
		return
	}
	if _, err := h.repo.EnsureProfile(ctx, u.UserID); err != nil {
		httpx.Internal(w, "load profile", err)
		return
	}
	left, err := h.repo.BuyItem(ctx, u.UserID, item.Code, item.Price)
	switch {
	case errors.Is(err, repo.ErrExists):
		httpx.Error(w, http.StatusConflict, "Ai deja acest produs.")
		return
	case errors.Is(err, repo.ErrNotEnoughGold):
		httpx.Error(w, http.StatusConflict, "Nu ai destul gold.")
		return
	case err != nil:
		httpx.Internal(w, "buy item", err)
		return
	}
	themes, err := h.ownedThemes(ctx, u.UserID)
	if err != nil {
		httpx.Internal(w, "load themes", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"item": item.Code, "gold": left, "ownedThemes": themes,
	}})
}

// ownedThemes is the site themes a member has bought, for the header's theme
// button. It reads the catalogue, which is why games.Shop never drops an item.
func (h *Handler) ownedThemes(ctx context.Context, userID int) ([]string, error) {
	items, err := h.repo.OwnedItems(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, code := range items {
		if it, ok := games.ShopItemByCode(code); ok && it.Kind == "theme" {
			out = append(out, it.Theme)
		}
	}
	return out, nil
}
