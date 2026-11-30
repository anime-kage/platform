// Command hardsubfile burns a subtitle file into a local video with the site's
// house style, the same code path the pipeline's hardsub step uses (subs.WriteASS
// then subs.Burn), for batches that arrive outside the pipeline: a season pack
// that already carries a Romanian track, say.
//
//	hardsubfile -in ep01.mkv -sub ep01.ro.srt -out ep01.mp4 -audio eng
//
// The subtitle may be SRT, VTT or ASS; whatever styling it had is replaced by
// the house style, so every episode on the site looks alike.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"animekage/backend/internal/subs"
)

func main() {
	in := flag.String("in", "", "source video")
	sub := flag.String("sub", "", "subtitle file (srt, vtt or ass)")
	out := flag.String("out", "", "output mp4")
	audio := flag.String("audio", "jpn", "audio track to keep: jpn or eng")
	preset := flag.String("preset", envOr("HARDSUB_PRESET", "veryfast"), "x264 preset")
	tune := flag.String("tune", envOr("HARDSUB_TUNE", "animation"), "x264 tune")
	crf := flag.Int("crf", 20, "x264 CRF")
	threads := flag.Int("threads", 0, "encoder threads (0 = ffmpeg decides)")
	flag.Parse()
	if *in == "" || *sub == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}

	data, err := os.ReadFile(*sub)
	if err != nil {
		log.Fatal(err)
	}
	events, err := subs.Parse(filepath.Base(*sub), data)
	if err != nil {
		log.Fatalf("parse %s: %v", *sub, err)
	}
	if len(events) == 0 {
		log.Fatalf("%s has no lines", *sub)
	}

	ass := *out + ".ass"
	if err := os.WriteFile(ass, []byte(subs.WriteASS(events)), 0o644); err != nil {
		log.Fatal(err)
	}
	defer os.Remove(ass)

	start := time.Now()
	last := -1
	err = subs.Burn(context.Background(), *in, ass, *out, subs.BurnOptions{
		AudioLang: *audio, Preset: *preset, Tune: *tune, CRF: *crf, Threads: *threads,
	}, func(f float64) {
		if p := int(f * 10); p != last {
			last = p
			fmt.Printf("  %d%% (%s)\n", p*10, time.Since(start).Round(time.Second))
		}
	})
	if err != nil {
		// a half-written file must not be mistaken for a finished one
		_ = os.Remove(*out)
		log.Fatalf("burn: %v", err)
	}
	fmt.Printf("done: %s, %d lines, %s\n", *out, len(events), time.Since(start).Round(time.Second))
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
