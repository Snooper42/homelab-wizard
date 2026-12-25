package wiring

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

// BookAsks is what's asked for in ReadMeABook and not found yet.
type BookAsks struct {
	Waiting int
	Last    time.Time // when the last of them was made
}

// ErrBookSignIn: ReadMeABook doesn't take the login in .env, or there is
// none. Asked over and over, it would lock the account's sign-in.
var ErrBookSignIn = errors.New("ReadMeABook doesn't take the sign-in in .env")

// BooksAsked reads them from ReadMeABook (running), and gives the search
// that looks for them again: its own nightly job, now.
func BooksAsked(ctx context.Context, client *http.Client, app App, env map[string]string) (BookAsks, func(context.Context) error, error) {
	w := &Wirer{Apps: map[string]App{bookID: app}, Env: env, HTTP: client}
	if env["READMEABOOK_PASSWORD"] == "" {
		return BookAsks{}, nil, ErrBookSignIn
	}
	var in struct {
		AccessToken string `json:"accessToken"`
	}
	err := w.bookSend(ctx, "", http.MethodPost, "/api/auth/admin/login", map[string]string{"username": w.bookUser(), "password": env["READMEABOOK_PASSWORD"]}, &in)
	var se *statusError
	if errors.As(err, &se) && (se.code == http.StatusUnauthorized || se.code == http.StatusForbidden || se.code == http.StatusTooManyRequests) {
		return BookAsks{}, nil, ErrBookSignIn
	}
	if err != nil {
		return BookAsks{}, nil, err
	}
	w.bookToken = in.AccessToken
	var page struct {
		Requests []struct {
			Created time.Time `json:"createdAt"`
		} `json:"requests"`
	}
	if err := w.bookCall(ctx, http.MethodGet, "/api/requests?status=awaiting_search&take=100", nil, &page); err != nil {
		return BookAsks{}, nil, err
	}
	asks := BookAsks{Waiting: len(page.Requests)}
	for _, r := range page.Requests {
		if r.Created.After(asks.Last) {
			asks.Last = r.Created
		}
	}
	return asks, w.bookLookAgain, nil
}

func (w *Wirer) bookLookAgain(ctx context.Context) error {
	var got struct {
		Jobs []struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"jobs"`
	}
	if err := w.bookCall(ctx, http.MethodGet, "/api/admin/jobs", nil, &got); err != nil {
		return err
	}
	for _, j := range got.Jobs {
		if j.Type == "retry_missing_torrents" {
			return w.bookCall(ctx, http.MethodPost, "/api/admin/jobs/"+url.PathEscape(j.ID)+"/trigger", nil, nil)
		}
	}
	return errors.New("ReadMeABook has no job that looks for missing books again")
}
