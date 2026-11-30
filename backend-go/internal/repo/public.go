package repo

import (
	"context"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"

	"animekage/backend/internal/model"
)

// PublicSeriesRef is one public series page, for the sitemap.
type PublicSeriesRef struct {
	Slug      string    `db:"slug" json:"slug"`
	UpdatedAt time.Time `db:"updated_at" json:"updatedAt"`
}

// PublicSeriesPages lists the series whose page guests may read.
func (r *Repo) PublicSeriesPages(ctx context.Context) ([]PublicSeriesRef, error) {
	out := []PublicSeriesRef{}
	err := pgxscan.Select(ctx, r.pool, &out, `
		SELECT slug, updated_at FROM anime
		WHERE public_page AND slug IS NOT NULL ORDER BY slug`)
	return out, err
}

// PublicAnimeBySlug is AnimeBySlug restricted to public pages: anything else
// answers ErrNotFound, exactly as if the series did not exist.
func (r *Repo) PublicAnimeBySlug(ctx context.Context, slug string) (*model.Anime, error) {
	var a model.Anime
	err := pgxscan.Get(ctx, r.pool, &a,
		`SELECT `+animeCols("anime", "")+` FROM anime WHERE slug = $1 AND public_page`, slug)
	if pgxscan.NotFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.Normalize()
	return &a, nil
}

// PublicSlugs answers which of the given anime ids have a public page, so a
// public page can link to its other public seasons and to nothing else.
func (r *Repo) PublicSlugs(ctx context.Context, ids []int) (map[int]bool, error) {
	out := map[int]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id FROM anime WHERE id = ANY($1) AND public_page`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
