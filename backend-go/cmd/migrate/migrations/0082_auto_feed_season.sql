-- The season a feed's uploads are labelled with ("S02E05", "Season 2", "2nd
-- Season"). An upload labelled with another season is never taken, and when
-- the search names no group an upload must name this season outright: a
-- re-upload of season 1 episode 1 must not pass for season 2 episode 1
-- (Cyberpunk: Edgerunners 2, October 2026). 0 = no check.
ALTER TABLE auto_feeds ADD COLUMN season integer NOT NULL DEFAULT 0 CHECK (season BETWEEN 0 AND 99);
