package server

import (
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const maxUpload = 12 << 20

func isUserImageErr(msg string) bool {
	for _, p := range []string{
		"that is not a valid link",
		"username or password",
		"local host names",
		"private or local IP",
		"download failed",
		"the picture is too small",
		"the picture is too large",
		"WebP pictures",
	} {
		if strings.HasPrefix(msg, p) {
			return true
		}
	}
	return false
}

// setImage changes the picture of an artist or album: a pasted link, an uploaded file, or "search again".
func (s *Server) setImage(w http.ResponseWriter, r *http.Request) {
	kind, id := r.PathValue("kind"), pathID(r)
	if (kind != "artist" && kind != "album") || id <= 0 || s.Art == nil {
		jsonErr(w, 400, "This is not possible")
		return
	}
	var picture string
	var err error
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt == "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1<<20)
		f, _, ferr := r.FormFile("file")
		if ferr != nil {
			jsonErr(w, 400, "Choose a file")
			return
		}
		s.RestoreMu.RLock()
		defer s.RestoreMu.RUnlock()
		defer f.Close()
		var raw []byte
		if raw, err = io.ReadAll(io.LimitReader(f, maxUpload)); err == nil {
			picture, err = s.Art.FromBytes(raw)
		}
	} else {
		var in struct {
			URL    string
			Search bool
		}
		if !decode(w, r, &in) {
			return
		}
		s.RestoreMu.RLock()
		defer s.RestoreMu.RUnlock()
		if in.Search {
			found, rerr := s.Art.Refresh(r.Context(), kind, id)
			if rerr != nil {
				jsonErr(w, 404, "Not found")
				return
			}
			if !found {
				jsonErr(w, 404, "No new picture found")
				return
			}
			s.Changed()
			jsonOK(w, map[string]any{"ok": true})
			return
		}
		picture, err = s.Art.FromURL(r.Context(), strings.TrimSpace(in.URL))
	}
	if err != nil {
		msg := "That is not a usable picture"
		if isUserImageErr(err.Error()) {
			msg = err.Error()
		}
		jsonErr(w, 400, msg)
		return
	}
	prev := s.St.Image(kind, id)
	if err := s.St.SetImage(kind, id, picture); err != nil {
		_ = os.RemoveAll(filepath.Join(s.Art.Dir, picture[:2], picture))
		jsonErr(w, 500, "Saving failed")
		return
	}
	if prev != "" && prev != picture {
		s.St.DeleteUnreferencedImage(s.Art.Dir, prev)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "image": picture})
}

func (s *Server) mergeArtist(w http.ResponseWriter, r *http.Request) {
	var in struct{ Into int64 }
	if !decode(w, r, &in) {
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	fromID := pathID(r)
	oldImg := s.St.Image("artist", fromID)
	if err := s.St.MergeArtists(fromID, in.Into); err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	if oldImg != "" && s.Art != nil {
		s.St.DeleteUnreferencedImage(s.Art.Dir, oldImg)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "into": in.Into})
}

func (s *Server) splitArtist(w http.ResponseWriter, r *http.Request) {
	var in struct{ Names []string }
	if !decode(w, r, &in) {
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	oldImg := s.St.Image("artist", pathID(r))
	ids, err := s.St.SplitArtist(pathID(r), in.Names)
	if err != nil {
		jsonErr(w, 400, err.Error())
		return
	}
	if oldImg != "" && s.Art != nil {
		s.St.DeleteUnreferencedImage(s.Art.Dir, oldImg)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "ids": ids})
}
