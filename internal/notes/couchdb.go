package notes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// CouchDB is CouchDB's API, reached from this Mac with the admin's login
// from .env (COUCHDB_USER, COUCHDB_PASSWORD).
type CouchDB struct {
	URL, User, Password string
	HTTP                *http.Client
}

// Database is a vault's CouchDB database.
func Database(name string) string { return Prefix + Slug(name) }

func (c *CouchDB) do(ctx context.Context, method, path string, body any) (int, []byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(c.URL, "/")+path, r)
	if err != nil {
		return 0, nil, err
	}
	req.SetBasicAuth(c.User, c.Password)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("CouchDB is not answering: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return resp.StatusCode, data, err
}

func (c *CouchDB) fail(method, path string, code int, data []byte) error {
	var e struct{ Error, Reason string }
	_ = json.Unmarshal(data, &e)
	if code == http.StatusUnauthorized {
		return fmt.Errorf("CouchDB refused the login in .env (COUCHDB_USER, COUCHDB_PASSWORD)")
	}
	return fmt.Errorf("CouchDB: %s %s: %d %s %s", method, path, code, e.Error, e.Reason)
}

// nameDoc keeps the vault's own name in its database, in a local document
// (never replicated to the devices), since a slug loses its capitals.
const nameDoc = "/_local/homelab-vault"

// Create makes the vault's database; false when it was there already.
// LiveSync writes its own first documents when the first device sets up.
func (c *CouchDB) Create(ctx context.Context, name string) (bool, error) {
	path := "/" + url.PathEscape(Database(name))
	code, data, err := c.do(ctx, http.MethodPut, path, nil)
	created := false
	switch {
	case err != nil:
		return false, err
	case code == http.StatusPreconditionFailed:
	case code/100 == 2:
		created = true
	default:
		return false, c.fail("PUT", path, code, data)
	}
	if created || c.name(ctx, Database(name)) == "" {
		code, data, err = c.do(ctx, http.MethodPut, path+nameDoc, map[string]string{"name": name})
		if err != nil {
			return created, err
		}
		if code/100 != 2 {
			return created, c.fail("PUT", path+nameDoc, code, data)
		}
	}
	return created, nil
}

// Has reports whether the vault has its database.
func (c *CouchDB) Has(ctx context.Context, name string) bool {
	code, _, err := c.do(ctx, http.MethodGet, "/"+url.PathEscape(Database(name)), nil)
	return err == nil && code == http.StatusOK
}

// name is the vault's own name kept in its database; empty when none is.
func (c *CouchDB) name(ctx context.Context, db string) string {
	code, data, err := c.do(ctx, http.MethodGet, "/"+url.PathEscape(db)+nameDoc, nil)
	if err != nil || code/100 != 2 {
		return ""
	}
	var doc struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(data, &doc)
	return doc.Name
}

// databases are the vaults' databases (obsidian-<slug>).
func (c *CouchDB) databases(ctx context.Context) ([]string, error) {
	code, data, err := c.do(ctx, http.MethodGet, "/_all_dbs", nil)
	if err != nil {
		return nil, err
	}
	if code/100 != 2 {
		return nil, c.fail("GET", "/_all_dbs", code, data)
	}
	var all []string
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	var out []string
	for _, db := range all {
		if strings.HasPrefix(db, Prefix) {
			out = append(out, db)
		}
	}
	sort.Strings(out)
	return out, nil
}

// conflicts counts the documents with versions to choose between.
func (c *CouchDB) conflicts(ctx context.Context, db string) (int, error) {
	path := "/" + url.PathEscape(db) + "/_find"
	n := 0
	bookmark := ""
	for page := 0; page < 100; page++ {
		q := map[string]any{"selector": map[string]any{"_id": map[string]any{"$gt": nil}}, "conflicts": true, "fields": []string{"_id", "_conflicts"}, "limit": 1000}
		if bookmark != "" {
			q["bookmark"] = bookmark
		}
		code, data, err := c.do(ctx, http.MethodPost, path, q)
		if err != nil {
			return 0, err
		}
		if code/100 != 2 {
			return 0, c.fail("POST", path, code, data)
		}
		var res struct {
			Docs []struct {
				Conflicts []string `json:"_conflicts"`
			} `json:"docs"`
			Bookmark string `json:"bookmark"`
		}
		if err := json.Unmarshal(data, &res); err != nil {
			return 0, err
		}
		for _, d := range res.Docs {
			if len(d.Conflicts) > 0 {
				n++
			}
		}
		if len(res.Docs) < 1000 || res.Bookmark == "" || res.Bookmark == bookmark {
			break
		}
		bookmark = res.Bookmark
	}
	return n, nil
}

// busy are the databases a replication or compaction works on now.
func (c *CouchDB) busy(ctx context.Context) (map[string]bool, error) {
	code, data, err := c.do(ctx, http.MethodGet, "/_active_tasks", nil)
	if err != nil {
		return nil, err
	}
	if code/100 != 2 {
		return nil, c.fail("GET", "/_active_tasks", code, data)
	}
	var tasks []struct {
		Database string `json:"database"`
		Source   string `json:"source"`
		Target   string `json:"target"`
	}
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, t := range tasks {
		for _, db := range []string{t.Database, t.Source, t.Target} {
			// A shard's name (shards/00000000-7fffffff/obsidian-x.1700000000)
			// or a replication's URL ends in the database's.
			db = strings.TrimSuffix(db, "/")
			if i := strings.LastIndex(db, "/"); i >= 0 {
				db = db[i+1:]
			}
			if i := strings.LastIndex(db, "."); i > 0 {
				db = db[:i]
			}
			if db != "" {
				out[db] = true
			}
		}
	}
	return out, nil
}

// Vaults are CouchDB's vaults with their state. LiveSync's devices talk to
// CouchDB only while they sync, so there is no list of devices to give.
func (c *CouchDB) Vaults(ctx context.Context, address string) ([]Vault, error) {
	dbs, err := c.databases(ctx)
	if err != nil {
		return nil, err
	}
	busy, err := c.busy(ctx)
	if err != nil {
		return nil, err
	}
	var out []Vault
	for _, db := range dbs {
		name := c.name(ctx, db)
		if name == "" {
			name = strings.TrimPrefix(db, Prefix)
		}
		n, err := c.conflicts(ctx, db)
		if err != nil {
			return nil, err
		}
		v := Vault{Name: name, Via: ViaLiveSync, Devices: []Device{}, Conflicts: n, Address: address}
		v.State = state(n, busy[db], nil)
		out = append(out, v)
	}
	return out, nil
}
