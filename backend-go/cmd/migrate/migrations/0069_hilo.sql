-- "Mai mult sau mai puțin": an endless run rather than a daily puzzle.
--
-- One row per player, not one per round. The other modes store a puzzle a day
-- and an attempt against it; this one has no fixed board, so what has to
-- survive between requests is the pair currently on screen and the day's
-- earnings.
--
-- The pair lives here rather than in the client because the answer is the
-- comparison between the two scores: a client that holds both scores holds the
-- answer, and a client that holds neither cannot be trusted to report which it
-- was shown.
CREATE TABLE IF NOT EXISTS game_hilo (
  user_id     integer PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  left_id     integer REFERENCES anime(id) ON DELETE SET NULL,
  right_id    integer REFERENCES anime(id) ON DELETE SET NULL,
  streak      integer NOT NULL DEFAULT 0,
  best        integer NOT NULL DEFAULT 0,
  -- Earnings are per day and reset on first play of a new day, so the cap
  -- cannot be dodged by playing across midnight.
  play_day    date    NOT NULL DEFAULT CURRENT_DATE,
  earned_gold integer NOT NULL DEFAULT 0,
  earned_xp   integer NOT NULL DEFAULT 0,
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT game_hilo_sane CHECK (
    streak >= 0 AND best >= 0 AND earned_gold >= 0 AND earned_xp >= 0)
);
