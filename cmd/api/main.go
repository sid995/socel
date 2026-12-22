package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sid995/socel/internal/platform/postgres"
	"github.com/sid995/socel/internal/posts"
	"github.com/sid995/socel/internal/users"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("socel stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	addr := cmp.Or(os.Getenv("ADDR"), ":8081")

	pool, err := postgres.Connect(ctx, url)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer pool.Close()

	if err := postgres.Migrate(url); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	mux := http.NewServeMux()

	u := users.New(pool)
	mux.HandleFunc("POST /users", u.Create)
	mux.HandleFunc("POST /users/{handle}/follow", u.Auth(u.Follow))
	mux.HandleFunc("DELETE /users/{handle}/follow", u.Auth(u.Unfollow))

	p := posts.New(pool)
	mux.HandleFunc("POST /posts", u.Auth(p.Create))
	mux.HandleFunc("GET /users/{handle}/posts", p.List)

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,  // how long client gets to send headers
		ReadTimeout:       10 * time.Second, // Reading the whole request with its body
		WriteTimeout:      10 * time.Second, // Time server has to answer back to client
		IdleTimeout:       time.Minute,      // How long a quiet connection has to receive a request
	}
	// start server in a new goroutine

	// create channel for error. This will contain the error of a failed
	// server later on
	errc := make(chan error, 1)
	// run goroutine for the server listener and put it in channel errc
	// for any kind of error that may occur for the server
	go func() {
		err := srv.ListenAndServe()
		if !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	slog.Info("listening", "addr", addr)

	// Listen for what arrives first on the channel
	select {
	// Server couldn't start of died
	case err := <-errc:
		return err
	// server is stopped. stop() hands the signals back to go
	// if shutdown ever hangs, second ctrl+c shuts the server the hard way
	case <-ctx.Done():
		stop()
	}
	slog.Info("shutting down")
	// fresh context for the server shutdown
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
