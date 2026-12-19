package storage

import (
	"reflect"
	"strings"
	"testing"
)

// The apps' named volumes, largest first; an
// anonymous volume (a hash) and an empty one are left out.
func TestNamedVolumes(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	got := NamedVolumes(
		[]string{"moneymatter-db", "immich-pgdata", hash, "immich-model-cache", "loose"},
		[]float64{2e8, 3e9, 5e9, 0, 4e3},
	)
	want := []Folder{{App: "immich-pgdata", Bytes: 3e9}, {App: "moneymatter-db", Bytes: 2e8}, {App: "loose", Bytes: 4e3}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if anonymous("short") || !anonymous(hash) || anonymous(strings.Repeat("zz", 32)) {
		t.Fatal("anonymous reads a hash wrong")
	}
}
