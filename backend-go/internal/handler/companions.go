package handler

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"animekage/backend/internal/games"
	"animekage/backend/internal/httpx"
	"animekage/backend/internal/middleware"
	"animekage/backend/internal/repo"
)

// companionForm is one species as the page shows it.
type companionForm struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func formOf(id int) companionForm {
	s, _ := games.CompanionByID(id)
	return companionForm{ID: s.ID, Name: s.Name}
}

func formsOf(ids []int) []companionForm {
	out := make([]companionForm, 0, len(ids))
	for _, id := range ids {
		out = append(out, formOf(id))
	}
	return out
}

// companionView is a companion a member owns.
type companionView struct {
	Line     int             `json:"line"`
	Gen      int             `json:"gen"`
	Rarity   string          `json:"rarity"`
	Species  companionForm   `json:"species"`  // furthest form reached
	Shown    companionForm   `json:"shown"`    // form on display
	Unlocked []companionForm `json:"unlocked"` // forms it may be shown as
	Care     int             `json:"care"`
	Active   bool            `json:"active"`
	// NextAt is the care the next evolution needs, 0 at a final form.
	NextAt int `json:"nextAt"`
	// EvolveTo is what it can evolve into right now (several for Eevee),
	// empty until it has the care for it.
	EvolveTo []companionForm `json:"evolveTo"`
	// FedToday and PettedToday are the member's: care is once a day per member,
	// given to the active companion, so they are the same on every card.
	FedToday    bool `json:"fedToday"`
	PettedToday bool `json:"pettedToday"`
	// Mood, for the active companion only: "fericit" when the member cared for
	// it today or yesterday, "bine" after two days, "trist" after three or more.
	// The others are "odihna": they rest, and do not pine for care they cannot
	// be given. None of them ever dies or leaves.
	Mood string `json:"mood"`
}

// memberCare is what a member did today, and when they last cared at all,
// across every companion they own.
type memberCare struct {
	fedToday, pettedToday bool
	last                  time.Time
}

func careOf(rows []repo.CompanionRow, now time.Time) memberCare {
	today := careDay(now)
	var m memberCare
	for _, c := range rows {
		for _, d := range []*time.Time{c.FedOn, c.PettedOn} {
			if d != nil && careDay(*d).After(m.last) {
				m.last = careDay(*d)
			}
		}
		// a newly hatched first companion is happy, not sad for want of care
		if c.Active && careDay(c.HatchedAt).After(m.last) {
			m.last = careDay(c.HatchedAt)
		}
		m.fedToday = m.fedToday || (c.FedOn != nil && careDay(*c.FedOn).Equal(today))
		m.pettedToday = m.pettedToday || (c.PettedOn != nil && careDay(*c.PettedOn).Equal(today))
	}
	return m
}

