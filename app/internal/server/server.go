package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/egress"
	"playtrail/internal/players"
	"playtrail/internal/store"
)

type flightCall struct {
	wg  sync.WaitGroup
	val []byte
	err error
}

// Server wires the store, config and routes together.
type Server struct {
	St         *store.Store
	Cfg        Config
	Web        fs.FS
	Log        *slog.Logger
	HTTP       *http.Client
	Players    *players.Resolver
	Art        *artwork.Fetcher // set by serve; nil disables picture editing
	RestoreMu  sync.RWMutex
	previewMu  sync.Mutex // see previewImport
	loginLimit *limiter
	hub        *Hub // everyone's servers; nil in single-server tests
	ver        atomic.Int64
	cacheMu    sync.RWMutex
	gridsMu    sync.Mutex // see setHomeGrids
	wallMu     sync.Mutex
	wall       []string
	wallAt     time.Time
	cache      map[string][]byte
	flights    map[string]*flightCall
	cacheVer   int64
	cacheDay   string
	discMu     sync.Mutex
	discFlight map[int64]bool
	ctx        context.Context
	nd         *http.Client   // Navidrome client (blocked addresses checked on every dial)
	jobs       sync.WaitGroup // short background jobs (Navidrome covers); Wait before closing the store
	fullCover  sync.Map       // albums that got their Navidrome cover at full size since the start (navcover.go)
	following  sync.Map       // services being fetched right now, one run each (follow.go)
	ai         *http.Client   // the AI service of your choice (ai.go), with the same checks as Navidrome
	aiMu       sync.Mutex     // one question at a time
	newMu      sync.Mutex     // held while a list of new music is changed (newmusic.go)
	pickMu     sync.Mutex
	picked     *store.Picks // the recommendations (foryou.go), worked out on pickDay
	pickDay    string
	similarMu  sync.Mutex // one page at a time that waits for its similar artists (similar.go)
	outMu      sync.Mutex
	outAt      map[string]int64 // when each service was last contacted (privacy.go)
}

// SetContext sets the context that background jobs (picture checks) stop with; serve cancels it on shutdown.
func (s *Server) SetContext(ctx context.Context) { s.ctx = ctx }

// Wait blocks until the short background jobs are done; serve calls it before closing the database.
func (s *Server) Wait() { s.jobs.Wait() }

// Ctx is that context, or Background when none was set (tests).
func (s *Server) Ctx() context.Context {
	if s.ctx == nil {
		return context.Background()
	}
	return s.ctx
}

func New(st *store.Store, cfg Config, web fs.FS, log *slog.Logger) *Server {
	s := &Server{
		St: st, Cfg: cfg, Web: web, Log: log,
		loginLimit: &limiter{hits: map[string][]time.Time{}, max: 8},
		cache:      map[string][]byte{},
		flights:    map[string]*flightCall{},
		discFlight: map[int64]bool{},
		outAt:      map[string]int64{},
	}
	s.HTTP = &http.Client{Timeout: 20 * time.Second, Transport: egress.Transport{Gate: s}}
	s.Players = players.New(s.subsonic)
	s.nd = s.subsonicClient()
	s.ai = &http.Client{Timeout: aiWait, Transport: egress.Transport{Gate: s, Next: s.checkedDial(aiWait)}, CheckRedirect: noRedirect}
	s.Players.SetHTTPClient(s.nd)
	s.Players.OnPlay = s.recordPlay
	return s
}

// loc is the configured time zone (UTC when none is set, as in tests).
func (s *Server) loc() *time.Location {
	if s.Cfg.TZ == nil {
		return time.UTC
	}
	return s.Cfg.TZ
}

// Changed must be called after any write so cached aggregates are dropped.
func (s *Server) Changed() { s.ver.Add(1) }

func (s *Server) cached(key string, build func() (any, error)) ([]byte, error) {
	day := time.Now().In(s.loc()).Format("2006-01-02")
	ver := s.ver.Load()

	s.cacheMu.RLock()
	if ver == s.cacheVer && day == s.cacheDay {
		if b, ok := s.cache[key]; ok {
			s.cacheMu.RUnlock()
			return b, nil
		}
	}
	s.cacheMu.RUnlock()

	s.cacheMu.Lock()
	ver = s.ver.Load()
	day = time.Now().In(s.loc()).Format("2006-01-02")
	if ver != s.cacheVer || day != s.cacheDay {
		s.cache, s.flights, s.cacheVer, s.cacheDay = map[string][]byte{}, map[string]*flightCall{}, ver, day
	}
	if b, ok := s.cache[key]; ok {
		s.cacheMu.Unlock()
		return b, nil
	}
	if call, ok := s.flights[key]; ok {
		s.cacheMu.Unlock()
		call.wg.Wait()
		return call.val, call.err
	}
	call := &flightCall{}
	call.wg.Add(1)
	s.flights[key] = call
	s.cacheMu.Unlock()

	v, err := build()
	var b []byte
	if err == nil {
		b, err = json.Marshal(v)
	}
	call.val, call.err = b, err
	call.wg.Done()

	s.cacheMu.Lock()
	if s.flights[key] == call {
		delete(s.flights, key)
	}
	if err == nil && s.ver.Load() == ver && time.Now().In(s.loc()).Format("2006-01-02") == day && ver == s.cacheVer && day == s.cacheDay {
		s.cache[key] = b
	}
	s.cacheMu.Unlock()
	return b, err
}

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"error": msg, "code": code})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		jsonErr(w, 400, "Invalid input")
		return false
	}
	return true
}

// Version is set at build time: -ldflags "-X playtrail/internal/server.Version=v1.2.3".
var Version = "dev"

