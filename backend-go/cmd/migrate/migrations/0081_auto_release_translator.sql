-- An automatic release has no translator until someone verifies it: the
-- machine did the first pass, and whoever checks, fixes and approves it is the
-- one credited (handler approveRelease). Until then uploader_id is NULL and
-- the editor shows a placeholder.
ALTER TABLE releases ALTER COLUMN uploader_id DROP NOT NULL;

-- automatic releases not yet approved lose the credit the feed's creator got
UPDATE releases SET uploader_id = NULL
 WHERE auto AND state IN ('draft', 'in_review', 'changes_requested');
