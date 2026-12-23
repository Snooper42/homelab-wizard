package banksync

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/simplefin"
)

// Sync now: how it stands asks no bank; a read brings in what the daily one would, once; and nothing secret is in its answer.
func TestSyncNow(t *testing.T) {
	var down error
	root, banks := both(t, &down)
	n := bank(t, checkingOnly(), nil)
	ctx := context.Background()
	if q, err := SyncNow(ctx, root, banks, noon, false); err != nil || !q.On || q.Last != "" || *n != 0 {
		t.Errorf("how it stands: %+v %v, asked %d", q, err, *n)
	}
	q, err := SyncNow(ctx, root, banks, noon, true)
	if err != nil || q.Added != 3 || q.Again || q.Last != noon.Format(time.RFC3339) {
		t.Errorf("read: %+v %v", q, err)
	}
	b, _ := json.Marshal(q)
	for _, secret := range []string{link, "access-1", "plaid:C"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("it says %q", secret)
		}
	}
	if q, err := SyncNow(ctx, root, banks, noon.Add(time.Hour), true); err != nil || q.Added != 0 {
		t.Errorf("again: %+v %v", q, err)
	}
	// SimpleFIN stops letting it in: said, and Plaid's banks are read.
	refused := error(simplefin.ErrRefused)
	bank(t, nil, &refused)
	if q, _ := SyncNow(ctx, root, banks, noon.Add(2*time.Hour), true); !q.Again {
		t.Errorf("refused: %+v", q)
	}
	if q, err := SyncNow(ctx, t.TempDir(), Banks{}, noon, false); err != nil || q.On {
		t.Errorf("no bank: %+v %v", q, err)
	}
	// Connected, with none of its accounts matched to the plan's: not on, and said, so its setup is finished.
	if q, err := SyncNow(ctx, t.TempDir(), banks, noon, false); err != nil || q.On || !q.Unmatched {
		t.Errorf("connected, none matched: %+v %v", q, err)
	}
	if q, _ := SyncNow(ctx, t.TempDir(), Banks{}, noon, false); q.Unmatched {
		t.Errorf("no bank, accounts to match: %+v", q)
	}
	if _, err := SyncNow(ctx, t.TempDir(), Banks{}, noon, true); !errors.Is(err, ErrNotSet) {
		t.Errorf("no bank, read: %v", err)
	}
}
