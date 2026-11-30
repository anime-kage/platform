-- Which audio a release keeps when it is remuxed and burned. Japanese unless
-- said otherwise; English for the few series whose original audio is English.
-- A feed sets it on every release it makes.
ALTER TABLE auto_feeds ADD COLUMN audio_lang text NOT NULL DEFAULT 'jpn' CHECK (audio_lang IN ('jpn', 'eng'));
ALTER TABLE releases ADD COLUMN audio_lang text CHECK (audio_lang IN ('jpn', 'eng'));
