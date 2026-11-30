package repo

// Anime-Kage Wrapped: one member's year on the site.
//
// Only what happened ON the site counts. Watching is episode_views (a member
// opening an episode here, once per episode), never the watchlist: imports and
// hand edits move list progress by hundreds of episodes at a time, and a MAL
// import of Naruto must not make Naruto someone's "most watched" of the year.
// watch_history is out for the same reason: it logs list-progress edits.
//
// And not every view: opening an episode is not watching it. A quarter of all
// views were followed by the next within five minutes (checking sources,
// clicking through a series), and one member reached third place mostly that
// way. A view counts when the member stayed (wrappedKept).

import (
	"context"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
)

// Typical lengths for the hours estimate, used when our own player did not
// report a position. Most sources are third-party embeds that report nothing.
const (
	wrappedEpisodeMinutes = 24
	wrappedMovieMinutes   = 95
)

// wrappedKept selects the views that count as watched, as a CTE named "kept"
// over episode_views from fromArg (up to toArg, if given), for one member
// (userArg) or for everyone (userArg ""). A view is kept when:
//   - the page reported at least 5 minutes in view (seconds_on_page, recorded
//     from November 2026), or our player reached 5 minutes; or, for older
//     views with no page time,
//   - the member opened nothing else for 10 minutes after it (or never did:
//     the last episode of a sitting).
//
// The gap is measured over all of the member's views, so it is computed before
// anything is dropped.
func wrappedKept(userArg, fromArg, toArg string) string {
	who := ""
	if userArg != "" {
		who = "AND ev.user_id = " + userArg
	}
	if toArg != "" {
		who += " AND ev.created_at < " + toArg
	}
	return `kept AS (
		SELECT user_id, episode_id, anime_id, created_at, seconds_on_page, position_s
		FROM (
			SELECT ev.user_id, ev.episode_id, ev.anime_id, ev.created_at, ev.seconds_on_page, pp.position_s,
			       lead(ev.created_at) OVER (PARTITION BY ev.user_id ORDER BY ev.created_at) - ev.created_at AS gap
			FROM episode_views ev
			LEFT JOIN playback_positions pp ON pp.user_id = ev.user_id AND pp.episode_id = ev.episode_id
			WHERE ev.created_at >= ` + fromArg + ` ` + who + `) v
		WHERE coalesce(position_s, 0) >= 300
		   OR seconds_on_page >= 300
		   OR (seconds_on_page = 0 AND (gap IS NULL OR gap >= interval '10 minutes')))`
}

// wrappedWatchSQL totals a member's kept views: episodes, series, estimated
// seconds and the part our player measured. $1 user, $2 from, $3/$4 the
// typical film/episode minutes, and toArg (e.g. "$5") an optional end.
func wrappedWatchSQL(toArg string) string {
	return `
		WITH ` + wrappedKept("$1", "$2", toArg) + `, v AS (
			SELECT ev.episode_id, ev.anime_id,
			       CASE WHEN ev.position_s > 60
			            THEN least(ev.position_s, coalesce(pp.duration_s, ev.position_s))
			            WHEN ev.seconds_on_page > 60
			            THEN least(ev.seconds_on_page, coalesce(e.duration, CASE WHEN a.type = 'movie' THEN $3::int ELSE $4::int END) * 60) END AS measured,
			       coalesce(e.duration, CASE WHEN a.type = 'movie' THEN $3::int ELSE $4::int END) * 60 AS typical
			FROM kept ev
			JOIN episodes e ON e.id = ev.episode_id
			JOIN anime a ON a.id = ev.anime_id
			LEFT JOIN playback_positions pp ON pp.user_id = ev.user_id AND pp.episode_id = ev.episode_id)
		SELECT count(*)::int AS episodes, count(DISTINCT anime_id)::int AS series,
		       coalesce(sum(coalesce(measured, typical)), 0)::float8 AS seconds,
		       coalesce(sum(measured), 0)::float8 AS measured
		FROM v`
}

type WrappedSeries struct {
	ID       int     `db:"id" json:"id"`
	Title    string  `db:"title" json:"title"`
	Slug     *string `db:"slug" json:"slug,omitempty"`
	ImageURL *string `db:"image_url" json:"imageUrl,omitempty"`
	Episodes int     `db:"episodes" json:"episodes"`
}

type WrappedCount struct {
	Name  string `db:"name" json:"name"`
	Count int    `db:"count" json:"count"`
}

// WrappedTotals is a year in four numbers, under the same rules as Wrapped.
type WrappedTotals struct {
	Year     int     `json:"year"`
	Episodes int     `json:"episodes"`
	Series   int     `json:"series"`
	Hours    float64 `json:"hours"`
	Chapters int     `json:"chapters"`
}

