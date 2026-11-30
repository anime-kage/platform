package repo

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ErrNotEnoughGold means the member cannot afford what they tried to buy.
var ErrNotEnoughGold = errors.New("not enough gold")

// OwnedItems lists the shop items a member has bought.
func (r *Repo) OwnedItems(ctx context.Context, userID int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT item FROM game_purchases WHERE user_id = $1 ORDER BY bought_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var it string
		if err := rows.Scan(&it); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// BuyItem takes the gold and records the item in one transaction, and answers
// the balance left. ErrExists when the member already owns it, ErrNotEnoughGold
// when they cannot afford it; in both cases nothing changes.
//
// The ownership row goes in first, so a double click's second purchase stops at
// the primary key before any gold moves, and the gold check is the WHERE clause
// of the update, the same guard SpendGold relies on.
func (r *Repo) BuyItem(ctx context.Context, userID int, item string, price int) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		INSERT INTO game_purchases (user_id, item, price) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, item) DO NOTHING`, userID, item, price)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, ErrExists
	}
	var left int64
	err = tx.QueryRow(ctx, `
		UPDATE game_profiles SET gold = gold - $2
		 WHERE user_id = $1 AND gold >= $2
		RETURNING gold`, userID, price).Scan(&left)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotEnoughGold
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO game_ledger (user_id, xp_delta, gold_delta, reason, ref)
		VALUES ($1, 0, $2, 'shop', $3)`, userID, -price, item); err != nil {
		return 0, err
	}
	return left, tx.Commit(ctx)
}
