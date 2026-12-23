package finance

import (
	"fmt"
	"strings"
)

// Reward is what a card gives back on a category, in percent; with no
// category, on everything else.
type Reward struct {
	Category string  `json:"category,omitempty"`
	Percent  float64 `json:"percent"`
}

// cleanRewards keeps a card's rewards, one for each category. No other
// account has any.
func cleanRewards(a *Account) error {
	had := a.Rewards
	a.Rewards = nil
	if a.Kind != Card {
		return nil
	}
	seen := map[string]bool{}
	for _, r := range had {
		r.Category = strings.TrimSpace(r.Category)
		if r.Percent < 0 || r.Percent > 100 {
			return fmt.Errorf("%s: a reward of %g%%", a.Name, r.Percent)
		}
		k := strings.ToLower(r.Category)
		if r.Percent == 0 || seen[k] {
			continue
		}
		seen[k] = true
		a.Rewards = append(a.Rewards, r)
	}
	return nil
}
