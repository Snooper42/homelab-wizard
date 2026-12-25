package mediacmd

// What's asked for in SeerrNG is finished once ChaptarrNG has it. Library moves each book out of ChaptarrNG's folder and
// into Books within minutes, which neither of them expects:
//
//   - ChaptarrNG would look for the book again, and download it a second time. So one it has taken is no longer looked
//     for (its own setting for that did nothing here, 0.9.1096).
//   - SeerrNG calls a request done when it sees every file at once: with the audiobook days after the book, never. So it
//     is told, once each part asked for has arrived since.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

type bookAsked struct {
	Type    string    `json:"type"`
	Created time.Time `json:"createdAt"`
	Format  string    `json:"bookFormat"` // ebook, audiobook, both
	Media   struct {
		ID        int  `json:"id"`
		Book      *int `json:"externalServiceId"` // ChaptarrNG's numbers
		Audiobook *int `json:"audiobookExternalServiceId"`
	} `json:"media"`
}

// arrived is whether every part asked for was taken since it was asked; taken is when each book last was.
func (r bookAsked) arrived(taken map[int]time.Time) bool {
	has := func(id *int) bool { return id != nil && taken[*id].After(r.Created) }
	switch r.Format {
	case "ebook":
		return has(r.Media.Book)
	case "audiobook":
		return has(r.Media.Audiobook)
	case "both":
		return has(r.Media.Book) && has(r.Media.Audiobook)
	}
	return false
}

// tendBooks is SeerrNG's part of homelab media requests, every minute.
func (h *Cmd) tendBooks(ctx context.Context, now time.Time) error {
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return nil // Docker isn't up: next minute
	}
	return tendBooksIn(ctx, apps, now, func(s string) { h.UI.Info("%s", s) })
}

func tendBooksIn(ctx context.Context, apps map[string]wiring.App, now time.Time, say func(string)) error {
	arr, ok := apps["chaptarrng"]
	if !ok {
		return nil
	}
	key := arrKey(arr.ConfigDir)
	if key == "" || arr.URL == "" {
		return nil
	}
	client := &http.Client{Timeout: 20 * time.Second}
	var past struct {
		Records []struct {
			BookID int       `json:"bookId"`
			Type   string    `json:"eventType"`
			Date   time.Time `json:"date"`
			Book   struct {
				Title     string `json:"title"`
				Monitored bool   `json:"monitored"`
			} `json:"book"`
		} `json:"records"`
	}
	if err := arrGet(ctx, client, arr.URL, "/api/v1/history?page=1&pageSize=200&sortKey=date&sortDirection=descending&includeBook=true", key, &past); err != nil {
		return nil // starting
	}
	taken := map[int]time.Time{}
	seen := map[int]bool{}
	var done []int
	for _, e := range past.Records { // the newest first
		if e.Type != "bookFileImported" && e.Type != "grabbed" {
			continue
		}
		if e.Type == "bookFileImported" && e.Date.After(taken[e.BookID]) {
			taken[e.BookID] = e.Date
		}
		// The last thing that happened to it is that it was taken. A day at most: asked for again later, it is wanted.
		if !seen[e.BookID] && e.Type == "bookFileImported" && e.Book.Monitored && now.Sub(e.Date) < 24*time.Hour {
			done = append(done, e.BookID)
		}
		seen[e.BookID] = true
	}
	if len(done) > 0 {
		body, _ := json.Marshal(map[string]any{"bookIds": done, "monitored": false})
		if err := arrSend(ctx, client, http.MethodPut, strings.TrimRight(arr.URL, "/")+"/api/v1/book/monitor", key, string(body)); err != nil {
			return fmt.Errorf("ChaptarrNG still looks for %d books it has: %w", len(done), err)
		}
	}

	page, ok := apps["seerrng"]
	if !ok {
		return nil
	}
	pageKey := seerrKey(page.ConfigDir)
	if pageKey == "" || page.URL == "" {
		return nil
	}
	var asked struct {
		Results []bookAsked `json:"results"`
	}
	if err := arrGet(ctx, client, page.URL, "/api/v1/request?take=100&sort=added&filter=processing", pageKey, &asked); err != nil {
		return nil
	}
	for _, r := range asked.Results {
		if r.Type != "book" || !r.arrived(taken) {
			continue
		}
		if err := arrPost(ctx, client, fmt.Sprintf("%s/api/v1/media/%d/available", strings.TrimRight(page.URL, "/"), r.Media.ID), pageKey, "{}"); err != nil {
			return fmt.Errorf("SeerrNG couldn't be told a book has arrived: %w", err)
		}
		say("SeerrNG: a book someone asked for has arrived")
	}
	return nil
}
