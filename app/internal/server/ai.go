package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"playtrail/internal/egress"
)

// Albums you do not have yet, from an AI service of your own choice with your own key. Any service that speaks the chat
// completions API of OpenAI works, also one at home such as Ollama. It is asked only when you press the button, and gets
// the names of your most played artists.

const (
	aiURL, aiKey, aiModel = "ai_url", "ai_key", "ai_model" // never in a backup, see privateSettings
	aiSaved               = "ai_picks"
	aiWait                = 2 * time.Minute // a model at home can be slow
	aiAsk, aiKeep         = 30, 12
	aiNames, aiRounds     = 100, 3 // someone with a big library knows most of the first answer
	aiAnswerMax           = 1 << 20
)

func (s *Server) aiState() map[string]any {
	return map[string]any{"url": s.St.Setting(aiURL, ""), "model": s.St.Setting(aiModel, ""), "hasKey": s.St.Setting(aiKey, "") != "", "off": !s.May("ai")}
}

func (s *Server) getAI(w http.ResponseWriter, _ *http.Request) { jsonOK(w, s.aiState()) }

func (s *Server) setAI(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL, Key, Model string }
	if !decode(w, r, &in) {
		return
	}
	in.URL, in.Key, in.Model = strings.TrimRight(strings.TrimSpace(in.URL), "/"), strings.TrimSpace(in.Key), strings.TrimSpace(in.Model)
	u, err := url.Parse(in.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		jsonErr(w, 400, "The address must start with http:// or https://")
		return
	}
	if in.Model == "" || len(in.Model) > 200 || len(in.Key) > 500 || len(in.URL) > 500 {
		jsonErr(w, 400, "Invalid input")
		return
	}
	old, err := s.aiService()
	if in.Key == "" && in.URL == old.url { // a saved key never goes to another address
		in.Key = old.key
	}
	if err == nil {
		_, err = s.St.DB.Exec(`INSERT INTO settings(k,v) VALUES(?,?),(?,?),(?,?) ON CONFLICT(k) DO UPDATE SET v=excluded.v`, aiURL, in.URL, aiModel, in.Model, aiKey, in.Key)
	}
	if err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.Changed()
	s.getAI(w, r)
}

type aiService struct{ url, model, key string }

// aiService reads the 3 in one go, so a key cannot end up at another address while you change it.
func (s *Server) aiService() (a aiService, err error) {
	const one = `coalesce((SELECT v FROM settings WHERE k=?),'')`
	err = s.St.DB.QueryRow(`SELECT `+one+`,`+one+`,`+one, aiURL, aiModel, aiKey).Scan(&a.url, &a.model, &a.key)
	return a, err
}

func (s *Server) clearAI(w http.ResponseWriter, _ *http.Request) {
	for _, k := range []string{aiKey, aiURL, aiModel, aiSaved} {
		if err := s.St.DeleteSetting(k); err != nil {
			jsonErr(w, 500, "Saving failed")
			return
		}
	}
	s.Changed()
	jsonOK(w, map[string]any{"ok": true})
}

// aiPicks is what the page shows: whether it can be asked, and the last answer without what came in since.
func (s *Server) aiPicks() map[string]any {
	a := s.loadNew(aiSaved)
	return map[string]any{"set": s.St.Setting(aiURL, "") != "" && s.May("ai"), "at": a.At, "items": a.Items}
}

var (
	errAIKey    = errors.New("The AI service does not accept this key")
	errAIModel  = errors.New("The AI service does not know this address or model")
	errAIBusy   = errors.New("The AI service has no room for this now. Try again later")
	errAIReach  = errors.New("The AI service cannot be reached")
	errAIAnswer = errors.New("The AI service gave no usable answer. Try again")
)

func (s *Server) askAI(w http.ResponseWriter, r *http.Request) {
	var in struct{ Lang string }
	if !decode(w, r, &in) {
		return
	}
	if !s.May("ai") {
		jsonErr(w, 409, offMsg)
		return
	}
	if s.St.Setting(aiURL, "") == "" {
		jsonErr(w, 409, "Not connected")
		return
	}
	if !s.aiMu.TryLock() {
		jsonErr(w, 409, "Already asking")
		return
	}
	defer s.aiMu.Unlock()
	items, err := s.fetchAI(r.Context(), in.Lang)
	if err != nil {
		s.Log.Warn("ai", "err", err)
		for _, known := range []error{errAIKey, errAIModel, errAIBusy, errAIAnswer} {
			if errors.Is(err, known) {
				jsonErr(w, 502, known.Error())
				return
			}
		}
		jsonErr(w, 502, errAIReach.Error())
		return
	}
	if err := s.saveNew(aiSaved, newPicks{time.Now().Unix(), items}); err != nil {
		jsonErr(w, 500, "Saving failed")
		return
	}
	s.Changed()
	s.jobs.Go(func() { s.lookupNew(s.Ctx()) }) // for the pictures
	jsonOK(w, s.aiPicks())
}

