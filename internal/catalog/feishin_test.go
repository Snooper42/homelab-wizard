package catalog

import (
	"os"
	"testing"

	"gopkg.in/yaml.v3"
)

// Feishin's preset sign-in page reuses the saved Navidrome server only when the
// server is locked; unlocked, each sign-in saves another copy (the owner saw eight).
func TestFeishinKeepsOneNavidromeServer(t *testing.T) {
	a, ok := load(t).Get("feishin")
	if !ok {
		t.Fatal("no feishin in the catalog")
	}
	raw, err := os.ReadFile(a.Source)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Services map[string]struct {
			Environment map[string]string `yaml:"environment"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	env := f.Services["feishin"].Environment
	if env["SERVER_LOCK"] != "true" {
		t.Errorf("Feishin's SERVER_LOCK is %q: each sign-in would save another Navidrome server; set it to \"true\"", env["SERVER_LOCK"])
	}
	if env["SERVER_TYPE"] != "navidrome" || env["SERVER_URL"] == "" {
		t.Errorf("Feishin's lock needs SERVER_TYPE navidrome and a SERVER_URL: %q, %q", env["SERVER_TYPE"], env["SERVER_URL"])
	}
}
