package clitest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// The fake commands the end-to-end tests put on PATH (docker, systemctl,
// loginctl, launchctl) are this test binary under another name, so they
// run the same on macOS, Linux, and Windows, where a shell script would
// not. fakeBinDir is where the fake docker keeps its state (its containers,
// networks, and the calls it was given).
const FakeBinDir = "HOMELAB_FAKE_BIN"

// InstallFake puts this test binary on PATH as each of names, in dir: a
// hard link where the file system allows one (no copy of the binary per
// test), else a copy.
func InstallFake(t *testing.T, dir string, names ...string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		dst := filepath.Join(dir, name+ExeSuffix())
		if os.Link(self, dst) == nil {
			continue
		}
		data, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func ExeSuffix() string {
	if filepath.Separator == '\\' {
		return ".exe"
	}
	return ""
}

// FakeDockerMain answers as docker would for the end-to-end tests: the
// containers fakeDocker wrote, networks as files, pg_dumpall and the other
// commands run in containers, and every call appended to calls.log.
func FakeDockerMain(d string, args []string) int {
	all := strings.Join(args, " ")
	if f, err := os.OpenFile(filepath.Join(d, "calls.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, all)
		f.Close()
	}
	arg := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	cat := func(name string) {
		data, _ := os.ReadFile(filepath.Join(d, name))
		os.Stdout.Write(data)
	}
	has := func(s string) bool { return strings.Contains(all, s) }
	// FAKE_FAILS=a;b: a call with any of these in it fails, doing nothing.
	for _, f := range strings.Split(os.Getenv("FAKE_FAILS"), ";") {
		if f != "" && has(f) {
			fmt.Fprintln(os.Stderr, "Error response from daemon: no space left on device")
			return 1
		}
	}
	// FAKE_ON_STOP_BLOCK=file: a stop puts a folder in the file's place, so
	// nothing can be written there after it.
	if p := os.Getenv("FAKE_ON_STOP_BLOCK"); p != "" && (arg(0) == "stop" || has(" stop ")) {
		_ = os.Remove(p)
		_ = os.MkdirAll(filepath.Join(p, "in-the-way"), 0o755)
	}
	// FAKE_ON_STOP=src>dst: a stop keeps src as it is then in dst, as what
	// this machine would find if it went down there.
	if hook := os.Getenv("FAKE_ON_STOP"); hook != "" && slices.Contains(args, "stop") {
		if src, dst, ok := strings.Cut(hook, ">"); ok {
			if data, err := os.ReadFile(src); err == nil {
				_ = os.WriteFile(dst, data, 0o600)
			}
		}
	}
	// FAKE_ON_RESTART=src>dst: a restart copies src over dst, as another
	// process saving a record while this one restarts an app.
	if hook := os.Getenv("FAKE_ON_RESTART"); hook != "" && has(" restart ") {
		if src, dst, ok := strings.Cut(hook, ">"); ok {
			if data, err := os.ReadFile(src); err == nil {
				_ = os.WriteFile(dst, data, 0o644)
			}
		}
	}
	// FAKE_AFTER_UP=src: a Compose up puts src over the containers inspect
	// gives, as they then run their new images (an update that changed them).
	if src := os.Getenv("FAKE_AFTER_UP"); src != "" && has(" up ") {
		if data, err := os.ReadFile(src); err == nil {
			_ = os.WriteFile(filepath.Join(d, "inspect.json"), data, 0o644)
		}
	}
	// FAKE_REGISTRY_BUSY=n: no image is here until a pull gets through,
	// and the registry is busy for the first n pulls, and for a run that
	// would pull its image itself, as ghcr.io's per-minute limit is.
	if n, err := strconv.Atoi(os.Getenv("FAKE_REGISTRY_BUSY")); err == nil {
		pulled := filepath.Join(d, "pulled")
		_, here := os.Stat(pulled)
		busy := "toomanyrequests: retry-after: 205.338µs, allowed: 44000/minute"
		switch {
		case arg(0) == "pull":
			data, _ := os.ReadFile(filepath.Join(d, "pulls"))
			tries := len(data) + 1
			_ = os.WriteFile(filepath.Join(d, "pulls"), append(data, '.'), 0o644)
			if tries <= n {
				fmt.Fprintln(os.Stderr, "Error response from daemon: "+busy)
				return 1
			}
			_ = os.WriteFile(pulled, nil, 0o644)
			return 0
		case arg(0) == "image" && arg(1) == "inspect" && here != nil:
			fmt.Fprintln(os.Stderr, "Error response from daemon: No such image: "+args[len(args)-1])
			return 1
		case arg(0) == "run" && here != nil:
			fmt.Fprintln(os.Stderr, "docker: error pulling image configuration: download failed after attempts=1: "+busy)
			return 125
		}
	}
	// A file named frozen: open, and never answering the commands in it.
	if data, err := os.ReadFile(filepath.Join(d, "frozen")); err == nil && slices.Contains(strings.Fields(string(data)), arg(0)) {
		time.Sleep(time.Minute)
	}
	switch arg(0) {
	case "info":
		// A file named down: the runtime is not running yet.
		if _, err := os.Stat(filepath.Join(d, "down")); err == nil {
			fmt.Fprintln(os.Stderr, "Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?")
			return 1
		}
		cat("info.json")
	case "stats":
		cat("stats.txt") // written by a test that measures memory
	case "ps":
		cat("ids.txt")
	case "inspect":
		// verify-live's own throwaway containers run.
		if has("{{.State.Running}}") && has("homelab-verify-") {
			fmt.Println("true")
			break
		}
		// Asked by name, only that one, as Docker answers.
		if len(args) == 2 {
			var all []json.RawMessage
			data, _ := os.ReadFile(filepath.Join(d, "inspect.json"))
			_ = json.Unmarshal(data, &all)
			for _, c := range all {
				var n struct{ Name string }
				if json.Unmarshal(c, &n) == nil && strings.TrimPrefix(n.Name, "/") == args[1] {
					fmt.Printf("[%s]\n", c)
					return 0
				}
			}
		}
		cat("inspect.json")
	case "network":
		net := filepath.Join(d, "net-"+arg(2))
		switch arg(1) {
		case "inspect":
			if _, err := os.Stat(net); err != nil {
				return 1
			}
		case "create":
			_ = os.WriteFile(net, nil, 0o644)
		case "ls":
			cat("networks.txt")
		}
	case "exec":
		switch {
		// FAKE_BACKUP_FOLDER: dead (it doesn't answer Duplicati), or restart (it does, once it is started again).
		case has("cd \"/destination/"):
			data, _ := os.ReadFile(filepath.Join(d, "calls.log"))
			if v := os.Getenv("FAKE_BACKUP_FOLDER"); v == "dead" || v == "restart" && !strings.Contains(string(data), "--force-recreate duplicati") {
				fmt.Println("no answer")
				break
			}
			fmt.Println("answers")
		// Links written again from inside Sonarr or Radarr (links.ResignScript): FAKE_LIBRARY holds their tv and movies.
		case has(".homelab-link.tmp"):
			root, err := os.OpenRoot(os.Getenv("FAKE_LIBRARY"))
			if err != nil {
				return 1
			}
			defer root.Close()
			sent, _ := io.ReadAll(os.Stdin)
			lines := strings.Split(string(sent), "\n")
			for i := 0; i+2 < len(lines); i += 3 {
				p := strings.TrimPrefix(lines[i], "/")
				if data, err := root.ReadFile(p); err == nil {
					if rest, ok := strings.CutPrefix(string(data), lines[i+1]); ok {
						_ = root.WriteFile(p, []byte(lines[i+2]+rest), 0o644)
					}
				}
			}
			fmt.Println(0)
		// FAKE_DISK: what the TV folder holds (wiring.ReadDiskScript), \n for each line.
		case has("stat -c 'f %h %n'"):
			fmt.Println(strings.ReplaceAll(os.Getenv("FAKE_DISK"), `\n`, "\n"))
		case arg(1) == "-i" && has("psql -q"):
			// A dump loaded into PostgreSQL: what it was sent is kept in
			// psql-stdin.sql; FAKE_PSQL_OUT is what psql printed (\n for
			// each line), its errors among it, as it still exits 0.
			if data, err := io.ReadAll(os.Stdin); err == nil {
				_ = os.WriteFile(filepath.Join(d, "psql-stdin.sql"), data, 0o644)
			}
			fmt.Print(strings.ReplaceAll(os.Getenv("FAKE_PSQL_OUT"), `\n`, "\n"))
		// FAKE_DUMP: fails (part of a dump, then an error) or cut (part of one, and no error).
		case has("pg_dumpall") && os.Getenv("FAKE_DUMP") != "":
			fmt.Print("CREATE ROLE x;\n")
			if os.Getenv("FAKE_DUMP") == "fails" {
				fmt.Fprintln(os.Stderr, "pg_dump: error: connection to server was lost")
				return 1
			}
		case has("pg_dumpall"):
			fmt.Print("CREATE ROLE x;\n-- PostgreSQL database cluster dump complete\n")
		case has("from pg_database"):
			n := os.Getenv("FAKE_PG_DATABASES")
			if n == "" {
				n = "1"
			}
			fmt.Println(n)
		// verify-live's restored database, as a clean restore leaves it.
		case has("f_unaccent(name) ="), has("indexname = 'photos_name'"):
			fmt.Println("1")
		case has("information_schema.columns"):
			fmt.Println("0")
		case has("to_regclass"):
			fmt.Println("gone")
		case has("from photos"):
			fmt.Println("500")
		// An app connected to its database, unless FAKE_PG_IDLE is set.
		case has("pg_stat_activity"):
			if os.Getenv("FAKE_PG_IDLE") == "" {
				fmt.Println("yes")
			}
		case has("from pg_tables"):
			fmt.Println("public|tx|public.tx")
		case has("(select * from"):
			fmt.Print("id,note\n1,coffee\n")
		case has("albumName"):
			fmt.Print("Summer,anna@example.com,IMG_1.HEIC,/data/library/anna/IMG_1.HEIC\n")
		case has("token add"):
			// ntfy writes it on stderr; a shell's 2>&1 brings it to stdout.
			w := os.Stderr
			if has("2>&1") {
				w = os.Stdout
			}
			fmt.Fprintln(w, "token tk_abc123def created for user homelab, never expires")
		case has("tailscale status --json"):
			if p := os.Getenv("FAKE_TS_STATUS"); p != "" {
				if data, err := os.ReadFile(p); err == nil {
					os.Stdout.Write(data)
					_ = os.WriteFile(p+".read", nil, 0o644) // a test may wait for this
					return 0
				}
			}
			fmt.Println(`{"BackendState":"Running","CertDomains":["homelab.tail1.ts.net"],"Self":{"DNSName":"homelab.tail1.ts.net.","TailscaleIPs":["100.101.102.103"]}}`)
		case has("bouncers list"):
			// A stale bouncer, with the entry CrowdSec made when the proxy
			// called from a new address.
			fmt.Println(`[{"name":"nginx_proxy_manager","revoked":false,"last_pull":"2020-01-01T00:00:00Z"},{"name":"nginx_proxy_manager@172.18.0.9","revoked":false,"last_pull":"2020-01-02T00:00:00Z"}]`)
		}
	case "buildx":
		// registry.json: the digest each reference has in its registry now;
		// one it doesn't name doesn't answer.
		var by map[string]string
		data, _ := os.ReadFile(filepath.Join(d, "registry.json"))
		_ = json.Unmarshal(data, &by)
		digest, ok := by[args[len(args)-1]]
		if !ok {
			fmt.Fprintln(os.Stderr, "ERROR: no such manifest")
			return 1
		}
		fmt.Printf("{\"digest\":%q}\n", digest)
	case "image":
		// FAKE_IMAGE_ID: the image a reference names after the pull.
		switch arg(1) {
		case "inspect":
			// digests.json: each image's registry digests here, by its id.
			if has("{{json .RepoDigests}}") {
				var by map[string][]string
				data, _ := os.ReadFile(filepath.Join(d, "digests.json"))
				_ = json.Unmarshal(data, &by)
				out, _ := json.Marshal(by[args[len(args)-1]])
				fmt.Println(string(out))
				return 0
			}
			// imageids.json: the image each reference names, over FAKE_IMAGE_ID.
			var ids map[string]string
			data, _ := os.ReadFile(filepath.Join(d, "imageids.json"))
			_ = json.Unmarshal(data, &ids)
			if id := ids[args[len(args)-1]]; id != "" {
				fmt.Println(id)
				return 0
			}
			fmt.Println(os.Getenv("FAKE_IMAGE_ID"))
		case "tag":
			// FAKE_TAG_FAILS: no image takes another name.
			if os.Getenv("FAKE_TAG_FAILS") != "" {
				fmt.Fprintln(os.Stderr, "Error response from daemon: no space left on device")
				return 1
			}
		case "ls":
			cat("images.txt")
		}
	case "volume":
		if arg(1) == "ls" {
			// volumes.txt: "<name> <compose project>" a line; --quiet, the names.
			if !has("--quiet") {
				cat("volumes.txt")
				break
			}
			data, _ := os.ReadFile(filepath.Join(d, "volumes.txt"))
			for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
				if f := strings.Fields(line); len(f) > 0 {
					fmt.Println(f[0])
				}
			}
		}
	case "run":
		// LiveSync's Setup URI generator (homelab notes setup-uri): says
		// which of the variables passed by name it was given, as a URI.
		if has("generate_setup_uri.ts") {
			var got []string
			for i, a := range args {
				if a == "-e" && i+1 < len(args) && os.Getenv(args[i+1]) != "" {
					got = append(got, args[i+1])
				}
			}
			fmt.Println("obsidian://setuplivesync?settings=fake&given=" + strings.Join(got, ","))
			return 0
		}
		// The link check reading the library (homelab links check): the
		// .strm files under each read-only folder given, as the container's
		// find and awk print them, with paths as the container sees them.
		if has("-name '*.strm'") {
			for i, a := range args {
				if a != "--mount" || i+1 >= len(args) {
					continue
				}
				var src, dst string
				for _, kv := range strings.Split(args[i+1], ",") {
					if v, ok := strings.CutPrefix(kv, "src="); ok {
						src = v
					} else if v, ok := strings.CutPrefix(kv, "dst="); ok {
						dst = v
					}
				}
				root, err := os.OpenRoot(src)
				if err != nil {
					continue
				}
				_ = fs.WalkDir(root.FS(), ".", func(p string, e fs.DirEntry, err error) error {
					if err != nil || e.IsDir() || !strings.HasSuffix(p, ".strm") || strings.HasPrefix(e.Name(), "._") {
						return nil
					}
					data, _ := root.ReadFile(p)
					first, _, _ := strings.Cut(string(data), "\n")
					fmt.Printf("%s\t%s\n", dst+"/"+p, first)
					return nil
				})
				root.Close()
			}
			return 0
		}
		// FAKE_COPY_FAILS: copying an adopted app's data runs out of space.
		if os.Getenv("FAKE_COPY_FAILS") != "" && has(" cp -a ") {
			fmt.Fprintln(os.Stderr, "cp: write error: No space left on device")
			return 1
		}
		// FAKE_LOAD_FAILS: putting a folder or volume back from its archive
		// fails halfway (a short read), after it was emptied.
		if os.Getenv("FAKE_LOAD_FAILS") != "" && has("tar xzf") {
			fmt.Fprintln(os.Stderr, "tar: short read")
			return 2
		}
		// FAKE_LOAD_FAILS_AT: only the nth one of all fails.
		if n := os.Getenv("FAKE_LOAD_FAILS_AT"); n != "" && has("tar xzf") {
			data, _ := os.ReadFile(filepath.Join(d, "calls.log"))
			if fmt.Sprint(strings.Count(string(data), "tar xzf")) == n {
				fmt.Fprintln(os.Stderr, "tar: short read")
				return 2
			}
		}
		// A container writing into a folder shared with it (verify-live).
		if has("/w/probe") {
			for i, a := range args {
				if a == "-v" && i+1 < len(args) && strings.HasSuffix(args[i+1], ":/w") {
					_ = os.WriteFile(filepath.Join(strings.TrimSuffix(args[i+1], ":/w"), "probe"), []byte("homelab\n"), 0o644)
				}
			}
			return 0
		}
		if has("sha256sum") {
			fmt.Println("2f1e…  ./receipt.pdf") // the same listing for every volume
			return 0
		}
		// Duplicati's backup with its command line: the source's files in the
		// stand-in's layout (<job>/files, <job>/passphrase), as restore reads it.
		if has("duplicati-cli") && has(" backup ") {
			var src, dest, job string
			for i, a := range args {
				if a == "-v" && i+1 < len(args) {
					switch v := args[i+1]; {
					case strings.HasSuffix(v, ":/source:ro"):
						src = strings.TrimSuffix(v, ":/source:ro")
					case strings.HasSuffix(v, ":/destination"):
						dest = strings.TrimSuffix(v, ":/destination")
					}
				}
				if j, ok := strings.CutPrefix(a, "file:///destination/"); ok {
					job = j
				}
			}
			if err := cli.CopyTree(src, filepath.Join(dest, job, "files"), false); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			_ = os.WriteFile(filepath.Join(dest, job, "passphrase"), []byte(os.Getenv("PASSPHRASE")), 0o600)
			_ = os.WriteFile(filepath.Join(dest, job, "duplicati-20261127T050000Z.dlist.zip.aes"), nil, 0o600)
			return 0
		}
		if has("duplicati-cli") && has(" restore ") {
			// Duplicati's restore, from the backup folder's <job>/files into
			// the restore folder; <job>/passphrase is the one that opens it.
			var from, into, job string
			for i, a := range args {
				if a == "-v" && i+1 < len(args) {
					switch v := args[i+1]; {
					case strings.HasSuffix(v, ":/destination:ro"):
						from = strings.TrimSuffix(v, ":/destination:ro")
					case strings.HasSuffix(v, ":/restore"):
						into = strings.TrimSuffix(v, ":/restore")
					}
				}
				if j, ok := strings.CutPrefix(a, "file:///destination/"); ok {
					job = j
				}
			}
			want, _ := os.ReadFile(filepath.Join(from, job, "passphrase"))
			if os.Getenv("PASSPHRASE") != strings.TrimSpace(string(want)) {
				fmt.Println("Failed to process file: duplicati-1.dlist.zip.aes => Failed to decrypt data (invalid passphrase?): Invalid password or corrupted data")
				fmt.Println("   at Duplicati.Library.Main.Operation.RestoreHandler.Run()")
				return 100
			}
			if _, err := os.Stat(filepath.Join(from, job, "files")); err != nil {
				// A backup of an empty folder: Duplicati says so and fails.
				fmt.Println("Restore completed without errors but no files or folders were restored")
				return 2
			}
			if err := cli.CopyTree(filepath.Join(from, job, "files"), into, false); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			// As Duplicati 2.4 does: links that lead out of the restore folder
			// are left out, with a warning (2), unless it is told to make them.
			// <job>/ends is a run that says something else, and its exit code.
			code := 0
			for l, to := range leadOut(filepath.Join(from, job, "files")) {
				if has("--allow-restore-outside-target-directory=true") {
					_ = os.Symlink(to, filepath.Join(into, l))
				} else {
					fmt.Printf("Skipping creation of symlink /restore/%s -> %s because it points outside the restore target\n", l, to)
					code = 2
				}
			}
			if ends, err := os.ReadFile(filepath.Join(from, job, "ends")); err == nil {
				first, said, _ := strings.Cut(string(ends), " ")
				code, _ = strconv.Atoi(first)
				fmt.Println(said)
			}
			fmt.Println("  0 files need to be restored (0 bytes)\nVerifying restored files ...\nCompleting restore on destination ...\nRestored 1 (4 bytes) files to /restore\nDuration of restore: 00:00:00")
			return code
		}
		if has("du -sk") {
			kb := os.Getenv("FAKE_DU_KB")
			if kb == "" {
				kb = "8"
			}
			fmt.Printf("%s\t/data\n", kb)
		}
		if has("tar czf -") {
			// A volume's archive: one file, as tar czf would write it.
			gz := gzip.NewWriter(os.Stdout)
			tw := tar.NewWriter(gz)
			body := "receipt\n"
			_ = tw.WriteHeader(&tar.Header{Name: "./receipt.pdf", Mode: 0o644, Size: int64(len(body))})
			_, _ = io.WriteString(tw, body)
			_ = tw.Close()
			_ = gz.Close()
		}
		// A restored SQLite database's check: good, unless FAKE_SQLITE says
		// otherwise for its path (path=missing;path=damaged).
		if has(backup.SQLiteCheckScript) {
			state := "good"
			for _, kv := range strings.Split(os.Getenv("FAKE_SQLITE"), ";") {
				if path, s, _ := strings.Cut(kv, "="); path != "" && path == args[len(args)-1] {
					state = s
				}
			}
			if state == "unreadable" {
				fmt.Fprintln(os.Stderr, "cp: write error: No space left on device")
				return 1
			}
			fmt.Println(state)
			return 0
		}
		// Its checked copy put in its place; one that does not read, or
		// holds what FAKE_BAD_COPY says, fails its check.
		if has(backup.SQLitePutScript) {
			data, _ := io.ReadAll(os.Stdin)
			var holds []byte
			if zr, err := gzip.NewReader(bytes.NewReader(data)); err == nil {
				holds, _ = io.ReadAll(io.LimitReader(zr, 1<<20))
			}
			if bad := os.Getenv("FAKE_BAD_COPY"); len(holds) == 0 || bad != "" && string(holds) == bad {
				fmt.Fprintln(os.Stderr, "the copy failed its integrity check")
				return 3
			}
			_ = os.WriteFile(filepath.Join(d, "sqlite-stdin"), data, 0o644)
			return 0
		}
		if has(backup.SQLiteImage) {
			// None at FAKE_NO_DATABASE yet, as the copy's script says it.
			if db := args[len(args)-1]; db == os.Getenv("FAKE_NO_DATABASE") {
				fmt.Fprintln(os.Stderr, "no database at "+db)
				return 3
			}
			// A live SQLite database's copy, as sqlite3's .backup writes it.
			fmt.Print("SQLite format 3\x00the rest of the database")
		}
	case "compose":
		// An app's log through Compose, with a secret it printed bare
		// (FAKE_LOG_SECRET), as no pattern would find it.
		if has(" logs ") || strings.HasSuffix(all, " logs") {
			fmt.Println("ntfy  | starting")
			fmt.Println("ntfy  | could not sign in with " + os.Getenv("FAKE_LOG_SECRET") + " for the upstream server")
		}
		if arg(1) == "version" {
			fmt.Println("2.40.3")
		}
		if has("config --hash") {
			// As printf '%b' would: the test writes \n for each line.
			fmt.Print(strings.ReplaceAll(os.Getenv("FAKE_CONFIG_HASHES"), `\n`, "\n"))
		}
		// FAKE_START_STOPS=<stopped.json>=<svc>: while a start runs, another
		// homelab process (a phone's Stop for a while) stops svc on purpose.
		if v := os.Getenv("FAKE_START_STOPS"); v != "" && has(" start ") {
			if i := strings.LastIndex(v, "="); i > 0 {
				r := stopped.Load(v[:i])
				r[v[i+1:]] = stopped.Stop{Since: time.Now().Truncate(time.Second)}
				_ = r.Save(v[:i])
			}
		}
		// FAKE_UP_FAILS=svc: an update's up of svc on its new image fails (a
		// port taken, a dependency unwell); a rollback's up, which recreates
		// it on the image before, still works. svc=words: it says these.
		svc, says, _ := strings.Cut(os.Getenv("FAKE_UP_FAILS"), "=")
		if svc != "" && has(" up ") && has(" "+svc) && !has("--force-recreate") {
			if says == "" {
				says = "Error response from daemon: driver failed programming external connectivity: Bind for 127.0.0.1:2586 failed: port is already allocated"
			}
			fmt.Fprintln(os.Stderr, says)
			return 1
		}
		// FAKE_PULL_FAILS=svc=words: a pull that names the service fails, all of it, as Compose's does.
		if svc, says, ok := strings.Cut(os.Getenv("FAKE_PULL_FAILS"), "="); ok && has(" pull ") && strings.Contains(all+" ", " "+svc+" ") {
			fmt.Fprintln(os.Stderr, says)
			return 1
		}
		// FAKE_UP_SAYS=text: every up and start fails with these words, as Compose quotes a setting it can't read.
		if says := os.Getenv("FAKE_UP_SAYS"); says != "" && (has(" up ") || has(" start ")) {
			fmt.Fprintln(os.Stderr, says)
			return 1
		}
		// FAKE_DOWN_FAILS: taking a project down fails, its containers left running.
		if os.Getenv("FAKE_DOWN_FAILS") != "" && has(" down ") {
			fmt.Fprintln(os.Stderr, "Error response from daemon: cannot remove container: device or resource busy")
			return 1
		}
		// FAKE_START_FAILS=svc: a start that names the service fails.
		if svc := os.Getenv("FAKE_START_FAILS"); svc != "" && has(" start ") && has(" "+svc) {
			return 1
		}
		// FAKE_STOPS_FAIL_AFTER=n: every stop after the first n fails, a whole project's included.
		if has(" stop ") || strings.HasSuffix(all, " stop") {
			stops := filepath.Join(d, "stops")
			data, _ := os.ReadFile(stops)
			n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
			n++
			_ = os.WriteFile(stops, []byte(strconv.Itoa(n)), 0o644)
			if limit, err := strconv.Atoi(os.Getenv("FAKE_STOPS_FAIL_AFTER")); err == nil && n > limit {
				return 1
			}
		}
	case "logs":
		if log := os.Getenv("FAKE_LOG"); log != "" { // a log of a test's own
			fmt.Print(log)
			return 0
		}
		// An app's crash, on its stderr as most say it, and a secret it printed.
		fmt.Println("Starting server")
		fmt.Fprintln(os.Stderr, "Error: could not open the database at postgres://immich:"+os.Getenv("FAKE_LOG_SECRET")+"@db/immich")
	case "system":
		if arg(1) == "df" && arg(2) == "-v" {
			// Each volume's size: one a compose project made, and an anonymous one.
			fmt.Println(`{"Images":[],"Volumes":[{"Name":"homelab_budget_tracker_moneymatter-db","Labels":"com.docker.compose.project=homelab_budget_tracker,com.docker.compose.volume=moneymatter-db","Size":"212.4MB"},{"Name":"` + strings.Repeat("ab", 32) + `","Labels":"","Size":"1.1GB"}]}`)
		} else if arg(1) == "df" {
			fmt.Println(`{"Type":"Images","Size":"24.1GB","Reclaimable":"12.3GB (51%)"}`)
			fmt.Println(`{"Type":"Build Cache","Size":"0B","Reclaimable":"0B"}`)
		}
	}
	return 0
}

// AsFakeCommand runs the stand-in this process was started as (docker,
// systemctl, loginctl, launchctl), and reports false when it is the test
// binary itself. For any other name, otherwise runs, when given: a
// package's own stand-ins.
func AsFakeCommand(otherwise func()) bool {
	dir := os.Getenv(FakeBinDir)
	switch strings.TrimSuffix(strings.ToLower(filepath.Base(os.Args[0])), ".exe") {
	case "docker":
		if dir != "" {
			os.Exit(FakeDockerMain(dir, os.Args[1:]))
		}
	case "systemctl", "loginctl", "launchctl":
		if dir != "" {
			os.Exit(0)
		}
	default:
		if otherwise != nil {
			otherwise()
		}
	}
	return false
}

// leadOut are the links in dir that lead out of it, by their names in it, and
// where each leads.
func leadOut(dir string) map[string]string {
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink == 0 {
			return nil
		}
		to, _ := os.Readlink(p)
		rel, err := filepath.Rel(dir, filepath.Join(filepath.Dir(p), to))
		if name, nerr := filepath.Rel(dir, p); nerr == nil && (filepath.IsAbs(to) || strings.HasPrefix(filepath.ToSlash(to), "/") || err != nil || !filepath.IsLocal(rel)) {
			out[filepath.ToSlash(name)] = to
		}
		return nil
	})
	return out
}
