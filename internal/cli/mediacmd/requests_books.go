package mediacmd

// What's asked for in SeerrNG is finished once ChaptarrNG has it. Library moves each book out of ChaptarrNG's folder and
// into Books within minutes, which neither of them expects:
//
//   - ChaptarrNG would look for the book again, and download it a second time. So one it has taken is no longer looked
//     for (its own setting for that did nothing here, 0.9.1096). Once for each time it was taken, up to booksBack ago, so
//     that a day with the computer off misses none, and one asked for again since, in either, stays wanted.
//   - SeerrNG calls a request done when it sees every file at once: with the audiobook days after the book, never. So it
//     is told, once each part asked for has arrived since.
//
// The history is long, and each line comes with its book: it is read in full when a book has come, and once an hour.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// booksBack is how long after a book was taken ChaptarrNG may still be told to stop looking for it.
const booksBack = 30 * 24 * time.Hour

// booksEvery is how often it is all read with no book taken: for a request that came, or was changed, after its book.
const booksEvery = time.Hour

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

// again is whether this asks for a book since it was taken.
func (r bookAsked) again(book int, at time.Time) bool {
	is := func(id *int) bool { return id != nil && *id == book }
	return r.Type == "book" && r.Created.After(at) && (is(r.Media.Book) || is(r.Media.Audiobook))
}

// tendBooks is SeerrNG's part of homelab media requests, every minute.
func (h *Cmd) tendBooks(ctx context.Context, now time.Time) error {
	apps, _, err := h.arrRunning(ctx)
	if err != nil {
		return nil // Docker isn't up: next minute
	}
	rec := loadRequests(h.Root)
	if !booksDue(ctx, apps["chaptarrng"], rec.BooksRead, now) {
		return nil
	}
	told, all, err := tendBooksIn(ctx, apps, rec.Books, now, func(s string) { h.UI.Info("%s", s) })
	if !all && maps.Equal(told, rec.Books) {
		return err
	}
	rec.Books = told
	if all {
		rec.BooksRead = now
	}
	return errors.Join(err, rec.save(h.Root))
}

// booksDue is whether ChaptarrNG's history is to be read in full: a book was taken since last, or that is long ago. Asked
// without the books, it is a line for each thing that happened since, most minutes none.
func booksDue(ctx context.Context, arr wiring.App, last, now time.Time) bool {
	key := arrKey(arr.ConfigDir)
	if key == "" || arr.URL == "" {
		return false
	}
	if since := now.Sub(last); since < 0 || since >= booksEvery {
		return true
	}
	type event struct {
		Type string `json:"eventType"`
	}
	var events []event
	// From a little before, for a line written while it was last read.
	err := arrGet(ctx, &http.Client{Timeout: 20 * time.Second}, arr.URL, "/api/v1/history/since?date="+last.Add(-time.Minute).UTC().Format(time.RFC3339), key, &events)
	return err != nil || slices.ContainsFunc(events, func(e event) bool { return e.Type == "bookFileImported" })
}

// tendBooksIn gives back told, when each book ChaptarrNG was told to stop looking for had been taken, with today's; and
// whether all of it was read and seen to.
func tendBooksIn(ctx context.Context, apps map[string]wiring.App, told map[int]time.Time, now time.Time, say func(string)) (map[int]time.Time, bool, error) {
	arr, ok := apps["chaptarrng"]
	if !ok {
		return told, false, nil
	}
	key := arrKey(arr.ConfigDir)
	if key == "" || arr.URL == "" {
		return told, false, nil
	}
	client := &http.Client{Timeout: 20 * time.Second}
	// What SeerrNG still waits for: a book asked for again since it was taken is wanted.
	var asked struct {
		Results []bookAsked `json:"results"`
	}
	page, there := apps["seerrng"]
	pageKey, read := "", false
	if there {
		pageKey = seerrKey(page.ConfigDir)
		read = pageKey != "" && page.URL != "" && arrGet(ctx, client, page.URL, "/api/v1/request?take=100&sort=added&filter=processing", pageKey, &asked) == nil
	}
	if there && !read {
		return told, false, nil // whether a book was asked for again can't be told: later
	}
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
	if err := arrGet(ctx, client, arr.URL, "/api/v1/history?page=1&pageSize=1000&sortKey=date&sortDirection=descending&includeBook=true", key, &past); err != nil {
		return told, false, nil // starting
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
		// The last thing that happened to it is that it was taken, and it wasn't told so for this time yet.
		if !seen[e.BookID] && e.Type == "bookFileImported" && e.Book.Monitored && now.Sub(e.Date) < booksBack && !told[e.BookID].Equal(e.Date) &&
			!slices.ContainsFunc(asked.Results, func(r bookAsked) bool { return r.again(e.BookID, e.Date) }) {
			done = append(done, e.BookID)
		}
		seen[e.BookID] = true
	}
	next := map[int]time.Time{}
	for id, at := range told {
		if now.Sub(at) < booksBack {
			next[id] = at
		}
	}
	if len(done) > 0 {
		body, _ := json.Marshal(map[string]any{"bookIds": done, "monitored": false})
		if err := arrSend(ctx, client, http.MethodPut, strings.TrimRight(arr.URL, "/")+"/api/v1/book/monitor", key, string(body)); err != nil {
			return next, false, fmt.Errorf("ChaptarrNG still looks for %d books it has: %w", len(done), err)
		}
		for _, id := range done {
			next[id] = taken[id]
		}
	}

	for _, r := range asked.Results {
		if r.Type != "book" || !r.arrived(taken) {
			continue
		}
		if err := arrPost(ctx, client, fmt.Sprintf("%s/api/v1/media/%d/available", strings.TrimRight(page.URL, "/"), r.Media.ID), pageKey, "{}"); err != nil {
			return next, false, fmt.Errorf("SeerrNG couldn't be told a book has arrived: %w", err)
		}
		say("SeerrNG: a book someone asked for has arrived")
	}
	return next, true, nil
}