// careDay is the date the daily care resets on: the database's CURRENT_DATE,
// which is UTC (03:00 in Romania in summer, 02:00 in winter).
func careDay(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func companionMood(active bool, m memberCare, now time.Time) string {
	if !active {
		return "odihna"
	}
	switch days := int(careDay(now).Sub(m.last).Hours() / 24); {
	case days <= 1:
		return "fericit"
	case days == 2:
		return "bine"
	default:
		return "trist"
	}
}

func toCompanionView(c repo.CompanionRow, m memberCare) companionView {
	v := companionView{
		Line: c.Line, Gen: games.CompanionGen(c.Line), Rarity: games.CompanionLineRarity(c.Line),
		Species: formOf(c.Species), Shown: formOf(c.Shown),
		Unlocked: formsOf(games.CompanionPath(c.Species)),
		Care:     c.Care, Active: c.Active,
	}
	if len(games.CompanionEvolvesTo(c.Species)) > 0 {
		v.NextAt = games.EvolveAt[games.CompanionStage(c.Species)+1]
	}
	v.EvolveTo = formsOf(games.CompanionCanEvolve(c.Species, c.Care))
	v.FedToday, v.PettedToday = m.fedToday, m.pettedToday
	v.Mood = companionMood(c.Active, m, time.Now())
	return v
}

// companionView loads one of a member's companions with the member's care, for
// the answer to an action on it.
func (h *Handler) companionView(ctx context.Context, userID, line int) (*companionView, error) {
	rows, err := h.repo.Companions(ctx, userID)
	if err != nil {
		return nil, err
	}
	m := careOf(rows, time.Now())
	for _, c := range rows {
		if c.Line == line {
			v := toCompanionView(c, m)
			return &v, nil
		}
	}
	return nil, repo.ErrNotFound
}

// GET /api/games/companions: the member's companions, the whole catalogue (to
// show what is still missing), the egg's price and odds, and their gold.
func (h *Handler) gamesCompanions(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	ctx := r.Context()
	prof, err := h.repo.EnsureProfile(ctx, u.UserID)
	if err != nil {
		httpx.Internal(w, "load profile", err)
		return
	}
	rows, err := h.repo.Companions(ctx, u.UserID)
	if err != nil {
		httpx.Internal(w, "load companions", err)
		return
	}
	m := careOf(rows, time.Now())
	owned := make([]companionView, 0, len(rows))
	for _, c := range rows {
		owned = append(owned, toCompanionView(c, m))
	}
	type lineView struct {
		Base    int             `json:"base"`
		Gen     int             `json:"gen"`
		Rarity  string          `json:"rarity"`
		Members []companionForm `json:"members"`
	}
	lines := []lineView{}
	for _, l := range games.CompanionLines() {
		lines = append(lines, lineView{Base: l.Base, Gen: games.CompanionGen(l.Base), Rarity: l.Rarity, Members: formsOf(games.CompanionLineMembers(l.Base))})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"owned": owned, "lines": lines, "gold": prof.Gold,
		"eggPrice": games.EggPrice, "duplicateRefund": games.DuplicateRefund, "odds": games.RarityWeight,
	}})
}

// POST /api/games/companions/egg: buy a mystery egg and hatch it.
func (h *Handler) gamesHatchEgg(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	ctx := r.Context()
	if _, err := h.repo.EnsureProfile(ctx, u.UserID); err != nil {
		httpx.Internal(w, "load profile", err)
		return
	}
	line := games.RollEgg(rand.IntN)
	dup, gold, err := h.repo.HatchEgg(ctx, u.UserID, line.Base, games.EggPrice, games.DuplicateRefund)
	if errors.Is(err, repo.ErrNotEnoughGold) {
		httpx.Error(w, http.StatusConflict, "Nu ai destul gold pentru un ou.")
		return
	}
	if err != nil {
		httpx.Internal(w, "hatch egg", err)
		return
	}
	refund := 0
	if dup {
		refund = games.DuplicateRefund
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"species": formOf(line.Base), "rarity": line.Rarity,
		"duplicate": dup, "refund": refund, "gold": gold,
	}})
}

// POST /api/games/companions/{line}/active: the companion to show on the site.
func (h *Handler) gamesSetActiveCompanion(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	line, ok := httpx.IntParam(chi.URLParam(r, "line"))
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "Companion invalid")
		return
	}
	err := h.repo.SetActiveCompanion(r.Context(), u.UserID, line)
	if errors.Is(err, repo.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "Nu ai acest companion.")
		return
	}
	if err != nil {
		httpx.Internal(w, "set active companion", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{"line": line}})
}

