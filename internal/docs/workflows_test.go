package docs

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Every action the workflows use is pinned to a commit (docs/Security.md,
// M1): a tag can be moved to other code, and the release workflow can
// write the builds that every copy's Update installs. Dependabot proposes
// new commits; a new step must arrive pinned too.
func TestWorkflowActionsArePinned(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	uses := regexp.MustCompile(`^\s*(?:-\s*)?uses:\s*(\S+)`)
	pinned := regexp.MustCompile(`^[\w.-]+/[\w./-]+@[0-9a-f]{40}$`)
	n := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			m := uses.FindStringSubmatch(line)
			if m == nil || strings.HasPrefix(m[1], "./") {
				continue // the repository's own actions come with its commit
			}
			n++
			if !pinned.MatchString(m[1]) {
				t.Errorf("%s:%d uses %s, not pinned to a commit", filepath.Base(f), i+1, m[1])
			}
		}
	}
	if n < 20 {
		t.Errorf("read only %d actions from the workflows", n)
	}
}

// A pull request can come from anyone's fork: no workflow may run its code
// with write access or secrets (pull_request_target, workflow_run), each
// starts from read-only access, and no step puts text the pull request's
// author wrote (its title, branch, body, a comment) into a script.
func TestWorkflowsGiveAPullRequestNothing(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", ".github", "workflows", "*.yml"))
	injected := regexp.MustCompile(`\$\{\{\s*github\.(event\.(pull_request|issue|comment|review|head_commit)|head_ref)`)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text, name := string(data), filepath.Base(f)
		for _, trigger := range []string{"pull_request_target", "workflow_run"} {
			if regexp.MustCompile(`(?m)^\s+` + trigger + `:`).MatchString(text) {
				t.Errorf("%s runs on %s, which gives a fork's code write access and secrets", name, trigger)
			}
		}
		if !regexp.MustCompile(`(?m)^permissions:`).MatchString(text) {
			t.Errorf("%s does not set its permissions at the top", name)
		}
		if m := injected.FindString(text); m != "" {
			t.Errorf("%s puts %s… into a step: text a pull request's author wrote", name, m)
		}
	}
}

// aptUpdate is what makes apt read every source it knows; Playwright's --with-deps does it unseen.
var aptUpdate = regexp.MustCompile(`apt(-get)? update|\$apt update|--with-deps`)

// packages.microsoft.com is on GitHub's Linux machines and gives us nothing, and its refusals stopped three runs.
func TestAptNeverAsksMicrosoftsSource(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(), ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows: %v", err)
	}
	steps := 0
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Jobs map[string]struct {
				Steps []struct{ Name, Run string }
			}
		}
		if err := yaml.Unmarshal(text, &w); err != nil {
			t.Fatal(err)
		}
		for job, j := range w.Jobs {
			for _, s := range j.Steps {
				at := aptUpdate.FindStringIndex(s.Run)
				if at == nil {
					continue
				}
				steps++
				if !strings.Contains(s.Run[:at[0]], "packages.microsoft.com") {
					t.Errorf("%s, %s, %q updates apt with Microsoft's source still in: take it out first", filepath.Base(f), job, s.Name)
				}
			}
		}
	}
	if steps == 0 {
		t.Error("no step updates apt: this test looks for the wrong words")
	}
}

// A night's failure is told only if the last job waits for the one that failed: the rebuild from backups failed on
// Dec 26 and no issue said so.
func TestEveryNightlyJobIsTold(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(), ".github", "workflows", "nightly.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var w struct {
		Jobs map[string]struct {
			If    string `yaml:"if"`
			Needs any    `yaml:"needs"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	told, ok := w.Jobs["told"]
	if !ok || !strings.Contains(told.If, "always()") {
		t.Fatalf("no job runs whatever the others did: %+v", told)
	}
	waits, _ := told.Needs.([]any)
	for name := range w.Jobs {
		if name != "told" && !slices.Contains(waits, any(name)) {
			t.Errorf("nightly.yml's %s job can fail with nobody told: add it to told's needs", name)
		}
	}
}

// A checkout leaves its token in the folder, where any package a later step installs could read it: none does, but in a
// job that pushes, and that one installs and builds nothing.
func TestNoBuildHoldsATokenThatPushes(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(), ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows: %v", err)
	}
	builds := regexp.MustCompile(`\b(npm|npx|pip|go run|go build|go test|make)\b|repo-hygiene\.sh`)
	checkouts, pushing := 0, 0
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var w struct {
			Jobs map[string]struct {
				Steps []struct {
					Uses, Run string
					With      map[string]any
				}
			}
		}
		if err := yaml.Unmarshal(text, &w); err != nil {
			t.Fatal(err)
		}
		for job, j := range w.Jobs {
			keeps, built := false, ""
			for _, s := range j.Steps {
				if strings.HasPrefix(s.Uses, "actions/checkout@") {
					checkouts++
					keep, said := s.With["persist-credentials"].(bool)
					if !said {
						t.Errorf("%s, %s: its checkout doesn't say persist-credentials: false", filepath.Base(f), job)
					}
					keeps = keeps || keep
				}
				if strings.HasPrefix(s.Uses, "./") {
					built = s.Uses
				} else if m := builds.FindString(s.Run); m != "" {
					built = m
				}
			}
			if keeps {
				if pushing++; built != "" {
					t.Errorf("%s, %s keeps a token that can push, and runs %s", filepath.Base(f), job, built)
				}
			}
		}
	}
	if checkouts < 20 || pushing != 1 {
		t.Errorf("read %d checkouts, %d of them keeping their token", checkouts, pushing)
	}
}