// aiPrompt names the most played artists of this year and of all time, and nothing else.
func (s *Server) aiPrompt(lang string) (string, error) {
	var lists []string
	for _, from := range []int64{s.since("year", ""), 0} {
		top, err := s.St.Top("artist", from, aiNames, 0)
		if err != nil {
			return "", err
		}
		names := make([]string, len(top))
		for i, a := range top {
			names[i] = a.Title
		}
		lists = append(lists, strings.Join(names, "; "))
	}
	if !slices.Contains([]string{"Dutch", "French"}, lang) {
		lang = "English"
	}
	return fmt.Sprintf(`My most played artists this year: %s
My most played artists of all time: %s

Recommend %d studio albums that exist and that I probably do not know, by artists that are not in these lists. Mix well-known and obscure ones, and at most one album per artist.
Answer with only a JSON array of objects with the keys "artist", "album" and "why". "why" is at most 12 words in %s and says which of my artists it is close to.`, lists[0], lists[1], aiAsk, lang), nil
}

// fetchAI asks again, with what you know already, until there are enough new albums.
func (s *Server) fetchAI(ctx context.Context, lang string) ([]newPick, error) {
	prompt, err := s.aiPrompt(lang)
	if err != nil {
		return nil, err
	}
	talk := []aiLine{{"user", prompt}}
	var out []newPick
	seen := map[string]bool{}
	for range aiRounds {
		text, err := s.askOnce(ctx, talk)
		if err == nil {
			var picks []newPick
			var known []string
			if picks, known, err = s.readAI(text, seen); err == nil {
				out = append(out, picks...)
				talk = append(talk, aiLine{"assistant", text}, aiLine{"user", fmt.Sprintf("I know these already: %s.\nRecommend %d other albums in the same form, by less obvious artists that you have not named yet.", strings.Join(known, "; "), aiAsk)})
			}
		}
		if err != nil && len(out) == 0 {
			return nil, err
		}
		if err != nil || len(out) >= aiKeep {
			break
		}
	}
	if len(out) == 0 {
		return nil, errAIAnswer
	}
	fresh := func(p newPick) int { // artists you never played first
		if s.St.Unknown(p.Artist, "") {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b newPick) int { return cmp.Compare(fresh(a), fresh(b)) })
	return out[:min(len(out), aiKeep)], nil
}

type aiLine struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (s *Server) askOnce(ctx context.Context, talk []aiLine) (string, error) {
	ai, err := s.aiService()
	if err != nil {
		return "", err
	}
	body, _ := json.Marshal(map[string]any{"model": ai.model, "messages": talk})
	req, err := http.NewRequestWithContext(egress.To(ctx, "ai"), "POST", ai.url+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if ai.key != "" {
		req.Header.Set("Authorization", "Bearer "+ai.key)
	}
	res, err := s.ai.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return "", errAIKey
	case http.StatusNotFound:
		return "", errAIModel
	case http.StatusTooManyRequests, http.StatusServiceUnavailable, 529:
		return "", errAIBusy
	default:
		if b, _ := io.ReadAll(io.LimitReader(res.Body, 4096)); res.StatusCode == http.StatusBadRequest && bytes.Contains(b, []byte("API key")) { // Gemini answers a wrong key with 400
			return "", errAIKey
		}
		return "", fmt.Errorf("%w: status %d", errAIAnswer, res.StatusCode)
	}
	var out struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, aiAnswerMax)).Decode(&out); err != nil || len(out.Choices) == 0 {
		return "", errAIAnswer
	}
	return out.Choices[0].Message.Content, nil
}

// readAI takes the list out of an answer, which often has words or a code fence around it, and tells what is new from what you have.
func (s *Server) readAI(text string, seen map[string]bool) (picks []newPick, known []string, err error) {
	from, to := strings.Index(text, "["), strings.LastIndex(text, "]")
	if from < 0 || to < from {
		return nil, nil, errAIAnswer
	}
	var all []newPick
	if err := json.Unmarshal([]byte(text[from:to+1]), &all); err != nil {
		return nil, nil, errAIAnswer
	}
	for _, p := range all {
		p = newPick{Artist: cut(p.Artist, 200), Album: cut(p.Album, 200), Why: cut(p.Why, 200)}
		k := p.key()
		if p.Artist == "" || p.Album == "" || seen[k] {
			continue
		}
		seen[k] = true
		if s.St.Unknown(p.Artist, p.Album) {
			picks = append(picks, p)
		} else {
			known = append(known, p.Artist+" - "+p.Album)
		}
	}
	return picks, known, nil
}
