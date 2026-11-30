-- Whether a queued rewrap should also convert the video.
--
-- Uploads are rewrapped to MP4 in seconds, keeping the video as it is, which
-- plays in browsers that decode it (Brave played an H.265 upload fine) and not
-- in others (Firefox refused the same file). When the editor's player cannot
-- play the preview, the translator presses a button that queues the same job
-- with this set, and the worker converts the video to 8-bit H.264. It stays
-- true afterwards as the record that the stored video was converted.
ALTER TABLE releases ADD COLUMN IF NOT EXISTS remux_encode boolean NOT NULL DEFAULT false;
