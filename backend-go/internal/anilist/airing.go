package anilist

import (
	"fmt"
	"time"
)

// NextAiring answers a series' next episode and when it airs, by MAL id; ok
// is false when AniList has no date for it (finished, or not scheduled yet).
// The automatic pipeline uses it to put a series on the programme before its
// first episode is out, when there is no earlier upload to count a week from.
func (c *Client) NextAiring(malID int) (episode int, at time.Time, ok bool, err error) {
	var res struct {
		Data struct {
			Media *struct {
				NextAiringEpisode *struct {
					Episode  int   `json:"episode"`
					AiringAt int64 `json:"airingAt"`
				} `json:"nextAiringEpisode"`
			} `json:"Media"`
		} `json:"data"`
	}
	gql := `query ($id: Int) { Media(idMal: $id, type: ANIME) { nextAiringEpisode { episode airingAt } } }`
	if err := c.query(gql, map[string]any{"id": malID}, &res); err != nil {
		return 0, time.Time{}, false, fmt.Errorf("anilist: next airing %d: %w", malID, err)
	}
	m := res.Data.Media
	if m == nil || m.NextAiringEpisode == nil || m.NextAiringEpisode.AiringAt == 0 {
		return 0, time.Time{}, false, nil
	}
	return m.NextAiringEpisode.Episode, time.Unix(m.NextAiringEpisode.AiringAt, 0), true, nil
}
