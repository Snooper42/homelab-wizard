package custom

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/catalog"
)

const pasted = `
services:
  portainer:
    image: portainer/portainer-ce:2.21
    privileged: true
    network_mode: host
    cap_add: [NET_ADMIN, SYS_ADMIN]
    devices: ["/dev/dri:/dev/dri"]
    ports:
      - "127.0.0.1:9443:9443/tcp"
      - 8000:8000
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - portainer_data:/data
  paperless-db:
    image: postgres:16
    environment:
      - POSTGRES_PASSWORD=s3cret
      - POSTGRES_DB=paperless
      - POSTGRES_USER=${DB_USER}
    volumes:
      - type: bind
        source: /srv/pg
        target: /var/lib/postgresql/data
  builder:
    build: .
volumes:
  portainer_data:
`

func TestReadLeavesOutWhatCustomAddWouldNotGive(t *testing.T) {
	specs, left, err := Read(pasted, "cloud", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 2 {
		t.Fatalf("specs %+v", specs)
	}
	p, db := specs[0], specs[1]
	if p.ID != "portainer" || p.Name != "Portainer" || p.Image != "portainer/portainer-ce:2.21" || p.Port != 9443 || p.Category != "cloud" || !slices.Equal(p.Volumes, []string{"/data"}) {
		t.Errorf("portainer: %+v", p)
	}
	if db.ID != "paperless-db" || db.Name != "Paperless db" || db.Port != 0 || !slices.Equal(db.Volumes, []string{"/var/lib/postgresql/data"}) {
		t.Errorf("db: %+v", db)
	}
	if db.Env["POSTGRES_PASSWORD"] != "s3cret" || db.Env["POSTGRES_DB"] != "paperless" {
		t.Errorf("db settings: %v", db.Env)
	}
	if _, ok := db.Env["POSTGRES_USER"]; ok {
		t.Error("a setting naming a variable was kept")
	}
	said := strings.Join(left, "\n")
	for _, want := range []string{
		"Portainer: privileged left out", "Portainer: the host's network left out", "Portainer: added capabilities (NET_ADMIN, SYS_ADMIN) left out",
		"Portainer: devices left out", "Portainer: the Docker socket left out", "Portainer: port 8000:8000 left out",
		"Paperless db: the host folder /srv/pg left out", "Paperless db: the setting POSTGRES_USER (it names a variable) left out",
		"Builder: built from source, not added",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("not said: %q in\n%s", want, said)
		}
	}
}

func TestReadRefuses(t *testing.T) {
	for _, text := range []string{"", "not: [yaml", "services: {}", "services:\n  a:\n    build: .\n"} {
		if _, _, err := Read(text, "cloud", nil); err == nil {
			t.Errorf("read %q", text)
		}
	}
}

// What Read makes adds as any own app does: nothing it left out reaches the
// compose file, and the pasted password is in .env, not there.
func TestAPastedServiceAddsWithoutWhatWasLeftOut(t *testing.T) {
	root := repoCopy(t)
	c, err := catalog.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	taken := func(id string) bool { _, ok := c.Get(id); return ok }
	specs, left, err := Read(pasted, "cloud", taken)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(left, "Paperless db: named paperless-db-2 (paperless-db is taken)") || specs[1].ID != "paperless-db-2" {
		t.Fatalf("a taken name: %v %+v", left, specs[1])
	}
	for _, s := range specs {
		if c, _, err = Add(root, c, s, nil); err != nil {
			t.Fatalf("%s: %v", s.ID, err)
		}
	}
	stack, _ := os.ReadFile(filepath.Join(root, File))
	for _, never := range []string{"privileged", "network_mode", "cap_add", "devices", "docker.sock", ":8000", "/srv/pg", "s3cret", "DB_USER"} {
		if strings.Contains(string(stack), never) {
			t.Errorf("%q reached the compose file:\n%s", never, stack)
		}
	}
	if !strings.Contains(string(stack), "POSTGRES_PASSWORD: ${OWN_PAPERLESS_DB_2_POSTGRES_PASSWORD}") {
		t.Errorf("the password isn't named from .env:\n%s", stack)
	}
	if a, ok := c.Get("portainer"); !ok || a.NetworkMode != "" {
		t.Fatalf("portainer: %+v", a)
	}
}
