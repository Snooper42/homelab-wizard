package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/ask"
	"github.com/Snooper42/homelab-wizard/internal/companion"
)

var errAskWall = errors.New("a wall screen can't ask: use a phone or the computer")

// phoneAsk are the Ask box's calls (app/ask.go). A member may ask, about
// the money their own phone has; the key, the cost and the limit are the
// owner's. A phone without Finances can't ask: it has no money to ask
// about, and each question costs. A wall screen may do neither: anyone
// walking past could.
func (h *Cmd) phoneAsk() map[string]companion.Method {
	box := ask.Box{Root: h.Root}
	wall := func(ctx context.Context) bool { d, ok := companion.Caller(ctx); return ok && d.Kiosk }
	return map[string]companion.Method{
		"AskState": phoneMember(phoneRead(func(ctx context.Context, _ []json.RawMessage) (any, error) {
			if wall(ctx) {
				return ask.State{}, nil
			}
			_, isMember, err := h.member(ctx)
			if err != nil {
				return nil, err
			}
			st := box.Look(ctx, time.Now())
			if isMember {
				return ask.State{With: st.With, Name: st.Name}, nil
			}
			return st, nil
		})),
		// Answered by a company or a model on this machine: longer than a read.
		"Ask": phoneMember(companion.Method{Finances: companion.FinancesView, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var question string
			var categories []string
			if len(args) < 2 || json.Unmarshal(args[0], &question) != nil || json.Unmarshal(args[1], &categories) != nil {
				return nil, nil, errors.New("Ask takes a question and the categories' names")
			}
			if wall(ctx) {
				return nil, nil, errAskWall
			}
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			q, err := box.Ask(ctx, question, categories, time.Now())
			return q, nil, err
		}}),
		"SetAsk": {Change: true, Private: true, Call: func(ctx context.Context, args []json.RawMessage) (any, []string, error) {
			var set ask.Set
			if len(args) < 1 || json.Unmarshal(args[0], &set) != nil {
				return nil, nil, errors.New("SetAsk takes what to change")
			}
			ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			defer cancel()
			st, err := box.Change(ctx, set, time.Now())
			return st, nil, err
		}},
	}
}
