package handler

import (
	"log/slog"
	"net/http"
	"time"
)

// downloadBudget is how long a file download may take to send.
//
// The server-wide WriteTimeout (60 s, cmd/api) is meant for API answers, and it
// counts from the start of the response. A 1.4 GB episode on a home connection
// takes many minutes: on 26 Sep a hardsub download was cut at exactly 60 s with
// 78% of the file received. It looked like "the download stops at 80-90%"
// because nginx reads up to 1 GB ahead of the browser, so the cut reached the
// browser only once that buffer ran dry. Bounded rather than lifted entirely,
// so a stalled client cannot hold a connection open for ever.
const downloadBudget = 3 * time.Hour

// allowLongDownload gives a handler that streams a file the time it needs.
// Call it before writing the body.
func allowLongDownload(w http.ResponseWriter) {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(downloadBudget)); err != nil {
		slog.Warn("could not extend write deadline for download", "err", err)
	}
}
