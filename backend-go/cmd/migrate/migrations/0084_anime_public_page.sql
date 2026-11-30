-- A series whose page guests (and search engines) may read.
--
-- The catalog is members-only. This opens the series page of a hand-picked few
-- titles to anyone, as a test of whether search traffic brings members: poster,
-- description, episode titles and seasons, never a player link. Episodes stay
-- behind the login. See handler/public.go.
ALTER TABLE anime ADD COLUMN public_page boolean NOT NULL DEFAULT false;
CREATE INDEX anime_public_page_idx ON anime (slug) WHERE public_page;
