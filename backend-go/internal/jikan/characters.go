package jikan

import (
	"fmt"
	"strings"
)

// CharacterImage is the picture MAL currently shows for a character.
//
// MAL gives a character's picture a new address whenever it is replaced and
// deletes the old file, so an address saved at import time can start answering
// 404 months later (Miyu Suzuki, 27 Sep 2026). This asks for the current one.
func (c *Client) CharacterImage(malCharID int) (string, error) {
	var resp struct {
		Data struct {
			MalID  int `json:"mal_id"`
			Images struct {
				JPG struct {
					ImageURL string `json:"image_url"`
				} `json:"jpg"`
			} `json:"images"`
		} `json:"data"`
	}
	if err := c.get(fmt.Sprintf("/characters/%d", malCharID), &resp); err != nil {
		return "", err
	}
	img := strings.TrimSpace(resp.Data.Images.JPG.ImageURL)
	if resp.Data.MalID == 0 || img == "" {
		return "", fmt.Errorf("character %d: %w", malCharID, ErrEmptyPayload)
	}
	return img, nil
}
