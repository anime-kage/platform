package handler

// The automatic episode pipeline.
//
// For each automated series (an auto_feeds row) the worker looks on Nyaa for
// the release group's new episodes. A new one is downloaded, made into a
// release exactly as an upload would be (marked auto), and translated with the
// existing auto-translate. Then a person takes over: every verifier,
// coordinator and admin is told, and they check, edit and approve it in the
// editor as usual. Approval is the only thing that sets it moving again: the
// release is burned, the burned copy uploaded to Streamtape, and the episode
// published with that copy as its source.
//
// Only releases marked auto do any of this. A translator's upload is approved
// and then waits for a coordinator to publish it, as it always has.
//
// Steps, one at a time across all jobs (auto_jobs.stage):
//
//	found -> downloading -> translating -> review -> burning -> uploading -> publishing -> published
//
// A step that fails is retried on the next pass, up to autoMaxAttempts, then
// the job is marked failed and the admins are told. Every step can be
// re-entered after a restart: a download resumes, a translation only does the
// lines still empty, a job waiting on a person or on the burn just looks again.
//
// Which upload: of everything the feed's search finds for an episode, the one
// with the most seeders, and only once it has the feed's minimum; never an
// English dub. A dual-audio upload is fine: the Japanese track is the one
// kept (subs/audio.go). Which
// episodes: from the feed's starting episode on, uploaded in the last
// autoRecent, no further than the season's episode count, and at most
// autoAhead past the last episode taken, so a series only ever moves forward
// through its newest season.
//
// The programme: the pipeline writes its own slots (schedule_slots.auto), by
// the day only. The team means to publish the day the English upload lands,
// not at its hour, so an hour on the calendar would only mislead; a slot is
// stored at noon Romanian time and the calendar shows its day. The next
// episode is put a week after the last one, moves to the day the upload
// appears, and to the day it is published. A slot a coordinator set by hand is
// never moved.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"animekage/backend/internal/nyaa"
	"animekage/backend/internal/repo"
	"animekage/backend/internal/streamtape"
	"animekage/backend/internal/subs"
	"animekage/backend/internal/translate"
)

const (
	autoTick = time.Minute
	// How often a series is looked for on Nyaa (see nextCheck): every
	// autoPollFast from an hour before its episode is due until it is taken,
	// for up to autoLateFor if it is late; otherwise every autoPollIdle, enough
	// to notice a schedule change. A series with no episode seen yet, every
	// autoPollUnknown. After a failed search, autoPollRetry.
	autoPollFast    = 10 * time.Minute
	autoPollIdle    = 6 * time.Hour
	autoPollUnknown = time.Hour
	autoPollRetry   = 30 * time.Minute
	autoDueEarly    = time.Hour
	autoSearchGap   = 3 * time.Second
	autoLateFor     = 48 * time.Hour
	autoMaxAttempts = 3
	autoDownloadMax = 3 * time.Hour
	autoLockKey     = 760_420_001 // pg advisory lock: one pipeline worker in the fleet
	// an upload older than this is not taken, whatever its number: a feed
	// follows what is airing, never the back catalogue
	autoRecent = 10 * 24 * time.Hour
	autoWeek   = 7 * 24 * time.Hour
	// a feed takes at most this many episodes past the last one it took. A
	// weekly series moves one at a time; a stray upload numbered far ahead (an
	// old season's Blu-ray rip, a group counting from the series' first
	// episode) is not taken. A whole season released at once still comes
	// through, autoAhead per check.
	autoAhead = 2
)

