//go:build realdocker

package realdocker

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
)

// CouchDB, for Obsidian's Self-hosted LiveSync: nothing answers without
// the administrator's sign-in but the health check, and a vault's database
// made, a note put in, and read back (after the wipe and move in, and after
// the rebuild from Duplicati's copy of its live files).

const (
	couchVault = "obsidian-nightly"
	couchNote  = "Daily/2026-12-11.md"
	couchText  = "Written by the nightly run"
)

// couchBase is CouchDB's address on this machine, without Fauxton's path.
func couchBase(l *lab) string { return strings.TrimSuffix(l.url("couchdb"), "/_utils") }

func couchAuth(l *lab) []string {
	login := l.env("COUCHDB_USER") + ":" + l.env("COUCHDB_PASSWORD")
	return []string{"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte(login))}
}

func seedCouchDB(l *lab) error {
	base := couchBase(l)
	if resp, err := web.Get(base + "/_all_dbs"); err != nil {
		return err
	} else if resp.Body.Close(); resp.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("the database list answers %s without a sign-in, not 401", resp.Status)
	}
	if err := request("GET", base+"/_up", nil, nil); err != nil {
		return fmt.Errorf("the health check needs no sign-in: %w", err)
	}
	if err := request("PUT", base+"/"+couchVault, nil, nil, couchAuth(l)...); err != nil {
		return err
	}
	id := strings.ReplaceAll(couchNote, "/", "%2F")
	return request("PUT", base+"/"+couchVault+"/"+id, map[string]string{"text": couchText}, nil, couchAuth(l)...)
}

func checkCouchDB(l *lab) error {
	var doc struct {
		Text string `json:"text"`
	}
	id := strings.ReplaceAll(couchNote, "/", "%2F")
	if err := request("GET", couchBase(l)+"/"+couchVault+"/"+id, nil, &doc, couchAuth(l)...); err != nil {
		return err
	}
	if doc.Text != couchText {
		return fmt.Errorf("the note reads %q, not %q", doc.Text, couchText)
	}
	return nil
}