// GET /api/games/companions/active: the companion that walks on the site, for
// every page. Small on purpose: the site asks for it on load, the collection
// with its whole catalogue is only for the Pokémoni page. data is null for a
// member with no companion.
func (h *Handler) gamesActiveCompanion(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	rows, err := h.repo.Companions(r.Context(), u.UserID)
	if err != nil {
		httpx.Internal(w, "load active companion", err)
		return
	}
	m := careOf(rows, time.Now())
	for _, c := range rows {
		if c.Active {
			httpx.JSON(w, http.StatusOK, map[string]any{"data": toCompanionView(c, m)})
			return
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": nil})
}

// POST /api/games/companions/{line}/feed and /pet: today's care, for the
// active companion only, once a day per member. Answers the companion as it is
// now; 409 when it is not the active one or the member already did it today.
func (h *Handler) gamesCareCompanion(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := middleware.UserFrom(r)
		ctx := r.Context()
		line, ok := httpx.IntParam(chi.URLParam(r, "line"))
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "Pokémon invalid")
			return
		}
		c, err := h.repo.CompanionOf(ctx, u.UserID, line)
		if errors.Is(err, repo.ErrNotFound) {
			httpx.Error(w, http.StatusNotFound, "Nu ai acest Pokémon.")
			return
		}
		if err != nil {
			httpx.Internal(w, "load companion", err)
			return
		}
		if !c.Active {
			httpx.Error(w, http.StatusConflict, "Doar Pokémonul activ poate fi îngrijit.")
			return
		}
		_, err = h.repo.CareCompanion(ctx, u.UserID, kind)
		switch {
		case errors.Is(err, repo.ErrAlreadyToday):
			msg := "Ai hrănit deja azi. Revino mâine."
			if kind == "pet" {
				msg = "Ai mângâiat deja azi. Revino mâine."
			}
			httpx.Error(w, http.StatusConflict, msg)
			return
		case errors.Is(err, repo.ErrNotFound):
			httpx.Error(w, http.StatusConflict, "Doar Pokémonul activ poate fi îngrijit.")
			return
		case err != nil:
			httpx.Internal(w, "care for companion", err)
			return
		}
		h.answerCompanion(w, r, line)
	}
}

// answerCompanion replies with one companion as it is now.
func (h *Handler) answerCompanion(w http.ResponseWriter, r *http.Request, line int) {
	v, err := h.companionView(r.Context(), middleware.UserFrom(r).UserID, line)
	if err != nil {
		httpx.Internal(w, "load companion", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": v})
}

// POST /api/games/companions/{line}/evolve {to}: evolve, once it has the care.
func (h *Handler) gamesEvolveCompanion(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	ctx := r.Context()
	line, ok := httpx.IntParam(chi.URLParam(r, "line"))
	var body struct {
		To int `json:"to"`
	}
	if !ok || httpx.Decode(r, &body) != nil {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	c, err := h.repo.CompanionOf(ctx, u.UserID, line)
	if errors.Is(err, repo.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "Nu ai acest Pokémon.")
		return
	}
	if err != nil {
		httpx.Internal(w, "load companion", err)
		return
	}
	allowed := false
	for _, id := range games.CompanionCanEvolve(c.Species, c.Care) {
		allowed = allowed || id == body.To
	}
	if !allowed {
		httpx.Error(w, http.StatusConflict, "Nu poate evolua încă în această formă.")
		return
	}
	_, err = h.repo.EvolveCompanion(ctx, u.UserID, line, c.Species, body.To)
	if errors.Is(err, repo.ErrNotFound) {
		httpx.Error(w, http.StatusConflict, "A evoluat deja.")
		return
	}
	if err != nil {
		httpx.Internal(w, "evolve companion", err)
		return
	}
	h.answerCompanion(w, r, line)
}

// POST /api/games/companions/{line}/shown {form}: show any form it has reached,
// e.g. keep a Charmander that has grown into a Charizard.
func (h *Handler) gamesShowCompanionForm(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	ctx := r.Context()
	line, ok := httpx.IntParam(chi.URLParam(r, "line"))
	var body struct {
		Form int `json:"form"`
	}
	if !ok || httpx.Decode(r, &body) != nil {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	c, err := h.repo.CompanionOf(ctx, u.UserID, line)
	if errors.Is(err, repo.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "Nu ai acest Pokémon.")
		return
	}
	if err != nil {
		httpx.Internal(w, "load companion", err)
		return
	}
	reached := false
	for _, id := range games.CompanionPath(c.Species) {
		reached = reached || id == body.Form
	}
	if !reached {
		httpx.Error(w, http.StatusConflict, "Nu a ajuns încă la această formă.")
		return
	}
	if err := h.repo.ShowCompanionForm(ctx, u.UserID, line, body.Form); err != nil {
		httpx.Internal(w, "show companion form", err)
		return
	}
	h.answerCompanion(w, r, line)
}
