-- When a feed is next looked for on Nyaa. Checks cluster around the time the
-- next episode is expected (a week after the last one) instead of running
-- every ten minutes all week: Nyaa is asked a handful of times an hour across
-- every series, not a hundred and fifty. NULL = look now.
ALTER TABLE auto_feeds ADD COLUMN next_check_at timestamptz;
