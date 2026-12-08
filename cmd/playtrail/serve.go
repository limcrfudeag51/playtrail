package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"playtrail/internal/artwork"
	"playtrail/internal/server"
	"playtrail/internal/store"
	"playtrail/web"
)

func serve() error {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg, err := server.LoadConfig()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "images"), 0o755); err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "playtrail.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	srv := server.New(st, cfg, web.FS(), log)
	stop := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var once sync.Once
	shutdown := func() { once.Do(func() { close(stop); cancel() }) } // aborts image checks that are still running
	srv.SetContext(ctx)
	srv.SplitFeatArtists()
	var bg sync.WaitGroup
	bg.Add(3)
	go func() { defer bg.Done(); srv.RunRelay(stop) }()
	go func() { defer bg.Done(); srv.Players.Watch(stop) }()
	hc := &http.Client{Timeout: 20 * time.Second}
	ep := artwork.DefaultEndpoints()
	ep.SpotifyID, ep.SpotifySecret = cfg.SpotifyID, cfg.SpotifySecret
	fetcher := &artwork.Fetcher{Store: st, Dir: filepath.Join(cfg.DataDir, "images"), HC: hc, Log: log,
		Sources: artwork.Sources(cfg.ImageSrc, ep, hc), OnSaved: srv.Changed}
	// New sources or new search rules: retry everything once, not on every restart.
	if sig := fetcher.Signature(); st.Setting("image_sources", "") != sig {
		st.ClearTries()
		st.SetSetting("image_sources", sig)
	}
	srv.Art = fetcher
	go func() { defer bg.Done(); fetcher.Run(stop, time.Minute) }()
	hs := &http.Server{Addr: ":" + cfg.Port, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		shutdown()
		sctx, scancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer scancel()
		hs.Shutdown(sctx)
	}()
	log.Info("Playtrail is running", "port", cfg.Port, "data", cfg.DataDir)
	err = hs.ListenAndServe()
	shutdown() // also when the server could not start (port taken): stop the background jobs right away
	bgDone := make(chan struct{})
	go func() {
		bg.Wait()
		srv.Wait()
		close(bgDone)
	}()
	select { // only close the database (defer) once all background jobs are done
	case <-bgDone:
	case <-time.After(10 * time.Second):
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
