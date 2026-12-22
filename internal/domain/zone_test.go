package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// mailZone is a Cloudflare with one zone, as its API answers: records found
// by exact name, changed by ID, their comments kept. Every write is noted.
type mailZone struct {
	records []map[string]any
	ingress []map[string]any
	writes  []string
}

func (z *mailZone) client(t *testing.T) *Cloudflare {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := func(v any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": v}) }
		body, _ := io.ReadAll(r.Body)
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		id, one := strings.CutPrefix(r.URL.Path, "/zones/z1/dns_records/")
		at := slices.IndexFunc(z.records, func(rec map[string]any) bool { return rec["id"] == id })
		if r.Method != http.MethodGet && strings.HasPrefix(r.URL.Path, "/zones") {
			z.writes = append(z.writes, r.Method+" "+id)
		}
		switch {
		case r.URL.Path == "/zones":
			ok([]map[string]string{{"id": "z1"}})
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodGet:
			ok(map[string]any{"config": map[string]any{"ingress": z.ingress}})
		case strings.HasSuffix(r.URL.Path, "/configurations") && r.Method == http.MethodPut:
			raw, _ := json.Marshal(in["config"].(map[string]any)["ingress"])
			z.ingress = nil
			_ = json.Unmarshal(raw, &z.ingress)
			ok(nil)
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodGet:
			name := r.URL.Query().Get("name")
			if name == "" {
				t.Error("asked for every record of the zone, not one name's")
			}
			hits := []map[string]any{}
			for _, rec := range z.records {
				if rec["name"] == name {
					hits = append(hits, rec)
				}
			}
			ok(hits)
		case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodPost:
			in["id"] = fmt.Sprintf("new%d", len(z.records))
			z.records = append(z.records, in)
			ok(in)
		case one && at >= 0 && r.Method == http.MethodPut:
			in["id"] = id
			z.records[at] = in
			ok(in)
		case one && at >= 0 && r.Method == http.MethodDelete:
			z.records = slices.Delete(z.records, at, at+1)
			ok(nil)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	cf := NewCloudflare("tok")
	cf.BaseURL = srv.URL
	return cf
}

func (z *mailZone) named(name string) map[string]any {
	for _, rec := range z.records {
		if rec["name"] == name {
			return rec
		}
	}
	return nil
}

const (
	testProxy  = "http://nginx-proxy-manager:80"
	testTunnel = "tun-1.cfargotunnel.com"
)

// The household's mail lives in the same zone: whatever the homelab does
// with its own names, MX, SPF, DKIM, DMARC and Proton's verification stay
// byte for byte, even when an app is given one of their names.
func TestMailRecordsAreNeverTouched(t *testing.T) {
	mail := []map[string]any{
		{"id": "mx1", "name": "example.test", "type": "MX", "content": "mail.protonmail.ch", "priority": 10.0},
		{"id": "mx2", "name": "example.test", "type": "MX", "content": "mailsec.protonmail.ch", "priority": 20.0},
		{"id": "spf", "name": "example.test", "type": "TXT", "content": "v=spf1 include:_spf.protonmail.ch ~all"},
		{"id": "proton", "name": "example.test", "type": "TXT", "content": "protonmail-verification=0000"},
		{"id": "dkim1", "name": "protonmail._domainkey.example.test", "type": "CNAME", "content": "protonmail.domainkey.d0000.domains.proton.ch"},
		{"id": "dkim2", "name": "protonmail2._domainkey.example.test", "type": "CNAME", "content": "protonmail2.domainkey.d0000.domains.proton.ch"},
		{"id": "dmarc", "name": "_dmarc.example.test", "type": "TXT", "content": "v=DMARC1; p=quarantine"},
		{"id": "sub", "name": "mail.example.test", "type": "MX", "content": "mail.protonmail.ch", "priority": 10.0},
	}
	z := &mailZone{ingress: []map[string]any{{"service": "http_status:404"}}}
	for _, r := range mail {
		z.records = append(z.records, maps.Clone(r))
	}
	cf, ctx := z.client(t), context.Background()
	tun := Tunnel{AccountID: "acct", ID: "tun-1"}
	hosts := []string{"photos.example.test", "mail.example.test", "example.test", "_dmarc.example.test", "protonmail._domainkey.example.test"}

	pub, err := Publish(ctx, cf, tun, "example.test", hosts, testProxy)
	if err != nil {
		t.Fatal(err)
	}
	if len(pub.DNS) != 1 || pub.DNS["photos.example.test"] != "created" || len(pub.Left) != 4 {
		t.Errorf("published %v, left %q", pub.DNS, pub.Left)
	}
	if len(z.ingress) != 2 || z.ingress[0]["hostname"] != "photos.example.test" {
		t.Errorf("a name left alone went in the tunnel: %v", z.ingress)
	}
	for _, name := range []string{"example.test", "_dmarc.example.test", "protonmail._domainkey.example.test"} {
		if _, err := cf.UpsertHome(ctx, "z1", name, "10.0.0.30"); err == nil {
			t.Errorf("the home record was written over %s", name)
		}
	}
	if _, err := cf.UpsertHome(ctx, "z1", "*.example.test", "10.0.0.30"); err != nil {
		t.Error(err)
	}
	if un, err := Unpublish(ctx, cf, tun, "example.test", hosts, testProxy); err != nil || strings.Join(un.Removed, ",") != "photos.example.test" {
		t.Errorf("unpublished: %+v %v", un, err)
	}
	for i, want := range mail {
		if got := z.records[i]; !maps.Equal(got, want) {
			t.Errorf("%s changed: %v, was %v", want["id"], got, want)
		}
	}
	if len(z.records) != len(mail)+1 {
		t.Errorf("records after: %v", z.records)
	}
}

// Only a record with the homelab's comment is changed or deleted; one the
// household made is left, and said.
func TestOnlyTheHomelabsOwnCNAMEsChange(t *testing.T) {
	const host = "photos.example.test"
	tun := Tunnel{AccountID: "acct", ID: "tun-1"}
	for name, c := range map[string]struct {
		content, comment string
		proxied          bool
		published, left  string // what Publish did, or why it left it
		removed          bool   // Unpublish takes it away
	}{
		"the homelab's, from an older tunnel":  {"old.cfargotunnel.com", Comment, true, "updated", "", true},
		"the homelab's, proxy turned off":      {testTunnel, Comment, false, "updated", "", true},
		"the homelab's, as it should be":       {testTunnel, Comment, true, "unchanged", "", true},
		"by hand, to another host":             {"photos.example.net", "", true, "", host + " points at photos.example.net", false},
		"by hand, with a comment of its own":   {"photos.example.net", "my photo site", true, "", host + " points at photos.example.net", false},
		"by hand, already at this tunnel":      {testTunnel, "", true, "unchanged", "", false},
		"by hand, at this tunnel, not proxied": {testTunnel, "", false, "", host + " points at this tunnel, but not through Cloudflare's proxy", false},
		"the homelab's words inside another's": {"photos.example.net", "not managed by homelab", true, "", host + " points at photos.example.net", false},
	} {
		t.Run(name, func(t *testing.T) {
			before := map[string]any{"id": "r1", "name": host, "type": "CNAME", "content": c.content, "proxied": c.proxied, "comment": c.comment}
			z := &mailZone{records: []map[string]any{maps.Clone(before)}, ingress: []map[string]any{{"service": "http_status:404"}}}
			cf, ctx := z.client(t), context.Background()
			pub, err := Publish(ctx, cf, tun, "example.test", []string{host}, testProxy)
			if err != nil {
				t.Fatal(err)
			}
			if pub.DNS[host] != c.published || strings.Join(pub.Left, "") != c.left {
				t.Errorf("published %v, left %q", pub.DNS, pub.Left)
			}
			if c.comment != Comment && !maps.Equal(z.named(host), before) {
				t.Errorf("the household's record changed: %v", z.named(host))
			}
			if c.published == "updated" && (z.named(host)["content"] != testTunnel || z.named(host)["proxied"] != true) {
				t.Errorf("not put right: %v", z.named(host))
			}
			if action, why, err := cf.UpsertCNAME(ctx, "z1", host, testTunnel); err != nil || (action == "left") != (c.left != "") || (why != "") != (c.left != "") {
				t.Errorf("asked by itself: %q %q %v", action, why, err)
			}
			un, err := Unpublish(ctx, cf, tun, "example.test", []string{host}, testProxy)
			if err != nil {
				t.Fatal(err)
			}
			if gone := z.named(host) == nil; gone != c.removed || (len(un.Removed) == 1) != c.removed || (len(un.Left) == 1) == c.removed {
				t.Errorf("gone %v (want %v): %+v", gone, c.removed, un)
			}
			if c.comment != Comment && len(z.writes) != 0 {
				t.Errorf("wrote to the household's record: %v", z.writes)
			}
		})
	}
}

// A record made by hand stays at the tunnel, so an app kept home only that a
// catch-all still carries is said to be open, not called home only.
func TestAHandMadeRecordStillCarried(t *testing.T) {
	z := &mailZone{
		records: []map[string]any{{"id": "r1", "name": "photos.example.test", "type": "CNAME", "content": testTunnel, "proxied": true}},
		ingress: []map[string]any{{"hostname": "photos.example.test", "service": testProxy}, {"service": testProxy}},
	}
	un, err := Unpublish(context.Background(), z.client(t), Tunnel{AccountID: "acct", ID: "tun-1"}, "example.test", []string{"photos.example.test"}, testProxy)
	if err != nil || len(un.StillPublic) != 1 || !strings.Contains(un.StillPublic[0], "its record in Cloudflare DNS points at the tunnel") || len(z.writes) != 0 {
		t.Errorf("%+v %v, writes %v", un, err, z.writes)
	}
}
