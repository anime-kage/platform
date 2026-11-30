package repo

import (
	"context"
	"fmt"

	"github.com/georgysavva/scany/v2/pgxscan"

	"animekage/backend/internal/games"
)

// HiloCard is one side of the pair. Score is only ever filled for the card the
// player can already see: the right-hand score is the answer.
type HiloCard struct {
	AnimeID  int      `db:"id"    json:"animeId"`
	Title    string   `db:"title" json:"title"`
	TitleEng *string  `db:"title_english"  json:"titleEnglish,omitempty"`
	TitleRo  *string  `db:"title_romanian" json:"titleRomanian,omitempty"`
	Image    *string  `db:"image_url" json:"image,omitempty"`
	Score    *float64 `db:"score"     json:"score,omitempty"`
}

// HiloState is a player's run as the browser needs it.
type HiloState struct {
	Left       *HiloCard `json:"left"`
	Right      *HiloCard `json:"right"`
	Streak     int       `json:"streak"`
	Best       int       `json:"best"`
	EarnedGold int       `json:"earnedGold"`
	EarnedXP   int       `json:"earnedXp"`
	GoldCap    int       `json:"goldCap"`
	XPCap      int       `json:"xpCap"`
}

type hiloRow struct {
	LeftID     *int `db:"left_id"`
	RightID    *int `db:"right_id"`
	Streak     int  `db:"streak"`
	Best       int  `db:"best"`
	EarnedGold int  `db:"earned_gold"`
	EarnedXP   int  `db:"earned_xp"`
	SameDay    bool `db:"same_day"`
}

// hiloLoad reads the run, rolling the day over when it has changed. The reset
// happens on read rather than by a scheduled job so a player who has not
// touched the game in a week still starts today at zero.
func (r *Repo) hiloLoad(ctx context.Context, userID int) (*hiloRow, error) {
	var row hiloRow
	err := pgxscan.Get(ctx, r.pool, &row, `
		INSERT INTO game_hilo (user_id) VALUES ($1)
		ON CONFLICT (user_id) DO UPDATE
		   SET earned_gold = CASE WHEN game_hilo.play_day = CURRENT_DATE
		                          THEN game_hilo.earned_gold ELSE 0 END,
		       earned_xp   = CASE WHEN game_hilo.play_day = CURRENT_DATE
		                          THEN game_hilo.earned_xp   ELSE 0 END,
		       play_day    = CURRENT_DATE
		RETURNING left_id, right_id, streak, best, earned_gold, earned_xp,
		          (play_day = CURRENT_DATE) AS same_day`, userID)
	return &row, err
}

