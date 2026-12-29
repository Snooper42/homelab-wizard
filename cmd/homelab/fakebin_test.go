package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
)

// asFakeCommand runs the fake command this process was started as, and
// reports false when it is the test binary itself.
func asFakeCommand() bool {
	return clitest.AsFakeCommand(func() {
		if strings.HasPrefix(filepath.Base(os.Args[0]), "sqlite3") {
			os.Exit(fakeSQLite(os.Args[1:]))
		}
		// The engines' Python (media_test.go): this binary under its own name.
		if fixture := os.Getenv(fakePython); fixture != "" {
			os.Exit(fakePythonMain(fixture, os.Args[1:]))
		}
	})
}

// fakeSQLite stands in for the sqlite3 command (sqlite3 <file> <query>), with
// the real SQLite the homelab itself uses: one answer a line, or the error
// and exit 1.
func fakeSQLite(args []string) int {
	db, err := sql.Open("sqlite", args[0])
	if err == nil {
		defer db.Close()
		var rows *sql.Rows
		if rows, err = db.Query(args[1]); err == nil {
			defer rows.Close()
			for rows.Next() {
				var line string
				if err = rows.Scan(&line); err == nil {
					fmt.Println(line)
				}
			}
			err = rows.Err()
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	return 0
}
