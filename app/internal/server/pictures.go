package server

import (
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

// Choosing pictures: the list in Settings → Library → Pictures and the suggestions, which the Edit window also shows.

// undoFor is how long a replaced picture is kept.
const undoFor = time.Hour

// pictureItems lists artists and albums without a picture, or with ?all all of them.
func (s *Server) pictureItems(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	items, total, err := s.St.PictureItems(q.Has("all"), q.Get("q"), limit, max(offset, 0))
	if err != nil {
		s.Log.Error("listing pictures", "err", err)
		jsonErr(w, 500, "Something went wrong")
		return
	}
	jsonOK(w, map[string]any{"items": items, "total": total})
}

// suggestions looks for pictures to choose from at the sources that are switched on.
func (s *Server) suggestions(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), pathID(r)
	if (kind != "artist" && kind != "album") || id <= 0 || s.Art == nil {
		jsonErr(w, 400, "This is not possible")
		return
	}
	found, err := s.Art.Suggest(r.Context(), kind, id)
	if err != nil {
		if r.Context().Err() == nil {
			jsonErr(w, 404, "Not found")
		}
		return
	}
	if found.Offers == nil {
		found.Offers = []artwork.Offer{}
	}
	jsonOK(w, map[string]any{"items": found.Offers, "partly": found.Partly, "libraries": found.Libraries, "off": !s.Art.Searching()})
}

// suggested serves the small version of a suggestion, so the browser never contacts the source itself.
func (s *Server) suggested(w http.ResponseWriter, r *http.Request) {
	if s.Art != nil {
		if b, ok := s.Art.Preview(r.PathValue("id")); ok {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "private, max-age=3600")
			w.Write(b)
			return
		}
	}
	http.NotFound(w, r)
}

// usePicture gives an item a picture someone chose. The old one stays for undoFor, so putBack can use it.
func (s *Server) usePicture(w http.ResponseWriter, kind string, id int64, picture string) {
	undo, err := s.St.ChoosePicture(kind, id, picture, time.Now())
	if err != nil {
		s.St.DeleteUnreferencedImage(s.Art.Dir, picture)
		s.curateErr(w, "choosing a picture", err)
		return
	}
	s.dropOldPictures(time.Now())
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "image": picture, "undo": undo})
}

func (s *Server) dropOldPictures(now time.Time) {
	if err := s.St.DropRetired(filepath.Join(s.Cfg.DataDir, "images"), now.Add(-undoFor)); err != nil {
		s.Log.Error("deleting replaced pictures", "err", err)
	}
}

// putBack undoes a choice.
func (s *Server) putBack(w http.ResponseWriter, kind string, id int64, to store.PictureUndo) {
	image, err := s.St.PutPictureBack(kind, id, to)
	switch {
	case errors.Is(err, store.ErrPictureGone), errors.Is(err, store.ErrPictureNewer):
		jsonErr(w, 409, err.Error())
		return
	case err != nil:
		s.curateErr(w, "putting a picture back", err)
		return
	}
	if now := *to.Now; now != "" && now != image {
		s.St.DeleteUnreferencedImage(s.Art.Dir, now)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "image": image})
}

// keepDrawn keeps the drawn cover: the item leaves the list and is not looked up by itself any more.
func (s *Server) keepDrawn(w http.ResponseWriter, kind string, id int64) {
	was := store.PictureUndo{Image: s.St.Image(kind, id), Decided: s.St.PictureDecision(kind, id), Now: new(string)}
	if was.Image != "" {
		jsonErr(w, 409, "This already has a picture")
		return
	}
	if err := s.St.DecidePicture(kind, id, store.PictureNone); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "undo": was})
}

// acceptErr says why a suggestion could not be used.
func acceptErr(err error) string {
	if errors.Is(err, artwork.ErrGone) {
		return "This suggestion has expired"
	}
	return userImageErr(err)
}