// Handler builds the full route table.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routesLB(mux)
	s.routesAPI(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.St.DB.Ping(); err != nil {
			http.Error(w, "db", 503)
			return
		}
		io.WriteString(w, "ok")
	})
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		io.WriteString(w, "User-agent: *\nDisallow: /\n")
	})
	mux.Handle("GET /", s.static())
	return s.secureHeaders(logRequests(s.Log, gzipMiddleware(mux)))
}

func (s *Server) secureHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		if s.cookieSecure(r) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		h.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int)           { w.code = c; w.ResponseWriter.WriteHeader(c) }
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type gzipWriter struct {
	http.ResponseWriter
	gw      *gzip.Writer
	decided bool
	useGzip bool
}

// Unwrap lets http.ResponseController reach the real writer (flush, deadlines).
func (g *gzipWriter) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func shouldCompressType(ct string) bool {
	ct = strings.ToLower(ct)
	for _, p := range []string{"application/json", "text/", "application/javascript", "image/svg+xml", "application/manifest+json"} {
		if strings.Contains(ct, p) {
			return true
		}
	}
	return false
}

func (g *gzipWriter) decide() {
	if g.decided {
		return
	}
	g.decided = true
	ct := g.Header().Get("Content-Type")
	if g.Header().Get("Content-Encoding") == "" && shouldCompressType(ct) {
		g.Header().Del("Content-Length")
		g.Header().Set("Content-Encoding", "gzip")
		g.useGzip = true
		g.gw = gzip.NewWriter(g.ResponseWriter)
	}
}

func (g *gzipWriter) WriteHeader(code int) {
	if code == http.StatusNoContent || code == http.StatusNotModified {
		g.decided = true
	} else {
		g.decide()
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipWriter) Write(p []byte) (int, error) {
	if !g.decided {
		if g.Header().Get("Content-Type") == "" {
			g.Header().Set("Content-Type", http.DetectContentType(p))
		}
		g.decide()
	}
	if g.useGzip {
		return g.gw.Write(p)
	}
	return g.ResponseWriter.Write(p)
}

func (g *gzipWriter) Close() {
	if g.gw != nil {
		_ = g.gw.Close()
	}
}

func gzipMiddleware(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) ||
			!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			strings.HasPrefix(r.URL.Path, "/img/") {
			h.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Accept-Encoding")
		gw := &gzipWriter{ResponseWriter: w}
		defer gw.Close()
		h.ServeHTTP(gw, r)
	})
}

func logRequests(log *slog.Logger, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		h.ServeHTTP(sw, r)
		if !strings.HasPrefix(r.URL.Path, "/img/") && r.URL.Path != "/healthz" {
			log.Info("request", "method", r.Method, "path", r.URL.Path, "status", sw.code, "ms", time.Since(start).Milliseconds())
		}
	})
}

func isKnownSPARoute(p string) bool {
	if p == "" {
		return true
	}
	p = strings.TrimSuffix(p, "/")
	switch p {
	case "artists", "albums", "tracks", "history", "charts", "foryou", "settings", "year", "order":
		return true
	}
	parts := strings.Split(p, "/")
	if len(parts) != 2 || parts[1] == "" {
		return false
	}
	switch parts[0] {
	case "artist", "album", "year":
		_, err := strconv.ParseInt(parts[1], 10, 64)
		return err == nil
	case "history":
		_, err := time.Parse("2006-01-02", parts[1])
		return err == nil
	}
	return false
}

// versionedWorker puts a fingerprint of all website files in the cache name of sw.js. The browser keeps those files
// until sw.js changes, so without it a forgotten version number would leave people on the old website.
func versionedWorker(web fs.FS) []byte {
	sum := sha256.New()
	_ = fs.WalkDir(web, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(web, p)
		sum.Write([]byte(p))
		sum.Write(b)
		return err
	})
	b, _ := fs.ReadFile(web, "sw.js")
	return bytes.Replace(b, []byte("'playtrail-shell-"), []byte("'playtrail-shell-"+hex.EncodeToString(sum.Sum(nil)[:6])+"-"), 1)
}

// static serves the embedded frontend; known SPA routes fall back to index.html.
func (s *Server) static() http.Handler {
	files := http.FileServerFS(s.Web)
	var tags sync.Map // path -> ETag; the files are built in, so a tag never changes while running
	etag := func(p string) string {
		if t, ok := tags.Load(p); ok {
			return t.(string)
		}
		b, err := fs.ReadFile(s.Web, p)
		if err != nil {
			return ""
		}
		sum := sha256.Sum256(b)
		t := `W/"` + hex.EncodeToString(sum[:8]) + `"`
		tags.Store(p, t)
		return t
	}
	worker := sync.OnceValue(func() []byte { return versionedWorker(s.Web) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "sw.js" {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeContent(w, r, p, time.Time{}, bytes.NewReader(worker()))
			return
		}
		for _, pre := range []string{"apis/", "api/", "1/"} {
			if strings.HasPrefix(p, pre) {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
		}
		if p != "" {
			if info, err := fs.Stat(s.Web, p); err == nil && !info.IsDir() {
				if strings.HasSuffix(p, ".woff2") || strings.HasPrefix(p, "icons/") {
					w.Header().Set("Cache-Control", "public, max-age=86400, must-revalidate")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				if t := etag(p); t != "" {
					w.Header().Set("ETag", t) // no-cache + ETag: the browser asks, and gets a short 304 when nothing changed
				}
				files.ServeHTTP(w, r)
				return
			}
			if path.Ext(p) != "" || !isKnownSPARoute(p) {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		if t := etag("index.html"); t != "" {
			w.Header().Set("ETag", t)
		}
		r.URL.Path = "/"
		files.ServeHTTP(w, r)
	})
}
