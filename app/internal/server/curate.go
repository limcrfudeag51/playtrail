package server

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"playtrail/internal/artwork"
	"playtrail/internal/store"
)

func (s *Server) curateErr(w http.ResponseWriter, what string, err error) {
	var ue store.UserError
	if errors.As(err, &ue) {
		jsonErr(w, 400, ue.Error())
		return
	}
	s.Log.Error(what, "err", err)
	jsonErr(w, 500, "Saving failed")
}

const maxUpload = 12 << 20

const tooBig = "The picture is too large (at most 12 MB)"

// readUpload reads the "file" of a form upload. msg says what went wrong, in words for the user.
func readUpload(w http.ResponseWriter, r *http.Request) (raw []byte, msg string) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1<<20) // room for the form around the file
	f, _, err := r.FormFile("file")
	if err != nil {
		if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
			return nil, tooBig
		}
		return nil, "Choose a file"
	}
	defer f.Close()
	if raw, err = io.ReadAll(io.LimitReader(f, maxUpload+1)); err != nil {
		return nil, "That is not a usable picture"
	}
	if len(raw) > maxUpload { // read one byte more than allowed, so a cut-off file is never taken for a broken one
		return nil, tooBig
	}
	return raw, ""
}

// userImageErr says in words why a picture was refused: the reason at the end of the error chain, when it is
// one of ours (a link is wrapped as `download failed: Get "…": reason`), and otherwise something general.
func userImageErr(err error) string {
	msg := err.Error()
	reason := msg
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		reason = msg[i+2:]
	}
	for _, p := range []string{
		"that is not a valid link",
		"invalid image link",
		"username or password",
		"local host names",
		"private or local IP",
		"invalid image host",
		"image host has no addresses",
		"image host must resolve only to public addresses",
		"too many redirects",
		"the picture is too small",
		"the picture is too large",
		"WebP pictures",
	} {
		if strings.HasPrefix(msg, p) {
			return msg
		}
		if strings.HasPrefix(reason, p) {
			return reason
		}
	}
	if strings.HasPrefix(msg, "download failed") {
		return "Download failed"
	}
	return "That is not a usable picture"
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
		raw, msg := readUpload(w, r)
		if msg != "" {
			jsonErr(w, 400, msg)
			return
		}
		s.RestoreMu.RLock()
		defer s.RestoreMu.RUnlock()
		picture, err = s.Art.FromBytes(raw)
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
			if len(s.Art.Sources) > 0 && !s.Art.Searching() {
				jsonErr(w, 409, offMsg)
				return
			}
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
		if !s.May("link") {
			jsonErr(w, 409, offMsg)
			return
		}
		picture, err = s.Art.FromURL(r.Context(), strings.TrimSpace(in.URL))
	}
	if err != nil {
		jsonErr(w, 400, userImageErr(err))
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
		s.curateErr(w, "merge artists", err)
		return
	}
	if oldImg != "" && s.Art != nil {
		s.St.DeleteUnreferencedImage(s.Art.Dir, oldImg)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "into": in.Into})
}

// rename handles POST /api/v1/{artists,albums,tracks}/{id}/rename.
func (s *Server) rename(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		if !decode(w, r, &in) {
			return
		}
		s.RestoreMu.RLock()
		defer s.RestoreMu.RUnlock()
		if err := s.St.Rename(kind, pathID(r), in.Name); err != nil {
			s.curateErr(w, "rename "+kind, err)
			return
		}
		s.Changed()
		jsonOK(w, map[string]any{"ok": true})
	}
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
		s.curateErr(w, "split artist", err)
		return
	}
	if oldImg != "" && s.Art != nil {
		s.St.DeleteUnreferencedImage(s.Art.Dir, oldImg)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "ids": ids})
}

// setProfileName sets the name shown in the app; empty goes back to the login name, which itself never changes.
func (s *Server) setProfileName(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	name := strings.Join(strings.Fields(in.Name), " ")
	if utf8.RuneCountInString(name) > 40 || strings.ContainsFunc(name, unicode.IsControl) {
		jsonErr(w, 400, "Use at most 40 characters")
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	if err := s.St.SetSetting("profile_name", name); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true, "name": name})
}

// setAvatar replaces the logged-in user's profile picture with an uploaded JPEG, PNG or GIF.
func (s *Server) setAvatar(w http.ResponseWriter, r *http.Request) {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "multipart/form-data" {
		jsonErr(w, 400, "Send the file as a form upload")
		return
	}
	raw, msg := readUpload(w, r)
	if msg != "" {
		jsonErr(w, 400, msg)
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	imgDir := filepath.Join(s.Cfg.DataDir, "images")
	picture, err := artwork.SaveBytes(imgDir, raw)
	if err != nil {
		jsonErr(w, 400, userImageErr(err))
		return
	}
	prev := s.St.Setting("avatar", "")
	if err := s.St.SetSetting("avatar", picture); err != nil {
		_ = os.RemoveAll(filepath.Join(imgDir, picture[:2], picture))
		jsonErr(w, 500, "Saving failed")
		return
	}
	if prev != "" && prev != picture {
		s.St.DeleteUnreferencedImage(imgDir, prev)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true, "avatar": picture})
}

// deleteAvatar removes the logged-in user's profile picture.
func (s *Server) deleteAvatar(w http.ResponseWriter, r *http.Request) {
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	prev := s.St.Setting("avatar", "")
	if err := s.St.DeleteSetting("avatar"); err != nil {
		jsonErr(w, 500, "Deleting failed")
		return
	}
	if prev != "" {
		s.St.DeleteUnreferencedImage(filepath.Join(s.Cfg.DataDir, "images"), prev)
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true})
}
