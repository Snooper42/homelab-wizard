package people

import (
	"errors"
	"fmt"
	"strings"
)

// Args is homelab person's arguments for what Settings › People asks:
// "add" (with email and the apps they use, none meaning every household
// app), "welcome", "password" or "remove", "apps" (picks are the apps, none
// meaning all), "share" (picks are bills, subscriptions, budgets) and
// "until" (one pick: 7d, a day such as 2027-01-09, or never).
func Args(action, name, email string, picks []string) ([]string, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("who?")
	}
	for _, s := range append([]string{name, email}, picks...) {
		if strings.HasPrefix(s, "-") {
			return nil, errors.New("a name or an address, not a flag")
		}
	}
	args := []string{"person", action, name}
	switch action {
	case "add":
		if email != "" {
			args = append(args, "--email", email)
		}
		// When a guest's access ends comes with the apps, as until=7d: one
		// command, so nobody is added without the end that was picked.
		var apps []string
		for _, p := range picks {
			if when, ok := strings.CutPrefix(p, "until="); ok {
				args = append(args, "--until", when)
				continue
			}
			apps = append(apps, p)
		}
		if len(apps) > 0 {
			args = append(args, "--apps", strings.Join(apps, ","))
		}
	case "apps":
		if len(picks) == 0 {
			return append(args, "--all"), nil
		}
		return append(args, strings.Join(picks, ",")), nil
	case "share":
		if len(picks) == 0 {
			picks = []string{"none"}
		}
		return append(args, strings.Join(picks, ",")), nil
	case "until":
		if len(picks) != 1 {
			return nil, errors.New("until when?")
		}
		return append(args, picks[0]), nil
	case "welcome":
		return args, nil
	case "remove", "password":
	default:
		return nil, fmt.Errorf("unknown action %q", action)
	}
	return append(args, "--apply"), nil
}

// Member is the active person with this username.
func Member(root, username string) (Person, error) {
	list, err := Load(Path(root))
	if err != nil {
		return Person{}, err
	}
	for _, p := range list {
		if p.Username == username && p.Active() && Valid(username) {
			return p, nil
		}
	}
	return Person{}, errors.New("they are not in the household")
}
