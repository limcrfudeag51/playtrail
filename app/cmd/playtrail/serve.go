package main

import (
	"context"
	"errors"
	"fmt"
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

// startUser opens one user's data and starts their background jobs; the returned func stops those and closes the database.
func startUser(parent context.Context, cfg server.Config, sources []artwork.Source, log *slog.Logger) (*server.Server, func(), error) {
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "images"), 0o755); err != nil {
		return nil, nil, err
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "playtrail.db"))
	if err != nil {
		return nil, nil, err
	}
	srv := server.New(st, cfg, web.FS(), log)
	ctx, cancel := context.WithCancel(parent) // also aborts image checks that are still running
	srv.SetContext(ctx)
	if err := srv.FinishRestore(); err != nil {
		st.Close()
		cancel()
		return nil, nil, fmt.Errorf("finishing an interrupted restore: %w", err)
	}
	srv.SplitFeatArtists()
	srv.SplitStoredCredits()
	fetcher := &artwork.Fetcher{Store: st, Dir: filepath.Join(cfg.DataDir, "images"), Log: log, Sources: sources, OnSaved: srv.Changed, Library: srv.Library()}
	// New sources or new search rules: retry everything once, not on every restart.
	if sig := fetcher.Signature(); st.Setting("image_sources", "") != sig {
		st.ClearTries()
		st.SetSetting("image_sources", sig)
	}
	srv.Art = fetcher
	var bg sync.WaitGroup
	bg.Go(func() { srv.RunRelay(ctx.Done()) })
	bg.Go(func() { srv.Players.Watch(ctx.Done()) })
	bg.Go(func() { fetcher.Run(ctx.Done(), time.Minute) })
	return srv, func() {
		cancel()
		done := make(chan struct{})
		go func() {
			bg.Wait()
			srv.Wait()
			close(done)
		}()
		select { // only close the database once all background jobs are done
		case <-done:
		case <-time.After(10 * time.Second):
		}
		st.Close()
	}, nil
}

func serve() error {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	cfg, err := server.LoadConfig()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hc := &http.Client{Timeout: 20 * time.Second}
	ep := artwork.DefaultEndpoints()
	ep.SpotifyID, ep.SpotifySecret = cfg.SpotifyID, cfg.SpotifySecret
	sources := artwork.Sources(cfg.ImageSrc, ep, hc) // shared, so all users together stay within the sources' rate limits
	hub, err := server.NewHub(cfg, func(c server.Config) (*server.Server, func(), error) {
		return startUser(ctx, c, sources, log)
	})
	if err != nil {
		return err
	}
	defer hub.Close()
	// PLAYTRAIL_HOST (e.g. 127.0.0.1) limits who can connect; empty means all interfaces.
	hs := &http.Server{Addr: os.Getenv("PLAYTRAIL_HOST") + ":" + cfg.Port, Handler: hub, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second}
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		cancel()
		sctx, scancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer scancel()
		hs.Shutdown(sctx)
	}()
	log.Info("Playtrail is running", "port", cfg.Port, "data", cfg.DataDir)
	if err := hs.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
