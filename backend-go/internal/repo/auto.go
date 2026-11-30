package repo

// The automatic episode pipeline's tables (migration 0076): the series it
// watches and the episodes it is working on.

import (
	"context"
	"errors"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
)

// AutoFeed is one automated series.
type AutoFeed struct {
	ID            int        `db:"id" json:"id"`
	AnimeID       int        `db:"anime_id" json:"animeId"`
	AnimeTitle    string     `db:"anime_title" json:"animeTitle"`
	Query         string     `db:"query" json:"query"`
	NextEpisode   int        `db:"next_episode" json:"nextEpisode"`
	EpisodeOffset int        `db:"episode_offset" json:"episodeOffset"`
	UploaderID    int        `db:"uploader_id" json:"uploaderId"`
	UploaderName  string     `db:"uploader_name" json:"uploaderName"`
	Active        bool       `db:"active" json:"active"`
	LastCheckedAt *time.Time `db:"last_checked_at" json:"lastCheckedAt"`
	NextCheckAt   *time.Time `db:"next_check_at" json:"nextCheckAt"`
	LastError     *string    `db:"last_error" json:"lastError"`
	CreatedAt     time.Time  `db:"created_at" json:"createdAt"`
	// the least seeders an upload needs before an episode is taken from it
	MinSeeders int `db:"min_seeders" json:"minSeeders"`
	// for the admin list: the series' cover, the last episode taken, and the
	// next day it is on the programme
	AnimeImage  *string    `db:"anime_image" json:"animeImage"`
	LastEpisode *int       `db:"last_episode" json:"lastEpisode"`
	NextSlot    *time.Time `db:"next_slot" json:"nextSlot"`
	// the season the uploads are labelled with, 0 = not checked
	Season int `db:"season" json:"season"`
	// the audio kept: "jpn", or "eng" for a series whose original audio is English
	AudioLang        string  `db:"audio_lang" json:"audioLang"`
	StreamtapeFolder *string `db:"streamtape_folder" json:"-"`
	AnimeSlug        *string `db:"anime_slug" json:"-"`
	AnimeMalID       *int    `db:"anime_mal_id" json:"-"`
	// the season's episode count from MAL, when known
	AnimeEpisodes *int `db:"anime_episodes" json:"-"`
}

const autoFeedCols = `f.id, f.anime_id, a.title AS anime_title, f.query, f.next_episode, f.episode_offset,
	f.uploader_id, u.username AS uploader_name, f.active, f.last_checked_at, f.next_check_at, f.last_error, f.created_at,
	f.min_seeders, a.image_url AS anime_image,
	(SELECT max(j.episode_number) FROM auto_jobs j WHERE j.feed_id = f.id) AS last_episode,
	(SELECT min(s.scheduled_at) FROM schedule_slots s
	  WHERE s.anime_id = f.anime_id AND s.auto AND s.scheduled_at > now() - interval '12 hours') AS next_slot,
	f.season, f.audio_lang, f.streamtape_folder, a.slug AS anime_slug, a.mal_id AS anime_mal_id, a.episodes AS anime_episodes`
const autoFeedFrom = ` FROM auto_feeds f JOIN anime a ON a.id = f.anime_id JOIN users u ON u.id = f.uploader_id`

// AutoFeeds lists every feed, newest first.
func (r *Repo) AutoFeeds(ctx context.Context) ([]AutoFeed, error) {
	out := []AutoFeed{}
	err := pgxscan.Select(ctx, r.pool, &out, `SELECT `+autoFeedCols+autoFeedFrom+` ORDER BY f.created_at DESC`)
	return out, err
}

// AutoFeedByID loads one feed; ErrNotFound when there is none.
func (r *Repo) AutoFeedByID(ctx context.Context, id int) (*AutoFeed, error) {
	var f AutoFeed
	err := pgxscan.Get(ctx, r.pool, &f, `SELECT `+autoFeedCols+autoFeedFrom+` WHERE f.id = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) || pgxscan.NotFound(err) {
		return nil, ErrNotFound
	}
	return &f, err
}

// AutoFeedInput is what an admin sets on a feed.
type AutoFeedInput struct {
	AnimeID       int
	Query         string
	NextEpisode   int
	EpisodeOffset int
	UploaderID    int
	Active        bool
	MinSeeders    int
	AudioLang     string
	Season        int
}

// CreateAutoFeed adds a feed and answers its id.
func (r *Repo) CreateAutoFeed(ctx context.Context, in AutoFeedInput) (int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `
		INSERT INTO auto_feeds (anime_id, query, next_episode, episode_offset, uploader_id, active,
		                        min_seeders, audio_lang, season)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		in.AnimeID, in.Query, in.NextEpisode, in.EpisodeOffset, in.UploaderID, in.Active,
		in.MinSeeders, in.AudioLang, in.Season).Scan(&id)
	return id, err
}

