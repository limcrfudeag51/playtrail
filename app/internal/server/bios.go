package server

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"playtrail/internal/egress"
	"playtrail/internal/store"
)

// Bios of artists, written by the listeners of Last.fm. An artist is looked up when its page opens for the first time.
// Off until switched on, as Last.fm gets the name of the artist that way.

const (
	bioSwitch  = "follow_fm_bios" // "1" is on
	bioRefresh = 180 * 24 * time.Hour
	bioMax     = 20_000 // characters of a bio of your own
	bioQuote   = 30     // characters of a sentence that is long enough to recognise
)

var bioPause = 250 * time.Millisecond // Last.fm asks for a few requests a second at most

var (
	bioCredit = regexp.MustCompile(`(?s)\s*<a [^>]*>Read more on Last\.fm</a>.*$`)
	htmlTag   = regexp.MustCompile(`<[^>]*>`)
	bioFirst  = regexp.MustCompile(`^1\s?[).:]\s*`)
	bioSecond = regexp.MustCompile(`\n\s*2\s?[).:]\s`)
)

// bioText is a bio without its HTML. Artists with one name share a text ("1) … 2) …"): the first is the best known.
func bioText(raw string) string {
	t := strings.ReplaceAll(bioCredit.ReplaceAllString(raw, ""), "\r", "")
	t = strings.TrimSpace(html.UnescapeString(htmlTag.ReplaceAllString(t, "")))
	if first := bioFirst.ReplaceAllString(t, ""); first != t {
		if at := bioSecond.FindStringIndex(first); at != nil {
			return strings.TrimSpace(first[:at[0]])
		}
	}
	return t
}

func (s *Server) biosOn() bool {
	return s.St.Setting(bioSwitch, "") == "1" && s.fmKey() != "" && s.May(fmFollow.path)
}

// apiBio answers with the stored bio. One that is not there yet is "pending"; with ?wait=1 it is looked up first.
func (s *Server) apiBio(w http.ResponseWriter, r *http.Request) {
	id, lang := pathID(r), r.URL.Query().Get("lang")
	if lang != "nl" && lang != "fr" {
		lang = "en"
	}
	b, err := s.St.ArtistBio(id, lang)
	if err != nil {
		jsonErr(w, 404, "Not found")
		return
	}
	if b.Own {
		jsonOK(w, b)
		return
	}
	if s.St.Setting(bioSwitch, "") != "1" {
		jsonOK(w, store.Bio{})
		return
	}
	if time.Since(time.Unix(b.At, 0)) < bioRefresh || !s.biosOn() {
		jsonOK(w, b)
		return
	}
	if r.URL.Query().Get("wait") == "" {
		jsonOK(w, map[string]any{"text": b.Text, "url": b.URL, "pending": true})
		return
	}
	if !s.lineUp(r, &s.bioMu) {
		jsonOK(w, b)
		return
	}
	defer s.bioMu.Unlock()
	if again, err := s.St.ArtistBio(id, lang); err == nil && again.At > b.At { // somebody else had the page open too
		jsonOK(w, again)
		return
	}
	if !sleepCtx(r.Context(), bioPause) {
		return
	}
	found, err := s.fmBio(r.Context(), b.Name, lang)
	if err == nil && found.Text == "" && lang != "en" {
		found, err = s.fmBio(r.Context(), b.Name, "en")
	}
	if err != nil {
		s.Log.Warn("bio", "err", err)
		jsonOK(w, b)
		return
	}
	found.Name, found.At = b.Name, time.Now().Unix()
	s.RestoreMu.RLock()
	err = s.St.SetArtistBio(id, lang, found)
	s.RestoreMu.RUnlock()
	if err != nil {
		s.Log.Error("bio", "err", err)
	}
	jsonOK(w, found)
}

// lineUp takes the lock for a lookup. Only the owner waits for one that is running, so visitors cannot hold the owner up.
func (s *Server) lineUp(r *http.Request, mu *sync.Mutex) bool {
	if s.authed(r) {
		mu.Lock()
		return true
	}
	return mu.TryLock()
}

// fmBio asks Last.fm for the bio of an artist; an empty one when it has none.
func (s *Server) fmBio(ctx context.Context, artist, lang string) (store.Bio, error) {
	q := url.Values{"method": {"artist.getInfo"}, "artist": {artist}, "autocorrect": {"1"}, "lang": {lang}, "api_key": {s.fmKey()}, "format": {"json"}}
	res, err := s.getJSON(egress.To(ctx, "lastfm"), fmAPI+"?"+q.Encode())
	if err != nil {
		return store.Bio{}, errors.New("Could not reach Last.fm.") // never the error itself: its URL holds the key
	}
	defer res.Body.Close()
	var body struct {
		Error  int `json:"error"`
		Artist struct {
			URL string `json:"url"`
			Bio struct {
				Content string `json:"content"`
			} `json:"bio"`
		} `json:"artist"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&body) != nil {
		return store.Bio{}, errFMBusy
	}
	switch body.Error {
	case 0:
	case 6: // unknown artist
		return store.Bio{}, nil
	case 29, 8, 11, 16:
		return store.Bio{}, errFMBusy
	default:
		return store.Bio{}, errFMKey
	}
	b := store.Bio{Text: bioText(body.Artist.Bio.Content), URL: body.Artist.URL}
	if b.Text == "" || !strings.HasPrefix(b.URL, "https://www.last.fm/") {
		b.URL = ""
	}
	return b, nil
}

func (s *Server) setBios(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !decode(w, r, &in) {
		return
	}
	v := "0"
	if in.On {
		v = "1"
	}
	if err := s.St.SetSetting(bioSwitch, v); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// quotes says whether a text keeps a sentence of another one.
func quotes(text, of string) bool {
	for _, line := range strings.Split(of, "\n") {
		for _, sentence := range strings.SplitAfter(line, ". ") {
			if sentence = strings.TrimSpace(sentence); utf8.RuneCountInString(sentence) >= bioQuote && strings.Contains(text, sentence) {
				return true
			}
		}
	}
	return false
}

// setOwnBio stores the bio the user wrote; an empty one goes back to the one of Last.fm.
func (s *Server) setOwnBio(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, text := pathID(r), strings.TrimSpace(strings.ReplaceAll(in.Text, "\r", ""))
	if utf8.RuneCountInString(text) > bioMax {
		jsonErr(w, 400, "This bio is too long")
		return
	}
	s.RestoreMu.RLock()
	defer s.RestoreMu.RUnlock()
	b, err := s.St.ArtistBio(id, "en")
	if err != nil {
		jsonErr(w, 404, "Not found")
		return
	}
	found, err := s.St.FoundBios(id)
	own := store.Bio{Name: b.Name, Text: text, At: time.Now().Unix()}
	for _, f := range found { // its licence asks to keep naming the source
		if quotes(text, f.Text) {
			own.URL = f.URL
		}
	}
	if err == nil {
		err = s.St.SetOwnBio(id, own)
	}
	if err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true})
}
