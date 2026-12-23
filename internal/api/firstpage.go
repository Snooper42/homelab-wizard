package api

import (
	"context"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/sso"
)

// firstAsk is how long Pocket ID may take to say who has an account.
const firstAsk = 700 * time.Millisecond

// hasAccount are the Pocket IDs, by address, seen with an account: once one
// is made, it isn't asked about again.
var hasAccount sync.Map

// firstPage is the page to open an app at in place of its own first one:
// Pocket ID's /setup, where the first account is made, while nobody has one.
// Its sign-in page takes passkeys alone, so a new one only went round (the
// owner, Dec 23). "" when there is none, or it can't say.
func firstPage(ctx context.Context, s AppStatus, env map[string]string) string {
	key := env["POCKET_ID_API_KEY"]
	if s.ID != "pocket-id" || s.State != "running" || s.URL == "" || key == "" {
		return ""
	}
	if _, ok := hasAccount.Load(s.URL); ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, firstAsk)
	defer cancel()
	users, err := sso.NewPocketID(s.URL, key).Users(ctx)
	if err != nil {
		return ""
	}
	if len(users) > 0 {
		hasAccount.Store(s.URL, true)
		return ""
	}
	return sso.SetupPage
}
