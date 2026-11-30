-- Companions: Gen 1 Pokémon hatched from a mystery egg in the arcade shop.
--
-- One row per member and line (named by the line's first form, e.g. 4 for
-- Charmander/Charmeleon/Charizard): a second egg of a line the member already
-- has is a duplicate and refunds gold instead of adding a row. species is the
-- furthest form reached; shown is the form displayed, any of those reached, so
-- a member can keep their Charmander while it grows. care is points from
-- feeding and petting, at most once each a day (fed_on, petted_on), and is
-- what unlocks evolution. One companion is the active one, shown on the site.
CREATE TABLE IF NOT EXISTS game_companions (
  user_id    integer     NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  line       integer     NOT NULL,
  species    integer     NOT NULL,
  shown      integer     NOT NULL,
  care       integer     NOT NULL DEFAULT 0 CHECK (care >= 0),
  fed_on     date,
  petted_on  date,
  active     boolean     NOT NULL DEFAULT false,
  hatched_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, line)
);
CREATE UNIQUE INDEX IF NOT EXISTS game_companions_one_active
  ON game_companions (user_id) WHERE active;