// StartAutoWorker runs the pipeline in the background when AUTO_PIPELINE is on.
func (h *Handler) StartAutoWorker(ctx context.Context) {
	if !h.cfg.AutoPipeline {
		return
	}
	go func() {
		var release func()
		defer func() {
			if release != nil {
				release()
			}
		}()
		t := time.NewTicker(autoTick)
		defer t.Stop()
		for {
			if release == nil {
				rel, ok, err := h.repo.TryWorkerLock(ctx, autoLockKey)
				if err != nil {
					slog.Error("auto pipeline: lock", "err", err)
				} else if ok {
					release = rel
					if n, err := h.repo.RequeueInterruptedAutoJobs(ctx); err == nil && n > 0 {
						slog.Info("auto pipeline: resuming interrupted jobs", "count", n)
					}
				}
			}
			if release != nil {
				h.pollFeeds(ctx)
				h.advanceJobs(ctx)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// pollFeeds looks for new episodes of every series that is due a look.
func (h *Handler) pollFeeds(ctx context.Context) {
	feeds, err := h.repo.DueAutoFeeds(ctx)
	if err != nil {
		slog.Error("auto pipeline: due feeds", "err", err)
		return
	}
	for i, f := range feeds {
		// a few seconds between searches: feeds that come due together
		// never reach Nyaa as a burst
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(autoSearchGap):
			}
		}
		items, err := nyaa.Search(ctx, f.Query)
		if err != nil {
			msg := err.Error()
			_ = h.repo.FeedChecked(ctx, f.ID, &msg, time.Now().Add(autoPollRetry))
			continue
		}
		// how far it may reach: autoAhead past the last episode it took
		reach, err := h.repo.FeedLastEpisode(ctx, f.ID)
		if err != nil {
			slog.Error("auto pipeline: last episode", "feed", f.ID, "err", err)
			continue
		}
		reach = max(reach, f.NextEpisode-1) + autoAhead
		// the best-seeded upload of each episode the feed may take, and the
		// newest episode out at all (for guessing the next one)
		best := map[int]nyaa.Item{}
		latestEp, latestAt := 0, time.Time{}
		for _, it := range items {
			ep := nyaa.EpisodeOf(it.Title)
			if ep == 0 || (f.AudioLang != "eng" && nyaa.IsDub(it.Title)) {
				continue // a batch, a special, or an English dub of a Japanese series
			}
			if !seasonMatches(&f, it.Title) {
				continue // another season's upload (a re-upload of season 1, say)
			}
			ep += f.EpisodeOffset
			// the same strays are ignored for guessing the next date as for
			// taking: an old upload, one past the season, one far ahead
			if ep > reach || time.Since(it.Published) > autoRecent ||
				(f.AnimeEpisodes != nil && *f.AnimeEpisodes > 0 && ep > *f.AnimeEpisodes) {
				continue
			}
			if ep > latestEp || (ep == latestEp && it.Published.Before(latestAt)) {
				latestEp, latestAt = ep, it.Published
			}
			if !autoTakes(&f, ep, it.Published) {
				continue
			}
			if b, ok := best[ep]; !ok || it.Seeders > b.Seeders {
				best[ep] = it
			}
		}
		waiting := false // an episode is out, but not yet seeded enough
		for ep, it := range best {
			if it.Seeders < f.MinSeeders {
				if taken, err := h.repo.FeedHasJob(ctx, f.ID, ep); err == nil && !taken {
					waiting = true
				}
				continue
			}
			added, err := h.repo.AddAutoJob(ctx, f.ID, ep, it.Title, it.TorrentURL, it.Seeders)
			if err != nil {
				slog.Error("auto pipeline: add job", "feed", f.ID, "err", err)
				continue
			}
			if added {
				slog.Info("auto pipeline: new episode", "series", f.AnimeTitle, "episode", ep,
					"title", it.Title, "seeders", it.Seeders)
				h.autoSlot(ctx, f.AnimeID, ep, it.Published, f.UploaderID)
			}
		}
		h.planNextEpisode(ctx, &f, latestEp, latestAt)
		_ = h.repo.FeedChecked(ctx, f.ID, nil, nextCheck(time.Now(), latestEp, latestAt, waiting))
	}
}

// nextCheck is when a feed is next looked for on Nyaa, given the newest
// episode seen (latestEp, first uploaded at latestAt) and whether an episode
// is out but waiting for seeders. The next episode is expected a week after
// the last.
func nextCheck(now time.Time, latestEp int, latestAt time.Time, waiting bool) time.Time {
	if waiting {
		return now.Add(autoPollFast)
	}
	if latestEp == 0 {
		return now.Add(autoPollUnknown)
	}
	due := latestAt.Add(autoWeek)
	switch {
	case now.Before(due.Add(-autoDueEarly)):
		return minTime(now.Add(autoPollIdle), due.Add(-autoDueEarly))
	case now.Before(due.Add(autoLateFor)):
		return now.Add(autoPollFast)
	}
	return now.Add(autoPollIdle) // a break week, or the season is over
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

// seasonMatches checks an upload's season label against the feed's season.
// A label naming another season is always refused. When the search names no
// group (it starts with no "[Group]"), anyone's upload can match, so the label
// is required: "Cyberpunk Edgerunners - S01E01", a re-upload, read as episode 1
// of season 2 before this. A group's own search keeps working with uploads
// that carry no season (SubsPlease numbers some series straight on).
func seasonMatches(f *repo.AutoFeed, title string) bool {
	if f.Season <= 0 {
		return true
	}
	s := nyaa.SeasonOf(title)
	if s != 0 {
		return s == f.Season
	}
	return strings.HasPrefix(strings.TrimSpace(f.Query), "[")
}

// autoTakes says whether a feed may take episode ep, uploaded at published.
func autoTakes(f *repo.AutoFeed, ep int, published time.Time) bool {
	switch {
	case ep < f.NextEpisode:
		return false // before the feed's starting point
	case f.AnimeEpisodes != nil && *f.AnimeEpisodes > 0 && ep > *f.AnimeEpisodes:
		return false // past the season's end: another season, numbered on
	case time.Since(published) > autoRecent:
		return false // an old upload: back catalogue
	}
	return true
}

// planNextEpisode puts the feed's next episode on the programme: a week per
// episode after the newest one out. Nothing when that is more than a month
// off, already past (a break week: the guess would be wrong), or beyond the
// season.
func (h *Handler) planNextEpisode(ctx context.Context, f *repo.AutoFeed, latestEp int, latestAt time.Time) {
	if latestEp == 0 {
		h.planPremiere(ctx, f)
		return
	}
	next := max(latestEp+1, f.NextEpisode)
	if f.AnimeEpisodes != nil && *f.AnimeEpisodes > 0 && next > *f.AnimeEpisodes {
		return
	}
	weeks := next - latestEp
	if weeks > 4 {
		return
	}
	if taken, err := h.repo.FeedHasJob(ctx, f.ID, next); err != nil || taken {
		return
	}
	at := latestAt.Add(time.Duration(weeks) * autoWeek)
	if slotDay(at).Before(slotDay(time.Now())) {
		return
	}
	h.autoSlot(ctx, f.AnimeID, next, at, f.UploaderID)
}

// planPremiere puts a series that has nothing on Nyaa yet (it has not
// started) on the programme at the date AniList gives for its next episode.
// Only for such a series, so AniList is asked about one or two feeds, about
// once an hour, and never about the rest.
func (h *Handler) planPremiere(ctx context.Context, f *repo.AutoFeed) {
	if h.anilist == nil || f.AnimeMalID == nil {
		return
	}
	ep, at, ok, err := h.anilist.NextAiring(*f.AnimeMalID)
	if err != nil {
		slog.Warn("auto pipeline: premiere date", "series", f.AnimeTitle, "err", err)
		return
	}
	if !ok || ep < f.NextEpisode || at.After(time.Now().Add(4*autoWeek)) {
		return
	}
	if f.AnimeEpisodes != nil && *f.AnimeEpisodes > 0 && ep > *f.AnimeEpisodes {
		return
	}
	if taken, err := h.repo.FeedHasJob(ctx, f.ID, ep); err != nil || taken {
		return
	}
	h.autoSlot(ctx, f.AnimeID, ep, at, f.UploaderID)
}

// romania is the team's clock: a slot's day is the day in Romania.
var romania = func() *time.Location {
	if loc, err := time.LoadLocation("Europe/Bucharest"); err == nil {
		return loc
	}
	return time.FixedZone("EET", 2*60*60)
}()

// slotDay is noon, Romanian time, of the day at falls on there: what an
// automatic slot stores, so the day reads the same across Europe.
func slotDay(at time.Time) time.Time {
	y, m, d := at.In(romania).Date()
	return time.Date(y, m, d, 12, 0, 0, 0, romania)
}

// autoSlot writes the pipeline's programme slot for an episode, on the day of at.
func (h *Handler) autoSlot(ctx context.Context, animeID, ep int, at time.Time, by int) {
	if _, err := h.repo.AutoSlot(ctx, animeID, ep, slotDay(at), nil, by); err != nil {
		slog.Error("auto pipeline: programme", "anime", animeID, "episode", ep, "err", err)
	}
}

// advanceJobs moves every open job one step, where it can move.
func (h *Handler) advanceJobs(ctx context.Context) {
	jobs, err := h.repo.OpenAutoJobs(ctx)
	if err != nil {
		slog.Error("auto pipeline: open jobs", "err", err)
		return
	}
	for i := range jobs {
		if ctx.Err() != nil {
			return
		}
		j := &jobs[i]
		if j.Attempts > 0 && time.Since(j.UpdatedAt) < retryDelay(j.Stage, j.Attempts) {
			continue // a step that failed waits before trying again
		}
		if err := h.stepJob(ctx, j); err != nil {
			h.jobStepFailed(ctx, j, err)
		}
	}
}

func (h *Handler) stepJob(ctx context.Context, j *repo.AutoJob) error {
	switch j.Stage {
	case "found":
		if !h.diskAllowsDownload(ctx) {
			return nil // waits here; looked at again next pass
		}
		if err := h.repo.SetAutoJobStage(ctx, j.ID, "downloading"); err != nil {
			return err
		}
		path, err := h.downloadEpisode(ctx, j)
		if err != nil {
			_ = h.repo.SetAutoJobStage(ctx, j.ID, "found") // resumes next pass
			return err
		}
		if err := h.repo.SetAutoJobStage(ctx, j.ID, "translating"); err != nil {
			return err
		}
		j.Stage = "translating"
		return h.ingestAndTranslate(ctx, j, path)
	case "translating":
		// a restart in the middle: the downloaded file is still where it was
		path, err := h.downloadedFile(j)
		if err != nil && j.ReleaseID == nil {
			_ = h.repo.SetAutoJobStage(ctx, j.ID, "found")
			return fmt.Errorf("the download is gone, fetching it again: %w", err)
		}
		return h.ingestAndTranslate(ctx, j, path)
	case "review":
		return h.checkReview(ctx, j)
	case "burning":
		return h.checkBurn(ctx, j)
	case "uploading":
		return h.uploadEpisode(ctx, j)
	case "publishing":
		return h.publishAutoEpisode(ctx, j)
	}
	return nil
}

func (h *Handler) jobStepFailed(ctx context.Context, j *repo.AutoJob, stepErr error) {
	n, err := h.repo.AutoJobFailedStep(ctx, j.ID, stepErr.Error())
	if err != nil {
		slog.Error("auto pipeline: record failure", "job", j.ID, "err", err)
		return
	}
	slog.Warn("auto pipeline: step failed", "job", j.ID, "stage", j.Stage, "attempt", n, "err", stepErr)
	if n < maxAttempts(j.Stage) {
		return
	}
	_ = h.repo.FailAutoJob(ctx, j.ID, stepErr.Error())
	h.tellStaff(ctx, j, fmt.Sprintf("Pipeline-ul automat s-a oprit la %s ep. %d (%s): %s",
		j.AnimeTitle, j.EpisodeNumber, stageLabel(j.Stage), stepErr.Error()), "/admin/automatizare", true)
}

// The upload goes to Streamtape, which has short outages (October 2026: three
// attempts a minute apart all landed in one and the episode stopped). It gets
// more attempts, further apart: 5, 10, 20, 40, 60 minutes, over two hours in
// all, before the admins are told. Every other step retries on the next pass,
// as before.
const uploadAttempts = 6

func maxAttempts(stage string) int {
	if stage == "uploading" {
		return uploadAttempts
	}
	return autoMaxAttempts
}

// retryDelay is how long a step that failed n times waits before the next try.
func retryDelay(stage string, n int) time.Duration {
	if stage != "uploading" || n <= 0 {
		return 0
	}
	d := 5 * time.Minute << (n - 1)
	return min(d, time.Hour)
}

func stageLabel(stage string) string {
	switch stage {
	case "found", "downloading":
		return "descărcare"
	case "translating":
		return "traducere"
	case "review":
		return "verificare"
	case "burning":
		return "hardsub"
	case "uploading":
		return "urcare pe Streamtape"
	case "publishing":
		return "publicare"
	}
	return stage
}

// tellStaff notifies every verifier, coordinator and admin, or only the admins.
func (h *Handler) tellStaff(ctx context.Context, j *repo.AutoJob, body, link string, adminsOnly bool) {
	people, err := h.repo.Verifiers(ctx)
	if err != nil {
		slog.Error("auto pipeline: list staff", "err", err)
		return
	}
	for _, p := range people {
		if adminsOnly && p.Role != "admin" {
			continue
		}
		h.notify(ctx, p.ID, "release", body, nil, &link)
	}
}

func (h *Handler) jobDir(j *repo.AutoJob) string {
	return filepath.Join(h.cfg.StagingDir, "auto", strconv.Itoa(j.ID))
}

// downloadEpisode fetches the torrent with aria2 into the job's folder and
// answers the video file. It stops sharing the moment the download is done.
func (h *Handler) downloadEpisode(ctx context.Context, j *repo.AutoJob) (string, error) {
	dir := h.jobDir(j)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dctx, cancel := context.WithTimeout(ctx, autoDownloadMax)
	defer cancel()
	cmd := exec.CommandContext(dctx, "aria2c",
		"--dir="+dir, "--seed-time=0", "--bt-stop-timeout=1800",
		"--follow-torrent=mem", "--continue=true", "--auto-file-renaming=false",
		"--allow-overwrite=true", "--summary-interval=0", "--console-log-level=warn",
		"--max-tries=5", j.TorrentURL)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("aria2c: %v: %s", err, lastLine(string(out)))
	}
	return h.downloadedFile(j)
}

// downloadedFile is the biggest video in the job's folder.
func (h *Handler) downloadedFile(j *repo.AutoJob) (string, error) {
	var best string
	var size int64
	err := filepath.WalkDir(h.jobDir(j), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !videoExts[strings.ToLower(filepath.Ext(p))] {
			return err
		}
		if info, ierr := d.Info(); ierr == nil && info.Size() > size {
			best, size = p, info.Size()
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if best == "" {
		return "", errors.New("no video in the download")
	}
	return best, nil
}

// ingestAndTranslate makes the release from the downloaded file (once), runs
// the auto-translate on whatever is still empty, and hands it to the people.
func (h *Handler) ingestAndTranslate(ctx context.Context, j *repo.AutoJob, path string) error {
	if j.ReleaseID == nil {
		id, err := h.ingestAutoRelease(ctx, j, path)
		if err != nil {
			return err
		}
		j.ReleaseID = &id
		_ = os.RemoveAll(h.jobDir(j)) // the video now lives in the release's staging
	}
	if h.translator == nil {
		return errors.New("traducerea automată nu e configurată (lipsește ANTHROPIC_API_KEY)")
	}
	rel, err := h.repo.ReleaseByID(ctx, *j.ReleaseID)
	if err != nil {
		return fmt.Errorf("load release: %w", err)
	}
	events, err := h.repo.EventsByRelease(ctx, rel.ID)
	if err != nil {
		return fmt.Errorf("load lines: %w", err)
	}
	var pending []translate.Line
	for _, ev := range events {
		if ev.RoText == "" && ev.EnText != "" {
			pending = append(pending, translate.Line{Index: ev.Idx, Text: ev.EnText})
		}
	}
	if len(pending) > 0 {
		seriesContext := ""
		if rel.AnimeID != nil {
			title, glossary, err := h.repo.TranslationContext(ctx, *rel.AnimeID)
			if err != nil {
				return fmt.Errorf("glossary: %w", err)
			}
			seriesContext = "Series: " + title
			if glossary != nil && *glossary != "" {
				seriesContext += "\n" + *glossary
			}
		}
		st := &translationStatus{running: true, total: len(pending)}
		h.translating.Store(rel.ID, st)
		// no uploader to tell: the staff notice below is the message, and a failure is retried and reported here
		h.runTranslation(rel.ID, 0, releaseLabel(rel), seriesContext, pending, st)
		if v := st.snapshot(); v.Error != "" {
			return fmt.Errorf("traducere: %s", v.Error)
		}
	}
	if err := h.repo.SetReleaseState(ctx, rel.ID, []string{"draft"}, "in_review", nil, nil); err != nil &&
		!errors.Is(err, repo.ErrNotFound) {
		return fmt.Errorf("send to review: %w", err)
	}
	if err := h.repo.SetAutoJobStage(ctx, j.ID, "review"); err != nil {
		return err
	}
	h.tellStaff(ctx, j, fmt.Sprintf("Episod nou tradus automat: %s ep. %d. Verifică-l și aprobă-l; după aprobare se publică singur.",
		j.AnimeTitle, j.EpisodeNumber), fmt.Sprintf("/verify/%d", rel.ID), false)
	return nil
}

// ingestAutoRelease makes a release from a local video the way an upload does:
// the release row, the video in staging, the English track lifted out of the
// file as the lines to translate, and the MKV rewrap queued for the preview.
func (h *Handler) ingestAutoRelease(ctx context.Context, j *repo.AutoJob, path string) (int, error) {
	ext := strings.ToLower(filepath.Ext(path))
	ep := j.EpisodeNumber
	anime := j.AnimeID
	rel, err := h.repo.CreateRelease(ctx, repo.CreateReleaseInput{
		Medium: "anime", AnimeID: &anime, EpisodeNumber: &ep, UploaderID: 0, // no translator until someone verifies it
	})
	if err != nil {
		return 0, fmt.Errorf("create release: %w", err)
	}
	fail := func(step string, err error) (int, error) {
		_ = os.RemoveAll(filepath.Join(h.cfg.StagingDir, strconv.Itoa(rel.ID)))
		if _, derr := h.repo.DeleteRelease(ctx, rel.ID); derr != nil {
			slog.Error("auto pipeline: orphaned release", "id", rel.ID, "err", derr)
		}
		return 0, fmt.Errorf("%s: %w", step, err)
	}
	if err := h.repo.MarkReleaseAuto(ctx, rel.ID, j.AudioLang); err != nil {
		return fail("mark auto", err)
	}
	dir := filepath.Join(h.cfg.StagingDir, strconv.Itoa(rel.ID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail("staging dir", err)
	}
	videoPath := filepath.Join(dir, "video"+ext)
	if err := os.Rename(path, videoPath); err != nil {
		return fail("move video", err)
	}
	stagingPath := strconv.Itoa(rel.ID) + "/video" + ext
	if err := h.repo.SetReleaseStagingPath(ctx, rel.ID, &stagingPath); err != nil {
		return fail("staging path", err)
	}
	enEvents, err := subs.ExtractEmbedded(ctx, videoPath)
	if err != nil || len(enEvents) == 0 {
		if err == nil {
			err = errors.New("the video has no subtitle track to translate from")
		}
		return fail("english subtitles", err)
	}
	events := make([]repo.EventInput, 0, len(enEvents))
	for _, e := range enEvents {
		events = append(events, repo.EventInput{Idx: e.Idx, StartMs: e.StartMs, EndMs: e.EndMs, EnText: e.Text})
	}
	if err := h.repo.ReplaceEvents(ctx, rel.ID, events); err != nil {
		return fail("save lines", err)
	}
	if err := h.repo.SetAutoJobRelease(ctx, j.ID, rel.ID); err != nil {
		return fail("link release", err)
	}
	h.queueRemuxIfNeeded(ctx, rel.ID, ext)
	return rel.ID, nil
}

// checkReview waits for a person's approval, then queues the burn.
func (h *Handler) checkReview(ctx context.Context, j *repo.AutoJob) error {
	if j.ReleaseID == nil {
		_ = h.repo.FailAutoJob(ctx, j.ID, "Release-ul a fost șters.")
		return nil
	}
	rel, err := h.repo.ReleaseByID(ctx, *j.ReleaseID)
	if errors.Is(err, repo.ErrNotFound) {
		_ = h.repo.FailAutoJob(ctx, j.ID, "Release-ul a fost șters.")
		return nil
	}
	if err != nil {
		return err
	}
	switch rel.State {
	case "approved":
		if _, err := h.repo.QueueHardsub(ctx, rel.ID); err != nil {
			return fmt.Errorf("queue burn: %w", err)
		}
		return h.repo.SetAutoJobStage(ctx, j.ID, "burning")
	case "published":
		// a coordinator published it by hand meanwhile: nothing left to do
		return h.repo.SetAutoJobStage(ctx, j.ID, "published")
	}
	return nil // still with the people
}

// checkBurn waits for the media worker to finish burning.
func (h *Handler) checkBurn(ctx context.Context, j *repo.AutoJob) error {
	state, _, burnErr, err := h.repo.ReleaseHardsub(ctx, *j.ReleaseID)
	if err != nil {
		return err
	}
	switch {
	case state == nil:
		_, err := h.repo.QueueHardsub(ctx, *j.ReleaseID)
		return err
	case *state == "done":
		return h.repo.SetAutoJobStage(ctx, j.ID, "uploading")
	case *state == "failed":
		msg := "Hardsub-ul a eșuat."
		if burnErr != nil && *burnErr != "" {
			msg = *burnErr // already says what failed, and why
		}
		// queue it again for the next attempt
		_, _ = h.repo.QueueHardsub(ctx, *j.ReleaseID)
		return errors.New(msg)
	}
	return nil // queued or running
}

// uploadEpisode sends the burned copy to Streamtape.
func (h *Handler) uploadEpisode(ctx context.Context, j *repo.AutoJob) error {
	_, path, _, err := h.repo.ReleaseHardsub(ctx, *j.ReleaseID)
	if err != nil {
		return err
	}
	if path == nil {
		return h.repo.SetAutoJobStage(ctx, j.ID, "burning")
	}
	// into the series' folder, beside the episodes uploaded by hand
	folder := ""
	if j.StreamtapeFolder != nil {
		folder = *j.StreamtapeFolder
	} else {
		name := fileSlug(j.AnimeTitle)
		if j.AnimeSlug != nil && *j.AnimeSlug != "" {
			name = *j.AnimeSlug
		}
		if folder, err = streamtape.Folder(ctx, h.cfg.StreamtapeLogin, h.cfg.StreamtapeKey, name); err != nil {
			return err
		}
		if err := h.repo.SetFeedFolder(ctx, j.FeedID, folder); err != nil {
			return err
		}
	}
	// named the way the upload scripts name them: Yani-Neko-ep-03.ro-hardsub.mp4
	file := fmt.Sprintf("%s-ep-%02d.ro-hardsub.mp4", fileTitle(j.AnimeTitle), j.EpisodeNumber)
	url, err := streamtape.Upload(ctx, h.cfg.StreamtapeLogin, h.cfg.StreamtapeKey,
		filepath.Join(h.cfg.StagingDir, *path), folder, file)
	if err != nil {
		return err
	}
	if err := h.repo.SetAutoJobSource(ctx, j.ID, url); err != nil {
		return err
	}
	return h.repo.SetAutoJobStage(ctx, j.ID, "publishing")
}

// publishAutoEpisode publishes the release with the Streamtape copy as its
// source, credited to whoever approved it.
func (h *Handler) publishAutoEpisode(ctx context.Context, j *repo.AutoJob) error {
	rel, err := h.repo.ReleaseByID(ctx, *j.ReleaseID)
	if err != nil {
		return err
	}
	if rel.State == "published" {
		return h.repo.SetAutoJobStage(ctx, j.ID, "published")
	}
	if j.SourceURL == nil {
		return h.repo.SetAutoJobStage(ctx, j.ID, "uploading")
	}
	provider := "streamtape"
	quality := "1080p"
	sources := []pubSource{{HostingURL: *j.SourceURL, Kind: "embed", Provider: &provider, Quality: &quality, Language: "ro"}}
	publisher := rel.UploaderID
	if rel.ReviewerID != nil {
		publisher = *rel.ReviewerID
	}
	if _, err := h.publishEpisode(ctx, rel, j.AnimeID, j.EpisodeNumber, sources, publisher); err != nil {
		return err
	}
	slog.Info("auto pipeline: published", "series", j.AnimeTitle, "episode", j.EpisodeNumber, "source", *j.SourceURL)
	h.autoSlot(ctx, j.AnimeID, j.EpisodeNumber, time.Now(), publisher)
	// the season's last episode: nothing more to look for
	if j.AnimeEpisodes != nil && *j.AnimeEpisodes > 0 && j.EpisodeNumber >= *j.AnimeEpisodes {
		if err := h.repo.StopAutoFeed(ctx, j.FeedID); err != nil {
			slog.Error("auto pipeline: stop feed", "feed", j.FeedID, "err", err)
		} else {
			h.tellStaff(ctx, j, fmt.Sprintf("%s s-a încheiat: ep. %d a fost ultimul, automatizarea seriei s-a oprit.",
				j.AnimeTitle, j.EpisodeNumber), "/admin/automatizare", true)
		}
	}
	return h.repo.SetAutoJobStage(ctx, j.ID, "published")
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// fileTitle is a title as a file name: "Steel Ball Run: JoJo" -> "Steel-Ball-Run-JoJo".
func fileTitle(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range title {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		} else {
			dash = true
		}
	}
	return b.String()
}

// fileSlug is fileTitle in lower case: a folder name for a series with no slug.
func fileSlug(title string) string { return strings.ToLower(fileTitle(title)) }