type WrappedFirst struct {
	Title   string    `db:"title" json:"title"`
	Slug    *string   `db:"slug" json:"slug,omitempty"`
	Episode int       `db:"episode" json:"episode"`
	At      time.Time `db:"at" json:"at"`
}

type Wrapped struct {
	Year        int       `json:"year"`
	Since       time.Time `json:"since"` // the first day there is watch data for
	MemberSince time.Time `json:"memberSince"`

	Episodes     int     `json:"episodes"`
	Series       int     `json:"series"`
	Hours        float64 `json:"hours"`        // approximate, see WrappedFor
	MeasuredPart float64 `json:"measuredPart"` // share of the hours our player measured

	TopSeries []WrappedSeries `json:"topSeries"`
	TopGenres []WrappedCount  `json:"topGenres"`

	BusiestMonth *WrappedCount `json:"busiestMonth,omitempty"` // name "2026-11"
	BusiestDay   *WrappedCount `json:"busiestDay,omitempty"`   // name "2026-11-14"
	PeakHour     *int          `json:"peakHour,omitempty"`     // 0-23, Bucharest time
	FavWeekday   *int          `json:"favWeekday,omitempty"`   // 1 Monday .. 7 Sunday
	First        *WrappedFirst `json:"first,omitempty"`

	// TopPercent is where the member's episode count sits among everyone who
	// watched anything this year: 5 means the top 5%. Nil with no episodes.
	TopPercent *int `json:"topPercent,omitempty"`
	Watchers   int  `json:"watchers"`

	Comments int `json:"comments"`
	Reviews  int `json:"reviews"`
	Chat     int `json:"chat"`
	Forum    int `json:"forum"`

	// Manga: a chapter counts as read from one minute on its page. Recorded
	// from November 2026 (chapter_views).
	Chapters    int             `json:"chapters"`
	MangaSeries int             `json:"mangaSeries"`
	TopManga    []WrappedSeries `json:"topManga"`

	// The same totals for the year before, for the comparison slide. Nil when
	// that year has nothing (the first Wrapped, and new members).
	Previous *WrappedTotals `json:"previous,omitempty"`

	Badges      int `json:"badges"`
	Pokemon     int `json:"pokemon"`
	GamesPlayed int `json:"gamesPlayed"`

	// Staff work, zero for members.
	Translated int `json:"translated"`
	Verified   int `json:"verified"`
	Published  int `json:"published"`
}