// UpdateAutoFeed changes a feed's settings; ErrNotFound when there is none.
func (r *Repo) UpdateAutoFeed(ctx context.Context, id int, in AutoFeedInput) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auto_feeds SET anime_id = $2, query = $3, next_episode = $4, episode_offset = $5,
		       uploader_id = $6, active = $7, min_seeders = $8, audio_lang = $9, season = $10, last_error = NULL, next_check_at = NULL,
		       streamtape_folder = CASE WHEN anime_id = $2 THEN streamtape_folder END
		 WHERE id = $1`,
		id, in.AnimeID, in.Query, in.NextEpisode, in.EpisodeOffset, in.UploaderID, in.Active,
		in.MinSeeders, in.AudioLang, in.Season)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAutoFeed removes a feed and its job history. Releases it made stay.
func (r *Repo) DeleteAutoFeed(ctx context.Context, id int) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM auto_feeds WHERE id = $1`, id)
	return err
}

// DueAutoFeeds is the active feeds whose next check has come.
func (r *Repo) DueAutoFeeds(ctx context.Context) ([]AutoFeed, error) {
	out := []AutoFeed{}
	err := pgxscan.Select(ctx, r.pool, &out, `SELECT `+autoFeedCols+autoFeedFrom+`
		 WHERE f.active AND (f.next_check_at IS NULL OR f.next_check_at <= now())
		 ORDER BY f.next_check_at NULLS FIRST`)
	return out, err
}

// FeedChecked records a feed's check, with the error if it failed, and when to
// look next.
func (r *Repo) FeedChecked(ctx context.Context, id int, errMsg *string, next time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE auto_feeds SET last_checked_at = now(), last_error = $2, next_check_at = $3 WHERE id = $1`,
		id, errMsg, next)
	return err
}

// AutoJob is one episode in the pipeline.
type AutoJob struct {
	ID            int       `db:"id" json:"id"`
	FeedID        int       `db:"feed_id" json:"feedId"`
	AnimeID       int       `db:"anime_id" json:"animeId"`
	AnimeTitle    string    `db:"anime_title" json:"animeTitle"`
	EpisodeNumber int       `db:"episode_number" json:"episodeNumber"`
	NyaaTitle     string    `db:"nyaa_title" json:"nyaaTitle"`
	TorrentURL    string    `db:"torrent_url" json:"-"`
	Stage         string    `db:"stage" json:"stage"`
	ReleaseID     *int      `db:"release_id" json:"releaseId"`
	SourceURL     *string   `db:"source_url" json:"sourceUrl"`
	Error         *string   `db:"error" json:"error"`
	Attempts      int       `db:"attempts" json:"attempts"`
	UploaderID    int       `db:"uploader_id" json:"-"`
	CreatedAt     time.Time `db:"created_at" json:"createdAt"`
	UpdatedAt     time.Time `db:"updated_at" json:"updatedAt"`
	// the seeders of the upload it was taken from
	Seeders *int `db:"seeders" json:"seeders"`
	// the feed's, for the upload and the programme
	AnimeSlug        *string `db:"anime_slug" json:"-"`
	StreamtapeFolder *string `db:"streamtape_folder" json:"-"`
	AnimeEpisodes    *int    `db:"anime_episodes" json:"-"`
	AudioLang        string  `db:"audio_lang" json:"-"`
}

const autoJobCols = `j.id, j.feed_id, f.anime_id, a.title AS anime_title, j.episode_number, j.nyaa_title,
	j.torrent_url, j.stage, j.release_id, j.source_url, j.error, j.attempts, f.uploader_id,
	j.created_at, j.updated_at, j.seeders, a.slug AS anime_slug, f.streamtape_folder, a.episodes AS anime_episodes, f.audio_lang`
const autoJobFrom = ` FROM auto_jobs j JOIN auto_feeds f ON f.id = j.feed_id JOIN anime a ON a.id = f.anime_id`

// AutoJobs lists the most recent jobs, newest first.
func (r *Repo) AutoJobs(ctx context.Context, limit int) ([]AutoJob, error) {
	out := []AutoJob{}
	err := pgxscan.Select(ctx, r.pool, &out, `SELECT `+autoJobCols+autoJobFrom+` ORDER BY j.created_at DESC LIMIT $1`, limit)
	return out, err
}

// AutoJobByID loads one job; ErrNotFound when there is none.
func (r *Repo) AutoJobByID(ctx context.Context, id int) (*AutoJob, error) {
	var j AutoJob
	err := pgxscan.Get(ctx, r.pool, &j, `SELECT `+autoJobCols+autoJobFrom+` WHERE j.id = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) || pgxscan.NotFound(err) {
		return nil, ErrNotFound
	}
	return &j, err
}

