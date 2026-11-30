package main

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"animekage/backend/internal/repo"
)

// runReleasePosts announces each release the team publishes in the releases
// channel: a card with the poster, the episode, who translated and verified it,
// and a button to the episode page.
//
// It reads the database once a minute rather than being told by the API, so the
// API needs no Discord token and a release published while the bot is down is
// still announced when it comes back (within two days, PendingReleasePosts).
func (b *bot) runReleasePosts(s *discordgo.Session) {
	if b.cfg.ReleasesChannelID == "" {
		return
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		posts, err := b.repo.PendingReleasePosts(ctx)
		if err != nil {
			slog.Error("releases: pending", "err", err)
		}
		for _, p := range posts {
			ok, err := b.repo.ClaimReleasePost(ctx, p.ID)
			if err != nil || !ok {
				continue
			}
			if _, err := s.ChannelMessageSendComplex(b.cfg.ReleasesChannelID, b.releaseCard(p)); err != nil {
				slog.Error("releases: post", "release", p.ID, "err", err)
				_ = b.repo.UnclaimReleasePost(ctx, p.ID) // try again next minute
				continue
			}
			slog.Info("releases: announced", "release", p.ID, "title", p.Title)
		}
		cancel()
		<-ticker.C
	}
}

func (b *bot) releaseCard(p repo.ReleasePost) *discordgo.MessageSend {
	ref := strconv.Itoa(p.TitleID)
	if p.Slug != nil && *p.Slug != "" {
		ref = *p.Slug
	}
	var what, link, action string
	if p.IsManga {
		num := ""
		if p.Chapter != nil {
			num = *p.Chapter
		}
		what = "Capitolul " + num
		link = fmt.Sprintf("%s/manga/%s/chapter/%s", b.cfg.PublicURL, ref, num)
		action = "Citește pe Anime-Kage"
	} else {
		num := 0
		if p.Episode != nil {
			num = *p.Episode
		}
		what = fmt.Sprintf("Episodul %d", num)
		link = fmt.Sprintf("%s/anime/%s/episode/%d", b.cfg.PublicURL, ref, num)
		action = "Vizionează pe Anime-Kage"
	}

	// The episode opens the text rather than sharing the title: a long series
	// name wraps, and "Frieren · " at the end of one line with "Episodul 2" on
	// the next read badly.
	first := "**" + what + "**"
	if p.EpisodeTitle != nil {
		first += ": *" + *p.EpisodeTitle + "*"
	}
	lines := []string{first, "", "Subtitrat în română de echipa Anime-Kage."}
	embed := &discordgo.MessageEmbed{
		Author:      &discordgo.MessageEmbedAuthor{Name: "Lansare nouă"},
		Title:       p.Title,
		URL:         link,
		Description: strings.Join(lines, "\n"),
		Color:       0x36abb3,
		Timestamp:   p.PublishedAt.Format(time.RFC3339),
		Footer:      &discordgo.MessageEmbedFooter{Text: "Anime-Kage"},
	}
	credits := []*discordgo.MessageEmbedField{}
	if p.Translator != nil {
		credits = append(credits, &discordgo.MessageEmbedField{Name: "Traducere", Value: *p.Translator, Inline: true})
	}
	if p.Verifier != nil {
		credits = append(credits, &discordgo.MessageEmbedField{Name: "Verificare", Value: *p.Verifier, Inline: true})
	}
	embed.Fields = credits
	// The poster sits in the corner, next to the title, so the series reads at a
	// glance. AniList banners are about 1900x400: alone they shrink to a thin
	// strip in Discord's narrow card, but under a poster they work as a band.
	if u := b.absURL(p.ImageURL); u != "" {
		embed.Thumbnail = &discordgo.MessageEmbedThumbnail{URL: u}
	}
	if u := b.absURL(p.BannerURL); u != "" {
		embed.Image = &discordgo.MessageEmbedImage{URL: u}
	}
	return &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{embed},
		Components: []discordgo.MessageComponent{discordgo.ActionsRow{Components: []discordgo.MessageComponent{
			discordgo.Button{Label: action, Style: discordgo.LinkButton, URL: link},
		}}},
	}
}

// absURL turns a stored image path into one Discord can fetch: our own uploads
// are stored as "/uploads/…".
func (b *bot) absURL(u *string) string {
	if u == nil || *u == "" {
		return ""
	}
	if strings.HasPrefix(*u, "/") {
		return b.cfg.PublicURL + *u
	}
	return *u
}
