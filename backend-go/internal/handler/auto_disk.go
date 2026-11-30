package handler

import (
	"context"
	"fmt"
	"log/slog"
	"syscall"
	"time"
)

// autoMinFree is the free disk space below which the pipeline starts no new
// download. An episode waiting for review keeps its video (the download and
// the converted copy, 1.5 to 3 GB) until it is published, and the disk is
// shared with the database and the site: a slow week of reviews must not be
// able to fill it. Episodes simply wait in "found" and go on by themselves
// once published episodes free their space.
const autoMinFree = 15 << 30

// autoDiskWarnEvery limits the admins' notice about it to one a day.
const autoDiskWarnEvery = 24 * time.Hour

// freeBytes is the space left on the filesystem holding dir.
func freeBytes(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

// diskAllowsDownload says whether there is room to start a download, and
// tells the admins (once a day) when there is not.
func (h *Handler) diskAllowsDownload(ctx context.Context) bool {
	free, err := freeBytes(h.cfg.StagingDir)
	if err != nil {
		slog.Warn("auto pipeline: free disk", "err", err)
		return true // unknown: do not stall the pipeline over a failed probe
	}
	if free >= autoMinFree {
		return true
	}
	if last := h.autoDiskWarnedAt.Load(); time.Since(time.Unix(last, 0)) > autoDiskWarnEvery {
		h.autoDiskWarnedAt.Store(time.Now().Unix())
		gb := float64(free) / (1 << 30)
		slog.Warn("auto pipeline: low disk, downloads paused", "freeGB", fmt.Sprintf("%.1f", gb))
		h.tellAdmins(ctx, fmt.Sprintf("Spațiu puțin pe server (%.0f GB liberi): automatizarea nu mai descarcă episoade noi "+
			"până se eliberează loc. Episoadele care așteaptă verificarea țin video pe disc până sunt publicate.", gb))
	}
	return false
}

// tellAdmins notifies the admins about the pipeline itself, not an episode.
func (h *Handler) tellAdmins(ctx context.Context, body string) {
	h.tellStaff(ctx, nil, body, "/admin/automatizare", true)
}
