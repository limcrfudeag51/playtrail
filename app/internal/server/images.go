package server

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

var imageID = regexp.MustCompile(`^[0-9a-zA-Z-]{8,64}$`)
var imageSizes = []int{64, 128, 300, 640, 1000}

// serveImage serves the smallest stored size that is at least as large as requested (else the biggest we have).
// Files live in <data>/images/<id[:2]>/<id>/<N>x<N>.(webp|jpg|png) and source.*.
func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	want, _ := strconv.Atoi(r.PathValue("size"))
	if !imageID.MatchString(id) || want <= 0 {
		http.NotFound(w, r)
		return
	}
	dir := filepath.Join(s.Cfg.DataDir, "images", id[:2], id)
	var candidates []string
	for _, sz := range imageSizes {
		if sz >= want {
			candidates = append(candidates, strconv.Itoa(sz)+"x"+strconv.Itoa(sz))
		}
	}
	candidates = append(candidates, "source")
	// source smaller than requested (e.g. 500px from the Cover Art Archive): fall back to the largest there is
	for i := len(imageSizes) - 1; i >= 0; i-- {
		if imageSizes[i] < want {
			candidates = append(candidates, strconv.Itoa(imageSizes[i])+"x"+strconv.Itoa(imageSizes[i]))
		}
	}
	for _, c := range candidates {
		for _, ext := range []string{".webp", ".jpg", ".png"} {
			p := filepath.Join(dir, c+ext)
			if serveImageFile(w, r, p) {
				return
			}
		}
	}
	http.NotFound(w, r)
}

func serveImageFile(w http.ResponseWriter, r *http.Request, p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, p, st.ModTime(), f)
	return true
}

func (s *Server) imageStatus(w http.ResponseWriter, r *http.Request) {
	a, ar := s.St.CountMissingImages()
	jsonOK(w, map[string]any{"albums": a, "artists": ar})
}

// imageRetry forgets earlier misses and references to missing files; the background fetcher then tries them all again.
func (s *Server) imageRetry(w http.ResponseWriter, r *http.Request) {
	if s.Art == nil {
		jsonErr(w, 400, "Fetching pictures is turned off")
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	fixed := s.Art.RepairBroken()
	s.St.ClearTries()
	s.Art.Kick() // search right away, do not wait for the minute timer
	a, ar := s.St.CountMissingImages()
	jsonOK(w, map[string]any{"albums": a, "artists": ar, "fixed": fixed})
}

// imageRecheck runs in the background: it can take minutes, so the answer is only how many albums will be checked.
func (s *Server) imageRecheck(w http.ResponseWriter, r *http.Request) {
	if s.Art == nil {
		jsonErr(w, 400, "Fetching pictures is turned off")
		return
	}
	if s.Art.Rechecking() {
		jsonErr(w, 409, "A check is already running")
		return
	}
	ids, err := s.St.SuspectAlbums()
	if err != nil {
		jsonErr(w, 500, "Something went wrong")
		return
	}
	s.jobs.Go(func() { s.Art.Recheck(s.Ctx()) })
	jsonOK(w, map[string]any{"checking": len(ids)})
}
