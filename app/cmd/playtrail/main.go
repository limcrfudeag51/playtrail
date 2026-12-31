// Command playtrail is the Playtrail server and its maintenance tools.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "golang.org/x/crypto/x509roots/fallback" // built-in CA certificates: also works on a bare Alpine image
	_ "time/tzdata"                            // built-in time zones (PLAYTRAIL_TZ=Europe/Amsterdam)

	"playtrail/internal/migrate"
	"playtrail/internal/server"
	"playtrail/internal/store"
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  playtrail serve                                 start the server
  playtrail reset-2fa [user]                      switch two-step login off, for the main user or the one named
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
	case "reset-2fa":
		err = resetTwoFactor(strings.Join(os.Args[2:], ""))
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

// resetTwoFactor is the way back in for someone who lost their phone and their recovery codes. It works while the server runs.
func resetTwoFactor(name string) error {
	p := filepath.Join(dataDir(), "playtrail.db")
	if _, err := os.Stat(p); err != nil { // opening it would make an empty one
		return err
	}
	st, err := store.Open(p)
	if err != nil {
		return err
	}
	defer st.Close()
	name = strings.ToLower(strings.TrimSpace(name))
	main := os.Getenv("PLAYTRAIL_USERNAME")
	if main == "" {
		main = st.Setting("username", "admin")
	}
	var added int
	if err := st.DB.QueryRow(`SELECT count(*) FROM users WHERE name=?`, name).Scan(&added); err != nil {
		return err
	}
	if added == 0 && name == strings.ToLower(strings.TrimSpace(main)) {
		name = "" // the main user, by name
	}
	was, err := server.ResetTwoFactor(st, name)
	if err != nil {
		return err
	}
	if !was {
		return errors.New("two-step login is not on for this user; leave the name out for the main user")
	}
	fmt.Println("Two-step login is off. Log in with your password and set it up again in Settings.")
	return nil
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
