package handler

import (
	"testing"
	"time"

	"animekage/backend/internal/repo"
)

func TestAutoTakes(t *testing.T) {
	twelve := 12
	f := &repo.AutoFeed{NextEpisode: 5, AnimeEpisodes: &twelve}
	now := time.Now()
	for _, c := range []struct {
		ep   int
		at   time.Time
		want bool
	}{
		{5, now, true},
		{12, now, true},
		{4, now, false},  // before the starting point
		{13, now, false}, // past the season's 12: another season
		{6, now.Add(-11 * 24 * time.Hour), false}, // an old upload
	} {
		if got := autoTakes(f, c.ep, c.at); got != c.want {
			t.Errorf("autoTakes(ep %d, %s) = %v, want %v", c.ep, c.at.Format(time.DateOnly), got, c.want)
		}
	}
	// no episode count from MAL (a long runner): no end to the season
	if !autoTakes(&repo.AutoFeed{NextEpisode: 1}, 1215, now) {
		t.Error("an open-ended series must be taken")
	}
}

func TestFileTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Steel Ball Run: JoJo no Kimyou na Bouken": "Steel-Ball-Run-JoJo-no-Kimyou-na-Bouken",
		"Yani Neko":               "Yani-Neko",
		"[Oshi no Ko] 2nd Season": "Oshi-no-Ko-2nd-Season",
	} {
		if got := fileTitle(in); got != want {
			t.Errorf("fileTitle(%q) = %q, want %q", in, got, want)
		}
	}
	if got := fileSlug("Meitantei Conan"); got != "meitantei-conan" {
		t.Errorf("fileSlug = %q", got)
	}
}

func TestSlotDay(t *testing.T) {
	// 22:30 UTC on 10 Oct is 01:30 on 11 Oct in Romania (summer time): the 11th
	at := time.Date(2026, 10, 10, 22, 30, 0, 0, time.UTC)
	got := slotDay(at).In(romania)
	if got.Day() != 11 || got.Hour() != 12 {
		t.Fatalf("slotDay(%s) = %s, want noon on the 11th", at, got)
	}
	// SubsPlease's usual 11:30 UTC lands on the same day
	if d := slotDay(time.Date(2026, 10, 10, 11, 30, 0, 0, time.UTC)).In(romania); d.Day() != 10 {
		t.Fatalf("got %s", d)
	}
}

func TestNextCheck(t *testing.T) {
	last := time.Date(2026, 10, 3, 11, 30, 0, 0, time.UTC) // ep out Saturday 11:30
	due := last.Add(autoWeek)
	for _, c := range []struct {
		name    string
		now     time.Time
		latest  int
		waiting bool
		want    time.Time
	}{
		{"mid-week: every 6 hours", last.Add(24 * time.Hour), 5, false, last.Add(30 * time.Hour)},
		{"close to due: wake an hour early", due.Add(-3 * time.Hour), 5, false, due.Add(-time.Hour)},
		{"due: every 10 minutes", due.Add(-30 * time.Minute), 5, false, due.Add(-20 * time.Minute)},
		{"late: still every 10 minutes", due.Add(24 * time.Hour), 5, false, due.Add(24*time.Hour + 10*time.Minute)},
		{"two days late: back to 6 hours", due.Add(50 * time.Hour), 5, false, due.Add(56 * time.Hour)},
		{"waiting for seeders: 10 minutes", last.Add(time.Hour), 5, true, last.Add(70 * time.Minute)},
		{"nothing seen yet: hourly", last, 0, false, last.Add(time.Hour)},
	} {
		if got := nextCheck(c.now, c.latest, last, c.waiting); !got.Equal(c.want) {
			t.Errorf("%s: nextCheck = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestFreeBytes(t *testing.T) {
	free, err := freeBytes(t.TempDir())
	if err != nil || free == 0 {
		t.Fatalf("freeBytes = %d, %v", free, err)
	}
	if _, err := freeBytes("/no/such/dir"); err == nil {
		t.Fatal("a missing directory must be an error, not 0 bytes free")
	}
}

func TestFirstFFmpegLine(t *testing.T) {
	err := "ffmpeg burn: exit status 234: [aac @ 0xe68fbe11e860] Unsupported channel layout \"6 channels\"\n[aost#0:1/aac @ 0xe68fc04ee5c0] Error while opening encoder"
	if got := firstFFmpegLine(err); got != `Unsupported channel layout "6 channels"` {
		t.Fatalf("got %q", got)
	}
	if got := firstFFmpegLine("ffmpeg burn: exit status 1: "); got != "" {
		t.Fatalf("empty detail: %q", got)
	}
}

func TestSeasonMatches(t *testing.T) {
	open := &repo.AutoFeed{Season: 2, Query: "Cyberpunk Edgerunners 1080p"}
	group := &repo.AutoFeed{Season: 2, Query: "[SubsPlease] Tensei Shitara Ken Deshita S2 (1080p)"}
	off := &repo.AutoFeed{Season: 0, Query: "Anything 1080p"}
	for _, c := range []struct {
		f     *repo.AutoFeed
		title string
		want  bool
	}{
		{open, "Cyberpunk Edgerunners - S01E01 (WEB 1080p) [ENG]", false}, // the October 2026 case
		{open, "[ToonsHub] Cyberpunk Edgerunners S02E01 1080p NF WEB-DL", true},
		{open, "Cyberpunk Edgerunners - 01 (1080p)", false}, // no group, no season: not trusted
		{group, "[SubsPlease] Tensei Shitara Ken Deshita S2 - 03 (1080p)", true},
		{group, "[SubsPlease] Kusuriya no Hitorigoto - 51 (1080p)", true}, // a group's own numbering
		{group, "[Someone] Tensei Shitara Ken Deshita S01E03", false},
		{off, "Show S01E01", true},
	} {
		if got := seasonMatches(c.f, c.title); got != c.want {
			t.Errorf("seasonMatches(%q, %q) = %v, want %v", c.f.Query, c.title, got, c.want)
		}
	}
}

func TestRetryDelay(t *testing.T) {
	want := []time.Duration{0, 5 * time.Minute, 10 * time.Minute, 20 * time.Minute, 40 * time.Minute, time.Hour, time.Hour}
	for n, w := range want {
		if got := retryDelay("uploading", n); got != w {
			t.Errorf("retryDelay(uploading, %d) = %s, want %s", n, got, w)
		}
	}
	if retryDelay("burning", 2) != 0 || maxAttempts("burning") != autoMaxAttempts || maxAttempts("uploading") != uploadAttempts {
		t.Fatal("other steps keep retrying on the next pass, three times")
	}
}
