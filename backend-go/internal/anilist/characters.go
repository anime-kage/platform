package anilist

import "strings"

// CharacterImageByMal finds a character's picture on AniList, for when MAL's
// is gone and Jikan cannot say what replaced it.
//
// AniList does not know MAL's character ids, so the character is found by name
// and accepted only if it appears in one of the given series (MAL ids, every
// season of the franchise: a character filed under Season 2 here may only be
// listed under Season 1 there). Two characters called Miyu Suzuki exist, in
// different series. AniList's placeholder portrait counts as no picture.
//
// Returns "" (not an error) when nothing matches.
func (c *Client) CharacterImageByMal(name string, animeMalIDs map[int]bool) (string, error) {
	const q = `query($s: String) {
  Page(perPage: 10) {
    characters(search: $s) {
      image { large }
      media(type: ANIME, perPage: 25) { nodes { idMal } }
    }
  }
}`
	var resp struct {
		Data struct {
			Page struct {
				Characters []struct {
					Image struct {
						Large string `json:"large"`
					} `json:"image"`
					Media struct {
						Nodes []struct {
							IDMal *int `json:"idMal"`
						} `json:"nodes"`
					} `json:"media"`
				} `json:"characters"`
			} `json:"Page"`
		} `json:"data"`
	}
	if err := c.query(q, map[string]any{"s": name}, &resp); err != nil {
		return "", err
	}
	for _, ch := range resp.Data.Page.Characters {
		img := strings.TrimSpace(ch.Image.Large)
		if img == "" || strings.HasSuffix(img, "/default.jpg") {
			continue
		}
		for _, m := range ch.Media.Nodes {
			if m.IDMal != nil && animeMalIDs[*m.IDMal] {
				return img, nil
			}
		}
	}
	return "", nil
}
