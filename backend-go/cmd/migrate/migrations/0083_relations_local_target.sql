-- A relation can point at one of our own titles instead of a MAL id.
--
-- Relations were MAL-only: the edge stores the other side's MAL id and the
-- local row is found through anime.mal_id. A series MAL does not list at all
-- (Castlevania, Arcane: Western productions) could therefore never be linked
-- to its own seasons. related_anime_id is that missing target, used only by
-- hand-made (manual) links; the AniList sync keeps writing MAL ids.
ALTER TABLE anime_relations
	ADD COLUMN related_anime_id integer REFERENCES anime(id) ON DELETE CASCADE;

-- The primary key was (anime_id, related_mal_id); related_mal_id can now be
-- empty, so it becomes a unique constraint (NULLs never collide, and the
-- sync's ON CONFLICT (anime_id, related_mal_id) keeps working unchanged).
ALTER TABLE anime_relations DROP CONSTRAINT anime_relations_pkey;
ALTER TABLE anime_relations ALTER COLUMN related_mal_id DROP NOT NULL;
ALTER TABLE anime_relations
	ADD CONSTRAINT anime_relations_mal_key UNIQUE (anime_id, related_mal_id);
CREATE UNIQUE INDEX anime_relations_local_key
	ON anime_relations (anime_id, related_anime_id) WHERE related_anime_id IS NOT NULL;
CREATE INDEX anime_relations_related_local_idx
	ON anime_relations (related_anime_id) WHERE related_anime_id IS NOT NULL;

-- Exactly one target.
ALTER TABLE anime_relations ADD CONSTRAINT anime_relations_one_target
	CHECK ((related_mal_id IS NULL) <> (related_anime_id IS NULL));
