package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Settings → Library → Pictures: the list to choose pictures from, and what someone decided there.

// What someone decided about the picture of an item. Nothing replaces such a picture by itself any more.
const (
	PictureChosen = "chosen" // this picture
	PictureNone   = "none"   // no picture: keep the drawn one
	PictureKept   = "kept"   // from before choices were written down: it may be someone's own, so Navidrome leaves it
)

// ownPicture is the SQL for that decision about item x; its kind is filled in.
func ownPicture(kind string) string {
	return `(SELECT v FROM settings WHERE k='own_picture:` + kind + `:'||x.id)`
}

func ownPictureKey(kind string, id int64) string { return fmt.Sprintf("own_picture:%s:%d", kind, id) }

// PictureDecision returns PictureChosen, PictureNone or "" when nobody decided anything.
func (s *Store) PictureDecision(kind string, id int64) string {
	return s.Setting(ownPictureKey(kind, id), "")
}

// DecidePicture remembers a decision; "" forgets it.
func (s *Store) DecidePicture(kind string, id int64, what string) error {
	if _, err := imageTable(kind); err != nil {
		return err
	}
	if what == "" {
		return s.DeleteSetting(ownPictureKey(kind, id))
	}
	return s.SetSetting(ownPictureKey(kind, id), what)
}

// KeepCovers runs once: earlier versions did not write down which covers someone chose, so the ones there are stay.
func (s *Store) KeepCovers() error {
	const done = "covers_kept_v1"
	if s.Setting(done, "") != "" {
		return nil
	}
	_, err := s.DB.Exec(`INSERT OR IGNORE INTO settings(k,v) SELECT 'own_picture:album:'||id,? FROM albums WHERE image!='' UNION ALL SELECT ?,'1'`, PictureKept, done)
	return err
}

// PictureItem is an artist or album in the list.
type PictureItem struct {
	Kind     string `json:"kind"`
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Sub      string `json:"sub,omitempty"` // the artist of an album
	ArtistID int64  `json:"artistId,omitempty"`
	Image    string `json:"image,omitempty"`
	Count    int    `json:"count"`
}

// PictureItems lists artists and albums together, most listened first: the ones without a picture, or with all every one.
// q searches names, and for an album also its artist. total is how many there are without limit.
func (s *Store) PictureItems(all bool, q string, limit, offset int) (items []PictureItem, total int, err error) {
	q = typed(q)
	where := func(kind string) string {
		w := `1`
		if !all {
			w = `(x.image IS NULL OR x.image='') AND coalesce(` + ownPicture(kind) + `,'')!='none'`
		}
		if q != "" {
			names := `x.id IN (SELECT item_id FROM aliases WHERE kind='` + kind + `' AND lgmatch(key,?1)<9)`
			if kind == "album" {
				names += ` OR x.id IN (SELECT aa.album_id FROM album_artists aa JOIN aliases a ON a.kind='artist' AND a.item_id=aa.artist_id WHERE lgmatch(a.key,?1)<9)`
			}
			w += ` AND (` + names + `)`
		}
		return w
	}
	rows, err := s.DB.Query(`SELECT *, count(*) OVER () FROM (
		SELECT 'artist' kind, x.id id, x.name title, '' sub, 0 artist, coalesce(x.image,'') image, coalesce(p.c,0) c FROM artists x
			LEFT JOIN (SELECT ta.artist_id i, sum(ts.plays) c FROM track_artists ta JOIN track_stats ts ON ts.track_id=ta.track_id GROUP BY 1) p ON p.i=x.id
			WHERE `+where("artist")+`
		UNION ALL
		SELECT 'album', x.id, x.title, `+albumArtist+`, `+albumArtistID+`, coalesce(x.image,''), coalesce(p.c,0) FROM albums x
			LEFT JOIN (SELECT t.album_id i, sum(ts.plays) c FROM tracks t JOIN track_stats ts ON ts.track_id=t.id GROUP BY 1) p ON p.i=x.id
			WHERE `+where("album")+`
		) ORDER BY c DESC, title COLLATE LGFOLD, kind, id LIMIT ?2 OFFSET ?3`,
		q, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items = []PictureItem{}
	for rows.Next() {
		var it PictureItem
		if err := rows.Scan(&it.Kind, &it.ID, &it.Title, &it.Sub, &it.ArtistID, &it.Image, &it.Count, &total); err != nil {
			return nil, 0, err
		}
		items = append(items, it)
	}
	return items, total, rows.Err()
}

// A picture someone replaced stays for a while, so it can be put back.

const oldPicture = "old_picture:" // + "<picture id>:<kind>:<item id>": the unix time. Items can share a picture, so each has its own

func oldPictureKey(kind string, id int64, image string) string {
	return fmt.Sprintf("%s%s:%s:%d", oldPicture, image, kind, id)
}

var (
	// ErrItemGone: the artist or album was merged or removed meanwhile.
	ErrItemGone = UserError("This no longer exists")
	// ErrPictureGone: what an undo asks for was not the picture of this item, or is deleted by now.
	ErrPictureGone = UserError("The earlier picture is no longer there")
	// ErrPictureNewer: the item got another picture after the choice that is being undone.
	ErrPictureNewer = UserError("The picture has changed again since, so it stays")
)

// PictureUndo is what putting back a choice needs: what the item had before, and what the choice made of it.
type PictureUndo struct {
	Image   string  `json:"image"`
	Decided string  `json:"decided"`
	Now     *string `json:"now"`
}

func pictureOf(tx *sql.Tx, table, kind string, id int64) (image, decided string, err error) {
	err = tx.QueryRow(`SELECT coalesce(image,''),coalesce((SELECT v FROM settings WHERE k=?),'') FROM `+table+` WHERE id=?`, ownPictureKey(kind, id), id).Scan(&image, &decided)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrItemGone
	}
	return image, decided, err
}

