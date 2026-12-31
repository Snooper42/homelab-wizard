package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/requests"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// Asked for on a phone and homelab serve ended the moment it answered: the phone's next page and the iPad's both have
// it, once, from a server that knows only what is on the disk. A device that may only look sees it and changes nothing.
func TestARequestOutlivesTheServer(t *testing.T) {
	clitest.FakeDocker(t, []docker.FakeContainer{})
	t.Setenv(asCLI, "1")
	root, _ := clitest.RepoCopy(t, "PHONE_COMPANION=true")
	t.Cleanup(requests.Wait)
	serve := func() (http.Handler, *companion.Store) {
		h, err := newHomelab(&ui.UI{Out: &strings.Builder{}}, root)
		if err != nil {
			t.Fatal(err)
		}
		store := companion.NewStore(companion.StorePath(root))
		return (&companion.Server{Store: store, Methods: h.ServeCmd().ServedMethods()}).Handler(), store
	}
	h, store := serve()
	phone, _ := paired(t, store, "iPhone", true, "")
	looks, _ := paired(t, store, "iPad", false, "")
	call := func(token, name, args string) (int, requests.List, string) {
		t.Helper()
		code, _, body := ask(h, onTailnet, token, http.MethodPost, "/api/call/"+name, args)
		var got struct {
			Result requests.List `json:"result"`
		}
		_ = json.Unmarshal([]byte(body), &got)
		if len(got.Result.Rows) == 0 && got.Result.Version == "" {
			_ = json.Unmarshal([]byte(body), &got.Result)
		}
		return code, got.Result, body
	}
	fargo := `[{"kind":"movies","id":275,"title":"Fargo","year":1996}]`
	if code, l, body := call(phone, "RequestsAsk", fargo); code != http.StatusOK || len(l.Rows) != 1 {
		t.Fatalf("%d %s", code, body)
	}
	h, _ = serve()
	if code, _, _ := call(looks, "RequestsAsk", fargo); code == http.StatusOK {
		t.Error("a device that may only look asked for one")
	}
	for name, token := range map[string]string{"the phone": phone, "the iPad": looks} {
		code, l, body := call(token, "Requests", `[""]`)
		if code != http.StatusOK || len(l.Rows) != 1 || l.Rows[0].Title.Title != "Fargo" || l.Rows[0].By != "iPhone" || l.Rows[0].State != requests.Sending {
			t.Errorf("%s: %d %s", name, code, body)
		}
		if _, again, body := call(token, "Requests", `["`+l.Version+`"]`); !again.Same || len(body) > 120 {
			t.Errorf("%s, nothing changed: %s", name, body)
		}
	}
	if code, l, body := call(phone, "RequestsRemove", `["movies",275]`); code != http.StatusOK || len(l.Rows) != 0 {
		t.Errorf("%d %s", code, body)
	}
}
