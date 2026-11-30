-- The automatic pipeline, second pass: which upload it trusts, where the copy
-- goes on Streamtape, and the programme it keeps.

-- An episode is taken from the best-seeded upload matching the search, and
-- only once that upload has at least this many seeders: a well-seeded upload
-- is one many people already got intact, and it downloads fast.
ALTER TABLE auto_feeds ADD COLUMN min_seeders integer NOT NULL DEFAULT 10 CHECK (min_seeders >= 0);

-- How long after the upload appears on Nyaa the episode is expected on the
-- site (translation, review, burn, upload): what the programme shows.
ALTER TABLE auto_feeds ADD COLUMN schedule_delay_minutes integer NOT NULL DEFAULT 180
	CHECK (schedule_delay_minutes BETWEEN 0 AND 10080);

-- The series' folder on Streamtape, found by its slug (as the upload scripts
-- name them) or created, then remembered.
ALTER TABLE auto_feeds ADD COLUMN streamtape_folder text;

-- The seeders of the upload an episode was taken from, when it was taken.
ALTER TABLE auto_jobs ADD COLUMN seeders integer;

-- A programme slot the pipeline wrote. It moves its own slots as it learns
-- more (the upload appeared, the episode was published), and never touches
-- one a coordinator set by hand.
ALTER TABLE schedule_slots ADD COLUMN auto boolean NOT NULL DEFAULT false;
