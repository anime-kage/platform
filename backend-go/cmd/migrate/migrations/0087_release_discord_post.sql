-- When the Discord bot announced a published release in the releases channel
-- (cmd/discordbot/releases.go). NULL = not announced yet.
--
-- Everything already published counts as announced: turning the feature on
-- must post what is new from then on, not the whole back catalogue at once.
ALTER TABLE releases ADD COLUMN discord_posted_at timestamptz;
UPDATE releases SET discord_posted_at = coalesce(published_at, now()) WHERE state = 'published';
