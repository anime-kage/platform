-- The automatic episode pipeline: new episodes of an airing series are picked
-- up from Nyaa, translated by the existing auto-translate, checked and approved
-- by a person as usual, then burned, uploaded to Streamtape and published by
-- the server.
--
-- releases.auto marks what the pipeline made. Only those continue on their own
-- after approval; a release a translator uploaded by hand never does, so
-- approving it still just waits for a coordinator to publish it.
ALTER TABLE releases ADD COLUMN IF NOT EXISTS auto boolean NOT NULL DEFAULT false;

-- One per automated series. query is the Nyaa search for the release group's
-- uploads ("[SubsPlease] Sakamoto Days (1080p)"); next_episode is the first
-- episode the pipeline may take, so a feed only ever picks up new episodes;
-- episode_offset maps Nyaa's number to ours (a group numbering a second season
-- 13, 14... where we number it 1, 2... sets -12). uploader_id is who the
-- release is credited to and who hears about its translation.
CREATE TABLE IF NOT EXISTS auto_feeds (
  id              serial      PRIMARY KEY,
  anime_id        integer     NOT NULL REFERENCES anime(id) ON DELETE CASCADE,
  query           text        NOT NULL,
  next_episode    integer     NOT NULL CHECK (next_episode >= 1),
  episode_offset  integer     NOT NULL DEFAULT 0,
  uploader_id     integer     NOT NULL REFERENCES users(id),
  active          boolean     NOT NULL DEFAULT true,
  last_checked_at timestamptz,
  last_error      text,
  created_at      timestamptz NOT NULL DEFAULT now()
);

-- One per episode the pipeline took. stage moves found -> downloading ->
-- translating -> review -> burning -> uploading -> publishing -> published, or
-- to failed with error set. A step that fails is retried (attempts) before the
-- job gives up and tells the admins.
CREATE TABLE IF NOT EXISTS auto_jobs (
  id             serial      PRIMARY KEY,
  feed_id        integer     NOT NULL REFERENCES auto_feeds(id) ON DELETE CASCADE,
  episode_number integer     NOT NULL,
  nyaa_title     text        NOT NULL,
  torrent_url    text        NOT NULL,
  stage          text        NOT NULL DEFAULT 'found',
  release_id     integer     REFERENCES releases(id) ON DELETE SET NULL,
  source_url     text,
  error          text,
  attempts       integer     NOT NULL DEFAULT 0,
  created_at     timestamptz NOT NULL DEFAULT now(),
  updated_at     timestamptz NOT NULL DEFAULT now(),
  UNIQUE (feed_id, episode_number)
);
CREATE INDEX IF NOT EXISTS auto_jobs_stage_idx ON auto_jobs (stage, updated_at);
