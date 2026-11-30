package handler

// Who else has a release open in the editor, and on which line.
//
// Several verifiers can open the same episode, and without this they cannot
// see each other: two people fix the same line, or one overwrites the other's
// correction with the text they loaded a minute ago. Every open editor sends a
// heartbeat (POST /api/releases/{id}/presence) every few seconds with the line
// it is on; the answer is everyone else there, and the lines they saved since
// the last heartbeat, so the page shows their cursors and picks up their edits.
//
// Held in memory only: presence is seconds old by nature and worth nothing
// after a restart. During a rollout two copies run for a few seconds and each
// sees half the room; the next heartbeats land on the survivor.

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"animekage/backend/internal/httpx"
	"animekage/backend/internal/middleware"
)

const (
	presenceTTL     = 12 * time.Second // gone after this long without a heartbeat
	presenceChanges = 200              // recent line saves kept per release
)

type presenceHub struct {
	mu    sync.Mutex
	rooms map[int]*presenceRoom // release id
}

type presenceRoom struct {
	people  map[int]*presenceEntry // user id
	seq     int64                  // last change number
	changes []lineChange           // the newest presenceChanges, oldest first
}

type presenceEntry struct {
	UserID    int     `json:"userId"`
	Username  string  `json:"username"`
	AvatarURL *string `json:"avatarUrl,omitempty"`
	Idx       *int    `json:"idx"`     // the line they are on, nil for none
	Editing   bool    `json:"editing"` // typing in it
	seen      time.Time
}

// lineChange is one saved line: its new text and/or timing, or Reload when
// many lines changed at once (a shift, an added line) and the page should
// fetch them all again.
type lineChange struct {
	Seq     int64   `json:"seq"`
	Idx     int     `json:"idx"`
	RoText  *string `json:"roText,omitempty"`
	StartMs *int    `json:"startMs,omitempty"`
	EndMs   *int    `json:"endMs,omitempty"`
	Reload  bool    `json:"reload,omitempty"`
	By      int     `json:"by"`
	ByName  string  `json:"byName"`
}

func (p *presenceHub) room(releaseID int) *presenceRoom {
	if p.rooms == nil {
		p.rooms = map[int]*presenceRoom{}
	}
	rm := p.rooms[releaseID]
	if rm == nil {
		rm = &presenceRoom{people: map[int]*presenceEntry{}}
		p.rooms[releaseID] = rm
	}
	return rm
}

// note records a saved line so the others' next heartbeat carries it.
func (p *presenceHub) note(releaseID int, c lineChange) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rm := p.room(releaseID)
	rm.seq++
	c.Seq = rm.seq
	rm.changes = append(rm.changes, c)
	if len(rm.changes) > presenceChanges {
		rm.changes = rm.changes[len(rm.changes)-presenceChanges:]
	}
}

// beat records a heartbeat and answers the others in the room, the changes
// after since made by someone else, and the latest change number. since is -1
// on a page's first beat (it just loaded every line, so it takes no changes,
// only the number to count from). A since older than what is kept answers
// reload: the page fetches everything.
func (p *presenceHub) beat(releaseID int, me presenceEntry, since int64, now time.Time) (others []presenceEntry, changes []lineChange, seq int64, reload bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	rm := p.room(releaseID)
	me.seen = now
	rm.people[me.UserID] = &me
	for id, e := range rm.people {
		if now.Sub(e.seen) > presenceTTL {
			delete(rm.people, id)
			continue
		}
		if id != me.UserID {
			others = append(others, *e)
		}
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Username < others[j].Username })
	if since >= 0 && since < rm.seq {
		if len(rm.changes) > 0 && rm.changes[0].Seq > since+1 {
			reload = true // the changes in between were dropped
		}
		for _, c := range rm.changes {
			if c.Seq > since && c.By != me.UserID {
				changes = append(changes, c)
			}
		}
	}
	return others, changes, rm.seq, reload
}

// leave drops a user from a room at once (the page closed).
func (p *presenceHub) leave(releaseID, userID int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if rm := p.rooms[releaseID]; rm != nil {
		delete(rm.people, userID)
	}
}

// sweep forgets rooms nobody has beaten in for a while.
func (p *presenceHub) sweep(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, rm := range p.rooms {
		alive := false
		for _, e := range rm.people {
			if now.Sub(e.seen) <= presenceTTL {
				alive = true
				break
			}
		}
		if !alive && (len(rm.changes) == 0 || len(rm.people) == 0) {
			delete(p.rooms, id)
		}
	}
}

// StartPresenceSweeper clears empty rooms every few minutes.
func (h *Handler) StartPresenceSweeper(ctx context.Context) {
	go func() {
		t := time.NewTicker(5 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				h.presence.sweep(now)
			}
		}
	}()
}

// noteLine records a saved line on behalf of the request's user.
func (h *Handler) noteLine(r *http.Request, releaseID int, c lineChange) {
	u := middleware.UserFrom(r)
	c.By, c.ByName = u.UserID, u.Username
	h.presence.note(releaseID, c)
}

// POST /api/releases/{id}/presence {idx, editing, since}
func (h *Handler) releasePresence(w http.ResponseWriter, r *http.Request) {
	rel := h.loadRelease(w, r)
	if rel == nil {
		return
	}
	var body struct {
		Idx     *int  `json:"idx"`
		Editing bool  `json:"editing"`
		Since   int64 `json:"since"`
	}
	if httpx.Decode(r, &body) != nil {
		httpx.Error(w, http.StatusBadRequest, "Cerere invalidă")
		return
	}
	u := middleware.UserFrom(r)
	me := presenceEntry{UserID: u.UserID, Username: u.Username, Idx: body.Idx, Editing: body.Editing && body.Idx != nil}
	if usr, err := h.repo.UserByID(r.Context(), u.UserID); err == nil {
		me.Username, me.AvatarURL = usr.Username, usr.AvatarURL
	}
	others, changes, seq, reload := h.presence.beat(rel.ID, me, body.Since, time.Now())
	if others == nil {
		others = []presenceEntry{}
	}
	if changes == nil {
		changes = []lineChange{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": map[string]any{
		"people": others, "changes": changes, "seq": seq, "reload": reload,
	}})
}

// DELETE /api/releases/{id}/presence: the page closed.
func (h *Handler) leavePresence(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.IntParam(chi.URLParam(r, "id"))
	if ok {
		h.presence.leave(id, middleware.UserFrom(r).UserID)
	}
	w.WriteHeader(http.StatusNoContent)
}
