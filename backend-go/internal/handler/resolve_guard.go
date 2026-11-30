package handler

// Remembering what failed to resolve, so the player's stream lookup stops
// asking a host that is down.
//
// Each episode view resolves its extract sources one after another, ten
// seconds each. With VTBE down for weeks (October 2026) every view spent up
// to half a minute on timeouts, about 300 a day, and each of those was a
// request to VTBE from our address, the traffic we keep low so a host does
// not flag us. Two memories, in process only:
//
//   - a host that failed guardTrip times in a row is skipped for
//     guardOpenFor; after that one lookup is let through as a trial, and a
//     success opens the host to everyone again (a circuit breaker);
//   - one source that failed is skipped for guardSourceFor, because a single
//     dead file on a working host fails the same way on every view.
//
// A restart forgets both, which only costs a few lookups.

import (
	"log/slog"
	"sync"
	"time"
)

const (
	guardTrip      = 3
	guardOpenFor   = time.Hour
	guardSourceFor = 6 * time.Hour
	guardMaxDead   = 5000 // remembered dead sources before expired ones are swept
)

type resolveGuard struct {
	mu    sync.Mutex
	hosts map[string]*hostState
	dead  map[int]time.Time // source id → skip until
}

type hostState struct {
	fails     int
	openUntil time.Time
	trial     bool // a trial lookup is running while the host is held open
}

// allow says whether to try resolving this source now. When it answers true
// for a host on trial, the caller must report the outcome.
func (g *resolveGuard) allow(host string, sourceID int, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if until, ok := g.dead[sourceID]; ok && now.Before(until) {
		return false
	}
	st := g.hosts[host]
	if st == nil || st.fails < guardTrip {
		return true
	}
	if now.Before(st.openUntil) || st.trial {
		return false
	}
	st.trial = true // held long enough: one lookup goes through
	return true
}

// report records how a lookup went.
func (g *resolveGuard) report(host string, sourceID int, ok bool, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.hosts == nil {
		g.hosts = map[string]*hostState{}
		g.dead = map[int]time.Time{}
	}
	if ok {
		if st := g.hosts[host]; st != nil && st.fails >= guardTrip {
			slog.Info("stream host answers again", "host", host)
		}
		delete(g.hosts, host)
		delete(g.dead, sourceID)
		return
	}
	g.dead[sourceID] = now.Add(guardSourceFor)
	if len(g.dead) > guardMaxDead {
		for id, until := range g.dead {
			if now.After(until) {
				delete(g.dead, id)
			}
		}
	}
	st := g.hosts[host]
	if st == nil {
		st = &hostState{}
		g.hosts[host] = st
	}
	st.fails++
	st.trial = false
	if st.fails >= guardTrip {
		if now.After(st.openUntil) && st.fails == guardTrip {
			slog.Warn("stream host failing, skipped for a while", "host", host, "for", guardOpenFor)
		}
		st.openUntil = now.Add(guardOpenFor)
	}
}

// abandon frees a trial whose lookup ended without an answer (the viewer left),
// so the next view can try the host instead of it waiting forever.
func (g *resolveGuard) abandon(host string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if st := g.hosts[host]; st != nil {
		st.trial = false
	}
}
