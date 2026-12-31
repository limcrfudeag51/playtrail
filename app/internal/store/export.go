package store

import (
	"context"
	"database/sql"
	"strings"
)

// EachListen calls fn for every listen, the oldest first, and stops at its first error.
func (s *Store) EachListen(ctx context.Context, fn func(Listen) error) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.ts, l.client, coalesce(l.duration,t.duration), t.title, coalesce(t.mbid,''), al.title, coalesce(al.mbid,''),
		(SELECT group_concat(r, char(30)) FROM (SELECT a.name||char(31)||coalesce(a.mbid,'') r FROM track_artists ta JOIN artists a ON a.id=ta.artist_id
			WHERE ta.track_id=t.id ORDER BY ta.is_primary DESC, a.id))
		FROM listens l JOIN tracks t ON t.id=l.track_id JOIN albums al ON al.id=t.album_id ORDER BY l.ts, l.track_id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var l Listen
		var artists sql.NullString
		if err := rows.Scan(&l.TS, &l.Client, &l.Duration, &l.Track, &l.TrackMBID, &l.Album, &l.AlbumMBID, &artists); err != nil {
			return err
		}
		if artists.String != "" {
			for a := range strings.SplitSeq(artists.String, "\x1e") {
				name, mbid, _ := strings.Cut(a, "\x1f")
				l.Artists, l.ArtistMBIDs = append(l.Artists, name), append(l.ArtistMBIDs, mbid)
			}
		}
		if err := fn(l); err != nil {
			return err
		}
	}
	return rows.Err()
}
