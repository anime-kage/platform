package subs

import "strings"

// Choosing the English subtitle track to translate.
//
// A web release often carries several English tracks, and the first is not
// always the dialogue: a Crunchyroll dual-audio rip puts a short "Signs &
// Songs" track first (only the on-screen text, for people watching the English
// dub), then the full one. Taking the first gave an episode 35 lines of signs
// and credits to translate instead of its dialogue (October 2026). So every
// English track is read and:
//
//   - a signs-only track (forced, or titled Signs / Songs / Forced) is never
//     chosen while a full one exists;
//   - plain English is preferred to the hearing-impaired one (SDH / CC), whose
//     "[door slams]" lines do not belong in a translation, unless the plain
//     one is much shorter;
//   - otherwise the track with the most lines wins.

const maxEnglishTracks = 5

type trackCandidate struct {
	index  int
	signs  bool // forced, or titled as signs/songs
	sdh    bool // hearing-impaired: SDH / CC
	events []Event
}

func isEnglish(lang string) bool {
	switch strings.ToLower(lang) {
	case "eng", "en", "english":
		return true
	}
	return false
}

// englishTracks lists the English text tracks, in file order, at most
// maxEnglishTracks.
func englishTracks(streams []probeStream) []trackCandidate {
	var out []trackCandidate
	for _, s := range streams {
		if !textSubCodecs[s.CodecName] || !isEnglish(s.Tags.Language) {
			continue
		}
		t := strings.ToLower(s.Tags.Title)
		out = append(out, trackCandidate{
			index: s.Index,
			signs: s.Disposition.Forced == 1 || strings.Contains(t, "sign") ||
				strings.Contains(t, "song") || strings.Contains(t, "forced"),
			sdh: s.Disposition.HearingImpaired == 1 || strings.Contains(t, "sdh") ||
				strings.Contains(t, "[cc]") || strings.Contains(t, "closed caption"),
		})
		if len(out) == maxEnglishTracks {
			break
		}
	}
	return out
}

// chooseTrack answers the position of the track to translate among cands
// (their events already read), -1 when none has any line.
func chooseTrack(cands []trackCandidate) int {
	pick := func(ok func(trackCandidate) bool) int {
		best := -1
		for i, c := range cands {
			if len(c.events) == 0 || !ok(c) {
				continue
			}
			if best == -1 || len(c.events) > len(cands[best].events) {
				best = i
			}
		}
		return best
	}
	plain := pick(func(c trackCandidate) bool { return !c.signs && !c.sdh })
	full := pick(func(c trackCandidate) bool { return !c.signs })
	switch {
	case plain >= 0 && full >= 0 && len(cands[plain].events)*10 >= len(cands[full].events)*7:
		return plain // plain English, unless SDH has far more lines
	case full >= 0:
		return full
	}
	return pick(func(trackCandidate) bool { return true }) // only signs tracks
}