// AddAutoJob records a newly found episode, once: false when the feed already
// has a job for it.
func (r *Repo) AddAutoJob(ctx context.Context, feedID, episode int, title, torrentURL string, seeders int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO auto_jobs (feed_id, episode_number, nyaa_title, torrent_url, seeders)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (feed_id, episode_number) DO NOTHING`,
		feedID, episode, title, torrentURL, seeders)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// OpenAutoJobs is every job still moving, oldest first: the worker's to-do list.
func (r *Repo) OpenAutoJobs(ctx context.Context) ([]AutoJob, error) {
	out := []AutoJob{}
	err := pgxscan.Select(ctx, r.pool, &out, `SELECT `+autoJobCols+autoJobFrom+`
		 WHERE j.stage NOT IN ('published', 'failed') ORDER BY j.created_at`)
	return out, err
}

// SetAutoJobStage moves a job on, clearing its error and attempts.
func (r *Repo) SetAutoJobStage(ctx context.Context, id int, stage string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE auto_jobs SET stage = $2, error = NULL, attempts = 0, updated_at = now() WHERE id = $1`, id, stage)
	return err
}

// SetAutoJobRelease links the release the job made.
func (r *Repo) SetAutoJobRelease(ctx context.Context, id, releaseID int) error {
	_, err := r.pool.Exec(ctx, `UPDATE auto_jobs SET release_id = $2, updated_at = now() WHERE id = $1`, id, releaseID)
	return err
}

// SetAutoJobSource records the uploaded copy's link.
func (r *Repo) SetAutoJobSource(ctx context.Context, id int, url string) error {
	_, err := r.pool.Exec(ctx, `UPDATE auto_jobs SET source_url = $2, updated_at = now() WHERE id = $1`, id, url)
	return err
}

// AutoJobFailedStep records a failed attempt at the current step, and answers
// how many there have been.
func (r *Repo) AutoJobFailedStep(ctx context.Context, id int, errMsg string) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `
		UPDATE auto_jobs SET attempts = attempts + 1, error = $2, updated_at = now()
		 WHERE id = $1 RETURNING attempts`, id, errMsg).Scan(&n)
	return n, err
}

// FailAutoJob gives up on a job.
func (r *Repo) FailAutoJob(ctx context.Context, id int, errMsg string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE auto_jobs SET stage = 'failed', error = $2, updated_at = now() WHERE id = $1`, id, errMsg)
	return err
}

// RetryAutoJob sends a failed job back to the step it can resume from.
func (r *Repo) RetryAutoJob(ctx context.Context, id int, stage string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auto_jobs SET stage = $2, error = NULL, attempts = 0, updated_at = now()
		 WHERE id = $1 AND stage = 'failed'`, id, stage)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkReleaseAuto flags a release as the pipeline's and leaves it unassigned,
