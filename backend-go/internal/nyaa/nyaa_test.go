package nyaa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEpisodeOf(t *testing.T) {
	for title, want := range map[string]int{
		"[SubsPlease] Chitose-kun wa Ramune Bin no Naka - 13.5 (1080p) [D53C2E1E].mkv": 0,
		"[Erai-raws] Show - 07.mkv":                              7,
		"[SubsPlease] Sakamoto Days - 05 (1080p) [ABCD1234].mkv": 5,
		"[SubsPlease] One Piece - 1145 (1080p) [ABCD1234].mkv":   1145,
		"[Erai-raws] Kusuriya no Hitorigoto - 12v2 [1080p].mkv":  12,
		"[Group] Some Show S02E07 1080p WEB-DL":                  7,
		"[SubsPlease] Sakamoto Days (01-11) (1080p) [Batch]":     0,
		"[Judas] Show - 01-12 (Batch)":                           0,
		"[SubsPlease] Some Movie (1080p)":                        0,
	} {
		if got := EpisodeOf(title); got != want {
			t.Errorf("EpisodeOf(%q) = %d, want %d", title, got, want)
		}
	}
}

func TestSearch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "[SubsPlease] Show (1080p)" || r.URL.Query().Get("page") != "rss" {
			t.Errorf("unexpected query %s", r.URL.RawQuery)
		}
		w.Write([]byte(`<?xml version="1.0"?><rss xmlns:nyaa="https://nyaa.si/xmlns/nyaa"><channel>
<item><title>[SubsPlease] Show - 02 (1080p) [B].mkv</title><link>https://nyaa.si/download/2.torrent</link><pubDate>Sat, 04 Oct 2026 15:31:03 -0000</pubDate><nyaa:seeders>412</nyaa:seeders></item>
<item><title>[SubsPlease] Show - 01 (1080p) [A].mkv</title><link>https://nyaa.si/download/1.torrent</link><pubDate>Sat, 27 Sep 2026 15:31:03 -0000</pubDate></item>
</channel></rss>`))
	}))
	defer srv.Close()
	Base = srv.URL
	items, err := Search(context.Background(), "[SubsPlease] Show (1080p)")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].TorrentURL != "https://nyaa.si/download/2.torrent" || EpisodeOf(items[0].Title) != 2 || items[1].Published.Day() != 27 || items[0].Seeders != 412 || items[1].Seeders != 0 {
		t.Fatalf("items = %+v", items)
	}
}

func TestIsDub(t *testing.T) {
	for title, want := range map[string]bool{
		"BLEACH.Thousand.Year.Blood.War.S04E06.THE.END.1080p.DSNP.WEB-DL.DUB.AAC2.0.H.264 [English Dub]":    true,
		"[SubsPlease] Bleach - Sennen Kessen-hen - Kashin-tan - 06 (1080p) [ABCD1234].mkv":                  false,
		"[ToonsHub] Blue Box S02E01 1080p NF WEB-DL DUAL DDP5.1 H.264 (Ao no Hako, Dual-Audio, Multi-Subs)": false,
		"[Erai-raws] Show - 03 [1080p][Multiple Subtitle][English Dubbed]":                                  true,
	} {
		if got := IsDub(title); got != want {
			t.Errorf("IsDub(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestSeasonOf(t *testing.T) {
	for title, want := range map[string]int{
		"Cyberpunk Edgerunners - S01E01 (WEB 1080p) [ENG]":                                     1,
		"[ToonsHub] Tokyo Revengers S04E02 1080p DSNP WEB-DL":                                  4,
		"[SubsPlease] Tensei Shitara Ken Deshita S2 - 02 (1080p) [B14BEF48].mkv":               2,
		"[Erai-raws] Ao no Hako Season 2 - 01 [1080p NF WEBRip HEVC EAC3][MultiSub][C7A0D4EE]": 2,
		"[Erai-raws] Koori no Jouheki 2nd Season - 02 [1080p NF WEBRip HEVC AAC][MultiSub]":    2,
		"[SubsPlease] Kusuriya no Hitorigoto - 50 (1080p) [ABCD].mkv":                          0,
		"[Erai-raws] Tokyo Revengers: Santen Sensou Hen - 02 [1080p DSNP WEB-DL AVC AAC]":      0,
		"[SubsPlease] Detective Conan - 1215 (1080p) [06ADA3D6].mkv":                           0,
	} {
		if got := SeasonOf(title); got != want {
			t.Errorf("SeasonOf(%q) = %d, want %d", title, got, want)
		}
	}
}
