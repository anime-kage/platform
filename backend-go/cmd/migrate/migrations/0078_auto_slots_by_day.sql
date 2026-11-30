-- The pipeline's programme slots are by the day only (the team publishes the
-- day the English upload lands, not at its hour), so a feed no longer has a
-- delay in hours to add to the upload time.
ALTER TABLE auto_feeds DROP COLUMN schedule_delay_minutes;
