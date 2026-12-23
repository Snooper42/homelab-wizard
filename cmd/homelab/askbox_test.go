package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	askbox "github.com/Snooper42/homelab-wizard/internal/ask"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// The Ask box from a phone: a member asks about their own money and sees
// neither what it cost nor its limit; a wall screen, which anyone walking
// past could use, may not ask at all; the key never comes back.
func TestAskFromAPhone(t *testing.T) {
	const key = "sk-ant-api03-PLANTEDaskboxkey0123456789"
	asked := 0
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat" {
			asked++
			_, _ = io.WriteString(w, `{"message":{"content":"{\"what\":\"spent\",\"categories\":[],\"payee\":\"\",\"from\":\"2026-01-01\",\"to\":\"2026-01-31\",\"compare\":false}"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"version":"1","models":[{"name":"llama3.2:latest"}]}`)
	}))
	defer ollama.Close()
	t.Setenv("OLLAMA_HOST", strings.TrimPrefix(ollama.URL, "http://"))
	h := memberHomelab(t, []people.Person{sam})
	env := filepath.Join(h.Root, ".env")
	if err := os.WriteFile(env, []byte("ASK_WITH=claude\nASK_MODEL=m\nASK_KEY="+key+"\nASK_LIMIT=20\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := h.serveCmd().PhoneMethods()
	owner := companion.WithCaller(context.Background(), companion.Device{ID: "p1", Name: "iPhone", CanChange: true})
	member := companion.WithCaller(context.Background(), companion.Device{ID: "s1", Name: "Sam's iPhone", Person: "sam"})
	wall := companion.WithCaller(context.Background(), companion.Device{ID: "w1", Name: "Hall screen", Kiosk: true})
	state := func(ctx context.Context) askbox.State {
		t.Helper()
		v, _, err := m["AskState"].Call(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := json.Marshal(v); strings.Contains(string(b), "PLANTED") {
			t.Fatalf("the key came back: %s", b)
		}
		return v.(askbox.State)
	}
	if st := state(owner); st.Name != "Claude" || st.Limit != 20 {
		t.Errorf("the owner's: %+v", st)
	}
	if st := state(member); st != (askbox.State{With: "claude", Name: "Claude"}) {
		t.Errorf("a member's says more than who answers: %+v", st)
	}
	if st := state(wall); st != (askbox.State{}) {
		t.Errorf("a wall screen's: %+v", st)
	}
	if set := m["SetAsk"]; !set.Change || !set.Private || set.Member {
		t.Errorf("SetAsk needs a device that may make changes, over https, the owner's: %+v", set)
	}
	if _, _, err := m["SetAsk"].Call(owner, []json.RawMessage{json.RawMessage(`{"ollama":true}`)}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(env); strings.Contains(string(data), "PLANTED") {
		t.Error("the key stays though Ollama was picked")
	}
	if ask := m["Ask"]; ask.Finances != companion.FinancesView || !ask.Member {
		t.Errorf("Ask needs a phone that sees Finances, over https: %+v", ask)
	}
	q := []json.RawMessage{json.RawMessage(`"how much?"`), json.RawMessage(`["Food"]`)}
	if _, _, err := m["Ask"].Call(wall, q); err == nil || asked != 0 {
		t.Errorf("a wall screen asked: %v", err)
	}
	if v, _, err := m["Ask"].Call(member, q); err != nil || v.(askbox.Question).What != "spent" || asked != 1 {
		t.Errorf("a member's question: %+v, %v", v, err)
	}
	if _, _, err := m["Ask"].Call(owner, q[:1]); err == nil {
		t.Error("asked without the categories")
	}
}
