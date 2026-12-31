package catalog

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// telemetryOff is each app that reports its use to its maker unless told
// not to, with the setting that turns it off (docs/Privacy.md says so).
var telemetryOff = []struct{ file, app, key, value string }{
	{"compose/system.yaml", "duplicati", "USAGEREPORTER_Duplicati_LEVEL", "none"},
	{"compose/system.yaml", "dozzle", "DOZZLE_NO_ANALYTICS", "true"},
	{"compose/documents.yaml", "stirling-pdf", "SYSTEM_ENABLEANALYTICS", "false"},
	{"compose/documents.yaml", "open-webui", "ANONYMIZED_TELEMETRY", "false"},
	{"compose/documents.yaml", "changedetection", "DISABLE_VERSION_CHECK", "true"},
	{"compose/media.yaml", "navidrome", "ND_ENABLEINSIGHTSCOLLECTOR", "false"},
	{"compose/media.yaml", "feishin", "ANALYTICS_DISABLED", "true"},
	{"compose/media-automation.yaml", "prowlarr", "PROWLARR__LOG__ANALYTICSENABLED", "false"},
	{"compose/media-automation.yaml", "sonarr", "SONARR__LOG__ANALYTICSENABLED", "false"},
	{"compose/media-automation.yaml", "radarr", "RADARR__LOG__ANALYTICSENABLED", "false"},
	{"compose/media-automation.yaml", "lidarr", "LIDARR__LOG__ANALYTICSENABLED", "false"},
	{"compose/network.yaml", "tailscale", "TS_NO_LOGS_NO_SUPPORT", "${TAILSCALE_NO_LOGS:-true}"},
	{"compose/security.yaml", "pocket-id", "ANALYTICS_DISABLED", "true"},
	{"stacks/docmost/compose.yaml", "docmost", "DISABLE_TELEMETRY", "true"},
	{"stacks/karakeep/compose.yaml", "karakeep-meilisearch", "MEILI_NO_ANALYTICS", "true"},
	{"stacks/linkwarden/compose.yaml", "linkwarden-meilisearch", "MEILI_NO_ANALYTICS", "true"},
}

func TestAppsDoNotReportToTheirMakers(t *testing.T) {
	for _, want := range telemetryOff {
		data, err := os.ReadFile(filepath.Join(repoRoot(), filepath.FromSlash(want.file)))
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Services map[string]struct {
				Environment map[string]string `yaml:"environment"`
			} `yaml:"services"`
		}
		if err := yaml.Unmarshal(data, &f); err != nil {
			t.Fatalf("%s: %v", want.file, err)
		}
		if got := f.Services[want.app].Environment[want.key]; got != want.value {
			t.Errorf("%s in %s: %s is %q, want %q: it reports to its maker otherwise", want.app, want.file, want.key, got, want.value)
		}
		// The shared settings still reach the apps that add one of their own.
		if want.file == "compose/media-automation.yaml" && f.Services[want.app].Environment["PUID"] == "" {
			t.Errorf("%s in %s lost PUID", want.app, want.file)
		}
	}
}