func decide(tx *sql.Tx, kind string, id int64, what string) (err error) {
	if what == "" {
		_, err = tx.Exec(`DELETE FROM settings WHERE k=?`, ownPictureKey(kind, id))
	} else {
		_, err = tx.Exec(`INSERT INTO settings(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, ownPictureKey(kind, id), what)
	}
	return err
}

// ChoosePicture gives an item the picture someone chose. The one it had stays until DropRetired, for PutPictureBack.
func (s *Store) ChoosePicture(kind string, id int64, image string, at time.Time) (undo PictureUndo, err error) {
	table, err := imageTable(kind)
	if err != nil {
		return undo, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return undo, err
	}
	defer tx.Rollback()
	undo.Now = &image
	if undo.Image, undo.Decided, err = pictureOf(tx, table, kind, id); err != nil {
		return undo, err
	}
	if err := errors.Join(setImage(tx, table, kind, id, image), decide(tx, kind, id, PictureChosen)); err != nil {
		return undo, err
	}
	if undo.Image != "" && undo.Image != image {
		if _, err := tx.Exec(`INSERT INTO settings(k,v) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, oldPictureKey(kind, id, undo.Image), strconv.FormatInt(at.Unix(), 10)); err != nil {
			return undo, err
		}
	}
	return undo, tx.Commit()
}

// insteadOf is the value of an old_picture key when the item goes back to another picture than the one in that key.
func insteadOf(image, decided, at string) string { return "now:" + image + ":" + decided + " " + at }

// PutPictureBack undoes a choice, as long as nothing else was chosen or found after it. It returns the picture the item
// has then.
func (s *Store) PutPictureBack(kind string, id int64, to PictureUndo) (string, error) {
	table, err := imageTable(kind)
	if err != nil {
		return "", err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	now, decided, err := pictureOf(tx, table, kind, id)
	if err != nil {
		return "", err
	}
	if to.Now == nil || now != *to.Now || now == "" && decided != PictureNone {
		return "", ErrPictureNewer
	}
	if to.Image != "" && to.Image != now {
		var v string
		switch err := tx.QueryRow(`SELECT v FROM settings WHERE k=?`, oldPictureKey(kind, id, to.Image)).Scan(&v); {
		case errors.Is(err, sql.ErrNoRows):
			return "", ErrPictureGone
		case err != nil:
			return "", err
		}
		if v, ok := strings.CutPrefix(v, "now:"); ok { // that picture came from a merge that was undone since
			v, _, _ = strings.Cut(v, " ")
			to.Image, to.Decided, _ = strings.Cut(v, ":")
		}
	}
	switch to.Decided {
	case "", PictureChosen, PictureNone, PictureKept:
	default:
		return "", ErrPictureGone
	}
	if err := errors.Join(setImage(tx, table, kind, id, to.Image), decide(tx, kind, id, to.Decided)); err != nil {
		return "", err
	}
	return to.Image, tx.Commit()
}

// DropRetired deletes the pictures that were replaced before the given time.
func (s *Store) DropRetired(dir string, before time.Time) error {
	rows, err := s.DB.Query(`SELECT k,v FROM settings WHERE k LIKE 'old\_picture:%' ESCAPE '\'`)
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return err
		}
		// 0.6.0-beta.5 and older wrote the item in front of the time, not in the key
		if t, _ := strconv.ParseInt(v[strings.LastIndex(v, " ")+1:], 10, 64); t < before.Unix() {
			gone = append(gone, k)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range gone {
		if err := s.DeleteSetting(k); err != nil {
			return err
		}
		img, _, _ := strings.Cut(strings.TrimPrefix(k, oldPicture), ":")
		s.DeleteUnreferencedImage(dir, img)
	}
	return nil
}
