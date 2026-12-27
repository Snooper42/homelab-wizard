package main

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/applist"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
)

var budget = docker.FakeContainer{Name: "homelab_budget_tracker-moneymatter-frontend-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_budget_tracker", Service: "moneymatter-frontend"}

// optional: whether the catalog, read anew, has the app as one to add.
func optional(t *testing.T, root, id string) bool {
	t.Helper()
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := c.Get(id)
	if !ok {
		t.Fatalf("no %s in the catalog", id)
	}
	return a.Optional()
}

// A standard app taken out on purpose is one to add from then on: not
// missing on Home, not in Fix it, and not brought back by the watchdog (the
// owner, Dec 27: Fix it installed MoneyMatter again). Starting it undoes that.
func TestARemovedStandardAppStaysRemoved(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{budget})
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	if optional(t, root, budget.Service) {
		t.Fatal("MoneyMatter is optional already: this test needs a standard app")
	}
	homelabCmd(t, root, "", "watchdog")
	if out, code := homelabCmd(t, root, "", "remove", budget.Service, "--apply"); code != 0 {
		t.Fatalf("remove exit %d:\n%s", code, out)
	}
	if !optional(t, root, budget.Service) {
		t.Fatal("a removed app still counts as standard")
	}

	calls := clitest.FakeDocker(t, nil)
	if out, _ := homelabCmd(t, root, "", "--json", "status"); strings.Contains(out, `"`+budget.Service+`"`) {
		t.Errorf("status still lists it:\n%s", out)
	}
	homelabCmd(t, root, "", "watchdog")
	homelabCmd(t, root, "", "watchdog")
	homelabCmd(t, root, "", "fix", "--apply")
	for _, l := range strings.Split(clitest.ReadCalls(t, calls), "\n") {
		if strings.Contains(l, "up --detach") && strings.Contains(l, budget.Service) {
			t.Errorf("something put it back: %s", l)
		}
	}

	clitest.FakeDocker(t, []docker.FakeContainer{budget})
	if out, code := homelabCmd(t, root, "", "start", budget.Service); code != 0 {
		t.Fatalf("start exit %d:\n%s", code, out)
	}
	if optional(t, root, budget.Service) {
		t.Error("started again, it still counts as removed")
	}
}

// Installing a removed app takes it off the list too.
func TestInstallingARemovedAppUndoesTheRemoval(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	if err := applist.Removed.Set(root, budget.Service, true); err != nil {
		t.Fatal(err)
	}
	homelabCmd(t, root, "", "install", budget.Service, "--yes")
	if left := applist.Removed.Load(root, nil); slices.Contains(left, budget.Service) {
		t.Errorf("still on the removed list after an install: %v", left)
	}
}

// One removed by an older version, which kept only the history's line, is
// known at the watchdog's next look; one that went by itself still alerts.
func TestAnOlderRemovalIsReadFromTheHistory(t *testing.T) {
	clitest.FakeDocker(t, nil)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	out, _ := homelabCmd(t, root, "", "watchdog")
	if !strings.Contains(out, budget.Service) {
		t.Fatalf("a standard app gone by itself isn't said:\n%s", out)
	}
	if _, err := os.Stat(applist.Removed.Path(root)); err == nil {
		t.Fatal("it was taken for removed")
	}
	db, err := history.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Add(history.Entry{At: time.Now(), Kind: "remove", App: budget.Service, Who: history.ThisComputer, Text: "Removed MoneyMatter (its data is kept)"}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if out, _ = homelabCmd(t, root, "", "watchdog"); strings.Contains(out, budget.Service+":") {
		t.Errorf("still said to be down:\n%s", out)
	}
	if !optional(t, root, budget.Service) {
		t.Error("the older removal wasn't kept")
	}
}

// Removing an app takes its own helpers with it, once nothing else here needs
// them: MoneyMatter's server, database and cache kept running, for nothing.
func TestRemovingAnAppTakesItsHelpers(t *testing.T) {
	part := func(id string) docker.FakeContainer {
		return docker.FakeContainer{Name: "homelab_budget_tracker-" + id + "-1", Image: "x", Running: true, Health: "healthy", Project: "homelab_budget_tracker", Service: id}
	}
	helpers := []string{"moneymatter-backend", "moneymatter-db", "moneymatter-redis", "moneymatter-rates"}
	all := []docker.FakeContainer{budget, {Name: "homelab_finance-wallos-1", Image: "x", Running: true, Project: "homelab_finance", Service: "wallos"}}
	for _, id := range helpers {
		all = append(all, part(id))
	}
	calls := clitest.FakeDocker(t, all)
	root, _ := clitest.RepoCopy(t, "UPDATES_PAUSED=true", "TUNNEL_TOKEN=")
	if out, code := homelabCmd(t, root, "", "remove", budget.Service, "--apply"); code != 0 {
		t.Fatalf("remove exit %d:\n%s", code, out)
	}
	var gone string
	for _, l := range strings.Split(clitest.ReadCalls(t, calls), "\n") {
		if strings.Contains(l, " rm ") {
			gone += l
		}
	}
	for _, id := range append([]string{budget.Service}, helpers...) {
		if !strings.Contains(gone, id) {
			t.Errorf("%s was left: %s", id, gone)
		}
		if !optional(t, root, id) {
			t.Errorf("%s would be put back", id)
		}
	}
	if strings.Contains(gone, "wallos") || strings.Contains(gone, "--volumes") || strings.Contains(gone, " -v") {
		t.Errorf("it took more than that: %s", gone)
	}
	db, err := history.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.List(history.Filter{Limit: 20})
	db.Close()
	if err != nil || len(rows) != 1 || rows[0].App != budget.Service {
		t.Errorf("history: %+v, %v", rows, err)
	}

	// Started again, none of them counts as removed.
	if out, code := homelabCmd(t, root, "", "start", budget.Service); code != 0 {
		t.Fatalf("start exit %d:\n%s", code, out)
	}
	if left := applist.Removed.Load(root, nil); len(left) != 0 {
		t.Errorf("still on the removed list: %v", left)
	}
}
