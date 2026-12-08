// Command playtrail is the Playtrail server and its maintenance tools.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	_ "golang.org/x/crypto/x509roots/fallback" // built-in CA certificates: also works on a bare Alpine image
	_ "time/tzdata"                            // built-in time zones (PLAYTRAIL_TZ=Europe/Amsterdam)

	"playtrail/internal/migrate"
	"playtrail/internal/store"
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  playtrail serve                                 start the server
  playtrail migrate-from-koito <koito-data-dir>   copy Koito data to Playtrail (safe to repeat)
  playtrail verify-koito <koito-data-dir>         compare the old and new counts`)
	os.Exit(2)
}

func dataDir() string {
	if d := os.Getenv("PLAYTRAIL_DATA_DIR"); d != "" {
		return d
	}
	return "/data"
}

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "migrate-from-koito", "verify-koito":
		if len(os.Args) < 3 {
			usage()
		}
		err = migrateCmd(os.Args[1], os.Args[2])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func migrateCmd(cmd, koitoDir string) error {
	dd := dataDir()
	if err := os.MkdirAll(dd, 0o755); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(dd, "playtrail.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	if cmd == "migrate-from-koito" {
		res, err := migrate.FromKoito(st, koitoDir, dd)
		if err != nil {
			return err
		}
		fmt.Printf("newly copied: %d listens, %d API keys, %d image files (artists/albums/tracks updated: %d/%d/%d)\n",
			res.Listens, res.Tokens, res.Images, res.Artists, res.Albums, res.Tracks)
	}
	src, done, err := migrate.OpenSource(koitoDir)
	if err != nil {
		return err
	}
	defer done()
	bad, err := migrate.Verify(src, st.DB, os.Stdout)
	if err != nil {
		return err
	}
	if bad > 0 {
		return fmt.Errorf("%d differences found", bad)
	}
	fmt.Println("\nEverything matches.")
	return nil
}
