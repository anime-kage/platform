-- Manga reading, the counterpart of episode_views (0029, 0085): one row per
-- member per chapter, with how long the chapter page was open and in view.
--
-- Reading counts from one minute on the chapter (Wrapped), so opening a chapter
-- to check a page or skim past it does not count as reading it. The page
-- reports its visible time once a minute (handler/chapter_views.go); the first
-- report creates the row.
CREATE TABLE chapter_views (
  user_id         integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  chapter_id      integer NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
  -- denormalised like episode_views.anime_id: Wrapped groups by title
  manga_id        integer NOT NULL REFERENCES manga(id) ON DELETE CASCADE,
  created_at      timestamptz NOT NULL DEFAULT now(),
  seconds_on_page integer NOT NULL DEFAULT 0,
  PRIMARY KEY (user_id, chapter_id)
);
CREATE INDEX chapter_views_user_created_idx ON chapter_views (user_id, created_at);