// hiloDeal picks a fresh opponent for the left card.
//
// A tie is excluded rather than handled: "which scored higher" has no answer
// when both scored the same, and a question with no right answer is worse than
// one that is hard. The pool is the whole catalog (every series with a score and
// a poster). It used to be the 700 best-rated, the slice the daily rounds use,
// but that pool only held scores from 7.5 to 9.15: the same series kept coming
// back and every pair was two good shows a few tenths apart (October 2026).
func (r *Repo) hiloDeal(ctx context.Context, exclude int, leftScore *float64) (*HiloCard, error) {
	var c HiloCard
	err := pgxscan.Get(ctx, r.pool, &c, `
		SELECT id, title, title_english, title_romanian, image_url, score
		  FROM anime
		 WHERE score IS NOT NULL AND image_url IS NOT NULL
		   AND id <> $1
		   AND ($2::numeric IS NULL OR score <> $2::numeric)
		 ORDER BY random() LIMIT 1`, exclude, leftScore)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *Repo) hiloCard(ctx context.Context, id int) (*HiloCard, error) {
	var c HiloCard
	err := pgxscan.Get(ctx, r.pool, &c, `
		SELECT id, title, title_english, title_romanian, image_url, score
		  FROM anime WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// HiloRound returns the pair on screen, dealing a new one when the run is
// fresh. The right-hand score is stripped: it is the answer.
func (r *Repo) HiloRound(ctx context.Context, userID int) (*HiloState, error) {
	row, err := r.hiloLoad(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load hilo: %w", err)
	}
	var left, right *HiloCard
	if row.LeftID != nil && row.RightID != nil {
		if left, err = r.hiloCard(ctx, *row.LeftID); err != nil {
			return nil, err
		}
		if right, err = r.hiloCard(ctx, *row.RightID); err != nil {
			return nil, err
		}
	} else {
		if left, err = r.hiloDeal(ctx, 0, nil); err != nil {
			return nil, err
		}
		if right, err = r.hiloDeal(ctx, left.AnimeID, left.Score); err != nil {
			return nil, err
		}
		if _, err := r.pool.Exec(ctx,
			`UPDATE game_hilo SET left_id=$2, right_id=$3, updated_at=now() WHERE user_id=$1`,
			userID, left.AnimeID, right.AnimeID); err != nil {
			return nil, err
		}
	}
	hidden := *right
	hidden.Score = nil
	return &HiloState{
		Left: left, Right: &hidden,
		Streak: row.Streak, Best: row.Best,
		EarnedGold: row.EarnedGold, EarnedXP: row.EarnedXP,
		GoldCap: games.HiloDailyGoldCap, XPCap: games.HiloDailyXPCap,
	}, nil
}

// HiloResult is what one answer produced.
type HiloResult struct {
	Correct    bool       `json:"correct"`
	RightScore float64    `json:"rightScore"`
	Streak     int        `json:"streak"`
	Best       int        `json:"best"`
	AwardXP    int        `json:"awardXp"`
	AwardGold  int        `json:"awardGold"`
	Next       *HiloState `json:"next"`
}

// HiloAnswer scores one guess and deals the next pair.
//
// The comparison is made against the stored pair, never against anything the
// client sent: the browser is told which two series are on screen but never the
// right-hand score, so it cannot know the answer and cannot report a different
// pair than the one it was given.
func (r *Repo) HiloAnswer(ctx context.Context, userID int, higher bool) (*HiloResult, error) {
	row, err := r.hiloLoad(ctx, userID)
	if err != nil {
		return nil, err
	}
	if row.LeftID == nil || row.RightID == nil {
		return nil, ErrNotFound
	}
	left, err := r.hiloCard(ctx, *row.LeftID)
	if err != nil {
		return nil, err
	}
	right, err := r.hiloCard(ctx, *row.RightID)
	if err != nil {
		return nil, err
	}
	if left.Score == nil || right.Score == nil {
		return nil, ErrNotFound
	}

	correct := (*right.Score > *left.Score) == higher
	streak, best := 0, row.Best
	xp, gold := 0, 0
	if correct {
		streak = row.Streak + 1
		if streak > best {
			best = streak
		}
		xp, gold = games.HiloAward(row.EarnedGold, row.EarnedXP)
	}

	// A correct answer promotes the revealed card to the left, which is what
	// makes it a run rather than a series of unrelated questions. A wrong one
	// starts fresh.
	var nextLeft *HiloCard
	if correct {
		nextLeft = right
	} else if nextLeft, err = r.hiloDeal(ctx, 0, nil); err != nil {
		return nil, err
	}
	nextRight, err := r.hiloDeal(ctx, nextLeft.AnimeID, nextLeft.Score)
	if err != nil {
		return nil, err
	}

	if _, err := r.pool.Exec(ctx, `
		UPDATE game_hilo
		   SET left_id=$2, right_id=$3, streak=$4, best=$5,
		       earned_gold = earned_gold + $6, earned_xp = earned_xp + $7,
		       updated_at = now()
		 WHERE user_id=$1`,
		userID, nextLeft.AnimeID, nextRight.AnimeID, streak, best, gold, xp); err != nil {
		return nil, err
	}
	if xp > 0 || gold > 0 {
		if err := r.AwardXPGold(ctx, userID, xp, gold, "hilo_round", ""); err != nil {
			return nil, fmt.Errorf("award hilo: %w", err)
		}
	}

	hidden := *nextRight
	hidden.Score = nil
	return &HiloResult{
		Correct: correct, RightScore: *right.Score,
		Streak: streak, Best: best, AwardXP: xp, AwardGold: gold,
		Next: &HiloState{
			Left: nextLeft, Right: &hidden,
			Streak: streak, Best: best,
			EarnedGold: row.EarnedGold + gold, EarnedXP: row.EarnedXP + xp,
			GoldCap: games.HiloDailyGoldCap, XPCap: games.HiloDailyXPCap,
		},
	}, nil
}
