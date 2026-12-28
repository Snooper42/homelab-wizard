package backup

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// SQLiteState is what a restored SQLite database's file turned out to be.
type SQLiteState string

const (
	SQLiteGood    SQLiteState = "good"
	SQLiteMissing SQLiteState = "missing" // no file, or an empty one
	SQLiteDamaged SQLiteState = "damaged"
)

// SQLiteCheckScript says which SQLiteState the database file $1 is in. It
// looks at a copy (with the writes still waiting beside it), so a good file
// is never touched. Only SQLite's own word for damage counts: a check that
// could not be made (no room for the copy, a file it may not read) is an
// error, since a file must not be replaced for that.
const SQLiteCheckScript = `set -e
db="$1"
[ -s "$db" ] || { echo missing; exit 0; }
w="$(mktemp -d)"
trap 'rm -rf "$w"' EXIT
cp "$db" "$w/copy.db"
for s in -wal -journal; do [ ! -f "$db$s" ] || cp "$db$s" "$w/copy.db$s"; done
code=0
said="$(sqlite3 "$w/copy.db" 'PRAGMA integrity_check' 2>&1)" || code=$?
if [ "$said" = ok ]; then echo good; exit 0; fi
case "$said" in
*malformed*|*"not a database"*) echo damaged; exit 0;;
esac
[ $code -ne 0 ] || { echo damaged; exit 0; }
echo "$said" >&2
exit 1`

// SQLitePutScript puts the gzipped copy on stdin in the database file $1's
// place, once it has read whole and passed its check. A file already there
// is renamed with .damaged-$2, and so are the writes waiting beside it
// (they belong to it, not to the copy); nothing is deleted. The copy gets
// that file's owner and mode; with no file, the folder's owner, or $3 where
// that is root (a volume just made), or an app that runs as the household's
// user could only read it. Exit 3 is a copy that is no good (a full
// disk is not one: that fails otherwise). On any failure everything is left
// as it was.
const SQLitePutScript = `set -e
db="$1"; dir="$(dirname "$db")"; new="$db.homelab-loading"
w="$(mktemp -d)"
trap 'rm -rf "$w" "$new"' EXIT
cat > "$w/copy.gz"
gunzip -t "$w/copy.gz" 2>/dev/null || { echo "the copy did not read whole" >&2; exit 3; }
gunzip -c "$w/copy.gz" > "$w/copy.db"
[ -s "$w/copy.db" ] && [ "$(sqlite3 "$w/copy.db" 'PRAGMA integrity_check' 2>&1)" = ok ] || { echo "the copy failed its integrity check" >&2; exit 3; }
mkdir -p "$dir"
cp "$w/copy.db" "$new"
if [ -e "$db" ]; then
  owner="$(stat -c %u:%g "$db")"; mode="$(stat -c %a "$db")"
else
  owner="$(stat -c %u:%g "$dir")"; mode=600
  [ "$owner" != 0:0 ] || owner="$3"
fi
chown "$owner" "$new" || echo "its owner could not be set to $owner" >&2
chmod "$mode" "$new"
for s in "" -wal -shm -journal; do [ ! -e "$db$s" ] || mv "$db$s" "$db.damaged-$2$s"; done
mv "$new" "$db"`

// CheckSQLite is the state of the database file at db, a path under target,
// where source (a folder or a named volume) is mounted.
func CheckSQLite(ctx context.Context, r Runner, source, target, db string) (SQLiteState, error) {
	var out bytes.Buffer
	if err := r.RunTo(ctx, &out, "-v", source+":"+target, SQLiteImage, "sh", "-c", SQLiteCheckScript, "sh", db); err != nil {
		return "", err
	}
	switch s := SQLiteState(strings.TrimSpace(out.String())); s {
	case SQLiteGood, SQLiteMissing, SQLiteDamaged:
		return s, nil
	}
	return "", errors.New("the check gave no answer")
}

// SQLiteCopies are an app's checked copies in dir, the newest first.
func SQLiteCopies(dir, name string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, name+"-*.sqlite.gz"))
	slices.Sort(files) // named by when they were made
	slices.Reverse(files)
	return files
}