// so every verifier, coordinator and admin may take it.
func (r *Repo) MarkReleaseAuto(ctx context.Context, releaseID int, audioLang string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE releases SET auto = true, assigned_verifier_id = NULL, audio_lang = NULLIF($2, '')
		 WHERE id = $1`, releaseID, audioLang)
	return err
}

// ReleaseHardsub reads a release's burn state and output path.
func (r *Repo) ReleaseHardsub(ctx context.Context, releaseID int) (state, path, errMsg *string, err error) {
	err = r.pool.QueryRow(ctx, `
		SELECT hardsub_state, hardsub_path, hardsub_error FROM releases WHERE id = $1`, releaseID).
		Scan(&state, &path, &errMsg)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

// TryWorkerLock takes a session-level advisory lock on a connection of its own
// and keeps it until release is called: one process in the fleet runs a
// background worker, even while a zero-downtime swap has two backends up at
// once. ok is false when another process holds it.
func (r *Repo) TryWorkerLock(ctx context.Context, key int64) (release func(), ok bool, err error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&ok); err != nil || !ok {
		conn.Release()
		return nil, false, err
	}
	return func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, key)
		conn.Release()
	}, true, nil
}

// RequeueInterruptedAutoJobs sends jobs a stopped process was in the middle of
// back to where they can resume: a download continues where it left off, a
// translation only does the lines still empty.
func (r *Repo) RequeueInterruptedAutoJobs(ctx context.Context) (int64, error) {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auto_jobs SET stage = CASE stage WHEN 'downloading' THEN 'found' ELSE stage END, updated_at = now()
		 WHERE stage = 'downloading'`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// SetFeedFolder remembers the series' folder on Streamtape.
func (r *Repo) SetFeedFolder(ctx context.Context, feedID int, folder string) error {
	_, err := r.pool.Exec(ctx, `UPDATE auto_feeds SET streamtape_folder = $2 WHERE id = $1`, feedID, folder)
	return err
}

// StopAutoFeed switches a feed off: its season is over.
func (r *Repo) StopAutoFeed(ctx context.Context, feedID int) error {
	_, err := r.pool.Exec(ctx, `UPDATE auto_feeds SET active = false WHERE id = $1`, feedID)
	return err
}

// FeedHasJob says whether a feed already took that episode.
func (r *Repo) FeedHasJob(ctx context.Context, feedID, episode int) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM auto_jobs WHERE feed_id = $1 AND episode_number = $2)`,
		feedID, episode).Scan(&ok)
	return ok, err
}

// NewerSeason answers the title of a sequel of the series that is in the
// catalog, "" when there is none: the pipeline takes only a series' newest
// season.
func (r *Repo) NewerSeason(ctx context.Context, animeID int) (string, error) {
	var title string
	err := r.pool.QueryRow(ctx, `
		SELECT s.title FROM anime_relations rel JOIN anime s ON s.id = rel.related_anime_id OR s.mal_id = rel.related_mal_id
		 WHERE rel.anime_id = $1 AND rel.relation = 'SEQUEL' AND s.id <> $1 AND s.type = 'tv'
		 ORDER BY s.year DESC NULLS LAST LIMIT 1`, animeID).Scan(&title)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return title, err
}

// AutoSlot puts an episode on the programme at, the pipeline's own guess. A
// slot a coordinator set by hand is left as it is: false then.
func (r *Repo) AutoSlot(ctx context.Context, animeID, episode int, at time.Time, note *string, by int) (bool, error) {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO schedule_slots (anime_id, episode_number, scheduled_at, note, created_by, auto)
		VALUES ($1, $2, $3, $4, $5, true)
		ON CONFLICT (anime_id, episode_number) DO UPDATE
		   SET scheduled_at = EXCLUDED.scheduled_at, note = EXCLUDED.note, updated_at = now()
		 WHERE schedule_slots.auto
		   AND (schedule_slots.scheduled_at, schedule_slots.note) IS DISTINCT FROM (EXCLUDED.scheduled_at, EXCLUDED.note)`,
		animeID, episode, at, note, by)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ReleaseAudioLang is the audio a release keeps when remuxed and burned: ""
// (Japanese) unless a feed set it.
func (r *Repo) ReleaseAudioLang(ctx context.Context, releaseID int) (string, error) {
	var lang *string
	if err := r.pool.QueryRow(ctx, `SELECT audio_lang FROM releases WHERE id = $1`, releaseID).Scan(&lang); err != nil {
		return "", err
	}
	if lang == nil {
		return "", nil
	}
	return *lang, nil
}

// FeedLastEpisode is the highest episode a feed has taken, 0 when none.
func (r *Repo) FeedLastEpisode(ctx context.Context, feedID int) (int, error) {
	var n int
	err := r.pool.QueryRow(ctx, `SELECT COALESCE(MAX(episode_number), 0) FROM auto_jobs WHERE feed_id = $1`, feedID).Scan(&n)
	return n, err
}

// SetFeedActive pauses or resumes a feed. Resuming looks for episodes at once.
// ErrNotFound when there is no such feed.
func (r *Repo) SetFeedActive(ctx context.Context, id int, active bool) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE auto_feeds SET active = $2, next_check_at = CASE WHEN $2 THEN NULL ELSE next_check_at END
		 WHERE id = $1`, id, active)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
