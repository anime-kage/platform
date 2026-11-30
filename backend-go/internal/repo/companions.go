package repo

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"
)

// CompanionRow is one companion a member owns. See migration 0075.
type CompanionRow struct {
	Line      int        `db:"line"`
	Species   int        `db:"species"`
	Shown     int        `db:"shown"`
	Care      int        `db:"care"`
	FedOn     *time.Time `db:"fed_on"`
	PettedOn  *time.Time `db:"petted_on"`
	Active    bool       `db:"active"`
	HatchedAt time.Time  `db:"hatched_at"`
}

const companionCols = `line, species, shown, care, fed_on, petted_on, active, hatched_at`

// Companions lists a member's companions, the active one first, then by when
// they hatched.
func (r *Repo) Companions(ctx context.Context, userID int) ([]CompanionRow, error) {
	out := []CompanionRow{}
	err := pgxscan.Select(ctx, r.pool, &out, `
		SELECT `+companionCols+` FROM game_companions
		 WHERE user_id = $1 ORDER BY active DESC, hatched_at`, userID)
	return out, err
}

// HatchEgg pays for an egg and hatches the line drawn for it, in one
// transaction. A line the member already has is a duplicate: no new row, and
// refund gold goes back. A member's first companion becomes the active one.
// Answers whether it was a duplicate and the gold left. ErrNotEnoughGold when
// they cannot afford the egg; then nothing changes.
func (r *Repo) HatchEgg(ctx context.Context, userID, line, price, refund int) (bool, int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, 0, err
	}
	defer tx.Rollback(ctx)

	var gold int64
	err = tx.QueryRow(ctx, `
		UPDATE game_profiles SET gold = gold - $2
		 WHERE user_id = $1 AND gold >= $2
		RETURNING gold`, userID, price).Scan(&gold)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, 0, ErrNotEnoughGold
	}
	if err != nil {
		return false, 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO game_ledger (user_id, xp_delta, gold_delta, reason, ref)
		VALUES ($1, 0, $2, 'egg', $3)`, userID, -price, strconv.Itoa(line)); err != nil {
		return false, 0, err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO game_companions (user_id, line, species, shown, active)
		VALUES ($1, $2, $2, $2,
		        NOT EXISTS (SELECT 1 FROM game_companions WHERE user_id = $1))
		ON CONFLICT (user_id, line) DO NOTHING`, userID, line)
	if err != nil {
		return false, 0, err
	}
	dup := tag.RowsAffected() == 0
	if dup && refund > 0 {
		if err := tx.QueryRow(ctx, `
			UPDATE game_profiles SET gold = gold + $2 WHERE user_id = $1
			RETURNING gold`, userID, refund).Scan(&gold); err != nil {
			return false, 0, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO game_ledger (user_id, xp_delta, gold_delta, reason, ref)
			VALUES ($1, 0, $2, 'egg-duplicate', $3)`, userID, refund, strconv.Itoa(line)); err != nil {
			return false, 0, err
		}
	}
	return dup, gold, tx.Commit(ctx)
}

// SetActiveCompanion makes one of a member's companions the one on show.
// ErrNotFound when they do not own that line.
func (r *Repo) SetActiveCompanion(ctx context.Context, userID, line int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Clear first: the unique index allows one active row per member, and it
	// is checked row by row, so setting the new one first would collide.
	if _, err := tx.Exec(ctx, `
		UPDATE game_companions SET active = false
		 WHERE user_id = $1 AND active AND line <> $2`, userID, line); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE game_companions SET active = true WHERE user_id = $1 AND line = $2`, userID, line)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

// ErrAlreadyToday means the daily care action was already done today.
var ErrAlreadyToday = errors.New("already done today")

// CareCompanion records today's feeding or petting ("feed", "pet") of the
// member's active companion: one care point. Each is once a day per member, not
// per companion, so switching the active one cannot be used to care for the
// whole collection. ErrAlreadyToday when the member already did it today (to
// any of them), ErrNotFound when they have no active companion.
//
// Two guards, because two quick clicks run concurrently: NOT EXISTS covers the
// member's other companions, and the row's own date check is re-read under the
// row lock, so the second click cannot count again.
func (r *Repo) CareCompanion(ctx context.Context, userID int, kind string) (*CompanionRow, error) {
	col := "fed_on"
	if kind == "pet" {
		col = "petted_on"
	}
	var c CompanionRow
	err := pgxscan.Get(ctx, r.pool, &c, `
		UPDATE game_companions SET care = care + 1, `+col+` = CURRENT_DATE
		 WHERE user_id = $1 AND active
		   AND (`+col+` IS NULL OR `+col+` < CURRENT_DATE)
		   AND NOT EXISTS (SELECT 1 FROM game_companions g WHERE g.user_id = $1 AND g.`+col+` = CURRENT_DATE)
		RETURNING `+companionCols, userID)
	if errors.Is(err, pgx.ErrNoRows) || pgxscan.NotFound(err) {
		var hasActive bool
		if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM game_companions WHERE user_id = $1 AND active)`,
			userID).Scan(&hasActive); err != nil {
			return nil, err
		}
		if hasActive {
			return nil, ErrAlreadyToday
		}
		return nil, ErrNotFound
	}
	return &c, err
}

// CompanionOf loads one of a member's companions; ErrNotFound when they have
// no such line.
func (r *Repo) CompanionOf(ctx context.Context, userID, line int) (*CompanionRow, error) {
	var c CompanionRow
	err := pgxscan.Get(ctx, r.pool, &c, `
		SELECT `+companionCols+` FROM game_companions WHERE user_id = $1 AND line = $2`, userID, line)
	if errors.Is(err, pgx.ErrNoRows) || pgxscan.NotFound(err) {
		return nil, ErrNotFound
	}
	return &c, err
}

// EvolveCompanion moves a companion from one form to the next and shows the new
// one. from guards a double click: only the first evolution of that form
// counts. The caller has checked the evolution is allowed. ErrNotFound when the
// companion is no longer at from.
func (r *Repo) EvolveCompanion(ctx context.Context, userID, line, from, to int) (*CompanionRow, error) {
	var c CompanionRow
	err := pgxscan.Get(ctx, r.pool, &c, `
		UPDATE game_companions SET species = $4, shown = $4
		 WHERE user_id = $1 AND line = $2 AND species = $3
		RETURNING `+companionCols, userID, line, from, to)
	if errors.Is(err, pgx.ErrNoRows) || pgxscan.NotFound(err) {
		return nil, ErrNotFound
	}
	return &c, err
}

// ShowCompanionForm sets the form a companion is shown as. The caller has
// checked the form is one it has reached.
func (r *Repo) ShowCompanionForm(ctx context.Context, userID, line, form int) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE game_companions SET shown = $3 WHERE user_id = $1 AND line = $2`, userID, line, form)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ShownCompanion is the form a member's active companion is shown as, nil when
// they have none: for the picture beside their name on their profile.
func (r *Repo) ShownCompanion(ctx context.Context, userID int) (*int, error) {
	var id int
	err := r.pool.QueryRow(ctx, `
		SELECT shown FROM game_companions WHERE user_id = $1 AND active`, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}
