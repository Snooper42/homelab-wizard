package wiring

import (
	"context"
	"errors"
	"net/http"
)

// ErrNeedleSignIn: DroppedNeedle doesn't take the login in .env, or there
// is none.
var ErrNeedleSignIn = errors.New("DroppedNeedle doesn't take the sign-in in .env")

// NeedleAgain has DroppedNeedle (running) try again what it has given up
// on, and is how many. It chooses them (3.4, retry-all-failed): never one
// it will try again by itself, one whose files wait for an answer, or one
// cancelled or cleared by hand.
func NeedleAgain(ctx context.Context, client *http.Client, app App, env map[string]string) (int, error) {
	w := &Wirer{Apps: map[string]App{"droppedneedle": app}, Env: env, HTTP: client}
	if env["DROPPEDNEEDLE_PASSWORD"] == "" {
		return 0, ErrNeedleSignIn
	}
	var in struct {
		Token string `json:"token"`
	}
	err := w.needleSend(ctx, "", http.MethodPost, "/api/v3/auth/login", map[string]string{"username": w.needleUser(), "password": env["DROPPEDNEEDLE_PASSWORD"], "transport": "bearer"}, &in)
	var se *statusError
	if errors.As(err, &se) && (se.code == http.StatusUnauthorized || se.code == http.StatusForbidden || se.code == http.StatusTooManyRequests) {
		return 0, ErrNeedleSignIn
	}
	if err != nil {
		return 0, err
	}
	w.needleToken = in.Token
	var out struct {
		Retried int `json:"retried"`
	}
	err = w.needleCall(ctx, http.MethodPost, "/api/v3/downloads/retry-all-failed", nil, &out)
	return out.Retried, err
}