// WrappedFor gathers userID's stats from `from` (inclusive) to now.
//
// Hours: an episode played in our own player counts the position it reached
// (capped at its length); anything else counts a typical length, the episode's
// own duration when known, else 24 minutes, or 95 for a film. That makes the
// total an estimate, and the page says so.
func (r *Repo) WrappedFor(ctx context.Context, userID int, from time.Time) (*Wrapped, error) {
	w := &Wrapped{Year: from.Year(), TopSeries: []WrappedSeries{}, TopGenres: []WrappedCount{}, TopManga: []WrappedSeries{}}
	q := func(dst any, sql string, args ...any) error { return pgxscan.Get(ctx, r.pool, dst, sql, args...) }
	tz := `'Europe/Bucharest'`

	// plain scans: scany reads a time.Time destination as a struct
	if err := r.pool.QueryRow(ctx, `SELECT created_at FROM users WHERE id = $1`, userID).Scan(&w.MemberSince); err != nil {
		return nil, err
	}
	if err := r.pool.QueryRow(ctx,
		`SELECT greatest($1::timestamptz, coalesce(min(created_at), $1::timestamptz)) FROM episode_views`,
		from).Scan(&w.Since); err != nil {
		return nil, err
	}

	var watch struct {
		Episodes int     `db:"episodes"`
		Series   int     `db:"series"`
		Seconds  float64 `db:"seconds"`
		Measured float64 `db:"measured"`
	}
	// Hours: what our player measured, else the page's time in view capped at
	// the episode's length (a page can sit open while nobody watches), else a
	// typical length.
	if err := q(&watch, wrappedWatchSQL(""), userID, from, wrappedMovieMinutes, wrappedEpisodeMinutes); err != nil {
		return nil, err
	}
	w.Episodes, w.Series = watch.Episodes, watch.Series
	w.Hours = float64(int(watch.Seconds/360+0.5)) / 10 // one decimal
	if watch.Seconds > 0 {
		w.MeasuredPart = watch.Measured / watch.Seconds
	}

	if err := pgxscan.Select(ctx, r.pool, &w.TopSeries, `
		WITH `+wrappedKept("$1", "$2", "")+`
		SELECT a.id, coalesce(nullif(a.title_romanian, ''), nullif(a.title_english, ''), a.title) AS title,
		       a.slug, a.image_url, count(*)::int AS episodes
		FROM kept ev JOIN anime a ON a.id = ev.anime_id
		GROUP BY a.id ORDER BY episodes DESC, max(ev.created_at) DESC LIMIT 5`, userID, from); err != nil {
		return nil, err
	}
	if err := pgxscan.Select(ctx, r.pool, &w.TopGenres, `
		WITH `+wrappedKept("$1", "$2", "")+`
		SELECT g AS name, count(*)::int AS count
		FROM kept ev JOIN anime a ON a.id = ev.anime_id, unnest(a.genres) g
		GROUP BY g ORDER BY count DESC, g LIMIT 5`, userID, from); err != nil {
		return nil, err
	}

	// the rhythm of the year, in the members' own time zone
	one := func(dst **WrappedCount, sql string) error {
		var rows []WrappedCount
		if err := pgxscan.Select(ctx, r.pool, &rows, sql, userID, from); err != nil {
			return err
		}
		if len(rows) > 0 {
			*dst = &rows[0]
		}
		return nil
	}
	if err := one(&w.BusiestMonth, `
		WITH `+wrappedKept("$1", "$2", "")+`
		SELECT to_char(created_at AT TIME ZONE `+tz+`, 'YYYY-MM') AS name, count(*)::int AS count
		FROM kept
		GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 1`); err != nil {
		return nil, err
	}
	if err := one(&w.BusiestDay, `
		WITH `+wrappedKept("$1", "$2", "")+`
		SELECT to_char(created_at AT TIME ZONE `+tz+`, 'YYYY-MM-DD') AS name, count(*)::int AS count
		FROM kept
		GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 1`); err != nil {
		return nil, err
	}
	var hourDay []struct {
		Hour int `db:"hour"`
		Dow  int `db:"dow"`
	}
	if err := pgxscan.Select(ctx, r.pool, &hourDay, `
		WITH `+wrappedKept("$1", "$2", "")+`
		SELECT (SELECT extract(hour FROM created_at AT TIME ZONE `+tz+`)::int
		          FROM kept GROUP BY 1 ORDER BY count(*) DESC, 1 LIMIT 1) AS hour,
		       (SELECT extract(isodow FROM created_at AT TIME ZONE `+tz+`)::int
		          FROM kept GROUP BY 1 ORDER BY count(*) DESC, 1 LIMIT 1) AS dow
		WHERE EXISTS (SELECT 1 FROM kept)`, userID, from); err != nil {
		return nil, err
	}
	if len(hourDay) > 0 {
		w.PeakHour, w.FavWeekday = &hourDay[0].Hour, &hourDay[0].Dow
	}
	var first []WrappedFirst
	if err := pgxscan.Select(ctx, r.pool, &first, `
		WITH `+wrappedKept("$1", "$2", "")+`
		SELECT coalesce(nullif(a.title_romanian, ''), nullif(a.title_english, ''), a.title) AS title,
		       a.slug, e.episode_number AS episode, ev.created_at AS at
		FROM kept ev JOIN episodes e ON e.id = ev.episode_id JOIN anime a ON a.id = ev.anime_id
		ORDER BY ev.created_at LIMIT 1`, userID, from); err != nil {
		return nil, err
	}
	if len(first) > 0 {
		w.First = &first[0]
	}

	// standing among everyone who watched anything this year
	if w.Episodes > 0 {
		var rank struct {
			Ahead    int `db:"ahead"`
			Watchers int `db:"watchers"`
		}
		if err := q(&rank, `
			WITH `+wrappedKept("", "$1", "")+`,
			     c AS (SELECT user_id, count(*) AS n FROM kept GROUP BY user_id)
			SELECT (SELECT count(*) FROM c WHERE n > $2)::int AS ahead, (SELECT count(*) FROM c)::int AS watchers`,
			from, w.Episodes); err != nil {
			return nil, err
		}
		w.Watchers = rank.Watchers
		if rank.Watchers > 0 {
			p := (rank.Ahead+1)*100/rank.Watchers + 1
			if (rank.Ahead+1)*100%rank.Watchers == 0 {
				p--
			}
			if p < 1 {
				p = 1
			}
			w.TopPercent = &p
		}
	}

	var counts struct {
		Comments    int `db:"comments"`
		Reviews     int `db:"reviews"`
		Chat        int `db:"chat"`
		Forum       int `db:"forum"`
		Badges      int `db:"badges"`
		Pokemon     int `db:"pokemon"`
		GamesPlayed int `db:"games_played"`
		Translated  int `db:"translated"`
		Verified    int `db:"verified"`
		Published   int `db:"published"`
	}
	if err := q(&counts, `
		SELECT
		  (SELECT count(*) FROM comments WHERE user_id = $1 AND created_at >= $2 AND NOT is_deleted)::int AS comments,
		  ((SELECT count(*) FROM watchlist WHERE user_id = $1 AND updated_at >= $2 AND coalesce(notes, '') <> '' AND NOT from_import)
		 + (SELECT count(*) FROM readlist WHERE user_id = $1 AND updated_at >= $2 AND coalesce(notes, '') <> '' AND NOT from_import))::int AS reviews,
		  (SELECT count(*) FROM chat_messages WHERE user_id = $1 AND created_at >= $2 AND deleted_at IS NULL)::int AS chat,
		  ((SELECT count(*) FROM forum_threads WHERE user_id = $1 AND created_at >= $2)
		 + (SELECT count(*) FROM forum_replies WHERE user_id = $1 AND created_at >= $2))::int AS forum,
		  (SELECT count(*) FROM game_badges WHERE user_id = $1 AND earned_at >= $2)::int AS badges,
		  (SELECT count(*) FROM game_companions WHERE user_id = $1 AND hatched_at >= $2)::int AS pokemon,
		  (SELECT count(*) FROM game_attempts WHERE user_id = $1 AND updated_at >= $2)::int AS games_played,
		  (SELECT count(*) FROM releases WHERE uploader_id = $1 AND state = 'published' AND updated_at >= $2)::int AS translated,
		  (SELECT count(*) FROM releases WHERE reviewer_id = $1 AND state = 'published' AND updated_at >= $2)::int AS verified,
		  (SELECT count(*) FROM releases WHERE published_by = $1 AND state = 'published' AND updated_at >= $2)::int AS published`,
		userID, from); err != nil {
		return nil, err
	}
	w.Comments, w.Reviews, w.Chat, w.Forum = counts.Comments, counts.Reviews, counts.Chat, counts.Forum
	w.Badges, w.Pokemon, w.GamesPlayed = counts.Badges, counts.Pokemon, counts.GamesPlayed
	w.Translated, w.Verified, w.Published = counts.Translated, counts.Verified, counts.Published

	// manga: chapters with at least a minute on the page
	var manga struct {
		Chapters int `db:"chapters"`
		Series   int `db:"series"`
	}
	if err := q(&manga, `
		SELECT count(*)::int AS chapters, count(DISTINCT manga_id)::int AS series
		FROM chapter_views WHERE user_id = $1 AND created_at >= $2 AND seconds_on_page >= 60`,
		userID, from); err != nil {
		return nil, err
	}
	w.Chapters, w.MangaSeries = manga.Chapters, manga.Series
	if err := pgxscan.Select(ctx, r.pool, &w.TopManga, `
		SELECT m.id, coalesce(nullif(m.title_romanian, ''), nullif(m.title_english, ''), m.title) AS title,
		       m.slug, m.image_url, count(*)::int AS episodes
		FROM chapter_views cv JOIN manga m ON m.id = cv.manga_id
		WHERE cv.user_id = $1 AND cv.created_at >= $2 AND cv.seconds_on_page >= 60
		GROUP BY m.id ORDER BY episodes DESC, max(cv.created_at) DESC LIMIT 3`, userID, from); err != nil {
		return nil, err
	}
	return w, nil
}

