-- Where a subtitle line sits on screen, as the 3x3 grid Aegisub and every ASS
-- renderer use ({\an1} to {\an9}: 1-3 bottom, 4-6 middle, 7-9 top; left, centre,
-- right in each row). 2 is the usual bottom centre.
--
-- 0072 stored only bottom/top. Translators asked for more (a sign in a corner,
-- a line beside a character), so this replaces it. `position` stays and is kept
-- in step ('top' for 7-9) because the backend running during a deploy still
-- reads it; nothing new reads it.
ALTER TABLE subtitle_events ADD COLUMN IF NOT EXISTS align smallint NOT NULL DEFAULT 2;
DO $$ BEGIN
  ALTER TABLE subtitle_events ADD CONSTRAINT subtitle_events_align_check CHECK (align BETWEEN 1 AND 9);
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
UPDATE subtitle_events SET align = 8 WHERE position = 'top' AND align = 2;
