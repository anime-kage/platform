-- Where a subtitle line sits on screen.
--
-- Normally at the bottom. A translator can move a line to the top when the
-- bottom of the picture carries something that matters (on-screen text, a
-- sign, a character's name card) that the subtitle would otherwise cover.
-- Carried into every output: the browser preview and site player (WebVTT cue
-- placement), the burned-in video and the downloads ({\an8}, the standard
-- "top centre" override in ASS and in the SRT that players like VLC and mpv
-- read).
ALTER TABLE subtitle_events ADD COLUMN IF NOT EXISTS position text NOT NULL DEFAULT 'bottom';
DO $$ BEGIN
  ALTER TABLE subtitle_events ADD CONSTRAINT subtitle_events_position_check CHECK (position IN ('bottom', 'top'));
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;
