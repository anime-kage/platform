package repo

import (
	"context"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
)

// ReleasePost is a published release the Discord bot has yet to announce.
type ReleasePost struct {
	ID           int       `db:"id"`
	Title        string    `db:"title"`
	Slug         *string   `db:"slug"`
	TitleID      int       `db:"title_id"`
	IsManga      bool      `db:"is_manga"`
	Episode      *int      `db:"episode"`
	Chapter      *string   `db:"chapter"`
	EpisodeTitle *string   `db:"episode_title"`
	ImageURL     *string   `db:"image_url"`
	BannerURL    *string   `db:"banner_url"`
	Translator   *string   `db:"translator"`
	Verifier     *string   `db:"verifier"`
	PublishedAt  time.Time `db:"published_at"`
}

// PendingReleasePosts lists releases published but not yet announced, oldest
// first. Only the last two days: a release that waited longer (the bot was
// down, the channel was not set) is old news, not an announcement.
func (r *Repo) PendingReleasePosts(ctx context.Context) ([]ReleasePost, error) {
	var out []ReleasePost
	err := pgxscan.Select(ctx, r.pool, &out, `
		SELECT r.id,
		       coalesce(nullif(coalesce(a.title_romanian, m.title_romanian), ''),
		                nullif(coalesce(a.title_english, m.title_english), ''),
		                coalesce(a.title, m.title)) AS title,
		       coalesce(a.slug, m.slug) AS slug,
		       coalesce(a.id, m.id) AS title_id,
		       r.manga_id IS NOT NULL AS is_manga,
		       r.episode_number AS episode,
		       trim(trailing '.' FROM trim(trailing '0' FROM r.chapter_number::text)) AS chapter,
		       nullif(e.title, '') AS episode_title,
		       coalesce(a.image_url, m.image_url) AS image_url,
		       nullif(coalesce(a.banner_url, m.banner_url), '') AS banner_url,
		       up.username AS translator,
		       rv.username AS verifier,
		       r.published_at
		FROM releases r
		LEFT JOIN anime a ON a.id = r.anime_id
		LEFT JOIN manga m ON m.id = r.manga_id
		LEFT JOIN episodes e ON e.anime_id = r.anime_id AND e.episode_number = r.episode_number
		LEFT JOIN users up ON up.id = r.uploader_id
		LEFT JOIN users rv ON rv.id = r.reviewer_id
		WHERE r.state = 'published' AND r.discord_posted_at IS NULL
		  AND r.published_at > now() - interval '2 days'
		  AND (a.id IS NOT NULL OR m.id IS NOT NULL)
		ORDER BY r.published_at
		LIMIT 10`)
	return out, err
}

// ClaimReleasePost marks a release announced before it is posted, so a slow
// post can never be sent twice; false means it was already claimed.
func (r *Repo) ClaimReleasePost(ctx context.Context, id int) (bool, error) {
	tag, err := r.pool.Exec(ctx,
		`UPDATE releases SET discord_posted_at = now() WHERE id = $1 AND discord_posted_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// UnclaimReleasePost hands a release back after a failed post, to retry it.
func (r *Repo) UnclaimReleasePost(ctx context.Context, id int) error {
	_, err := r.pool.Exec(ctx, `UPDATE releases SET discord_posted_at = NULL WHERE id = $1`, id)
	return err
}