// WrappedTotals counts one member's [from, to) under the same rules as
// WrappedFor, for the "this year against last year" slide. Views are never
// deleted, so a past year can always be recounted, and with today's rules,
// which keeps the comparison fair.
func (r *Repo) WrappedTotals(ctx context.Context, userID int, from, to time.Time) (*WrappedTotals, error) {
	t := &WrappedTotals{Year: from.Year()}
	var watch struct {
		Episodes int     `db:"episodes"`
		Series   int     `db:"series"`
		Seconds  float64 `db:"seconds"`
		Measured float64 `db:"measured"`
	}
	if err := pgxscan.Get(ctx, r.pool, &watch, wrappedWatchSQL("$5"),
		userID, from, wrappedMovieMinutes, wrappedEpisodeMinutes, to); err != nil {
		return nil, err
	}
	t.Episodes, t.Series = watch.Episodes, watch.Series
	t.Hours = float64(int(watch.Seconds/360+0.5)) / 10
	if err := r.pool.QueryRow(ctx, `
		SELECT count(*)::int FROM chapter_views
		WHERE user_id = $1 AND created_at >= $2 AND created_at < $3 AND seconds_on_page >= 60`,
		userID, from, to).Scan(&t.Chapters); err != nil {
		return nil, err
	}
	return t, nil
}
