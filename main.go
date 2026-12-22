// Pino's server: the app's files, a JSON document store, live updates over
// Server-Sent Events, photo uploads and web push. Standard library only.
//
// Everyone signs in, and sees only the households they belong to (accounts.go). Since any web
// page a household member opens could send requests here, the server also accepts only Host
// names it was given (or IP addresses), against DNS rebinding, and writes only with the
// X-Eavesfold header, which a cross-site page can't send without a CORS preflight that this
// server never approves.
package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the image has no zone files, and reminders need TZ
)

//go:embed app
var embedded embed.FS

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func main() {
	log.SetFlags(0)
	log.SetOutput(os.Stdout)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// APP_DIR serves the app from disk instead, for working on it without rebuilding.
	app, err := fs.Sub(embedded, "app")
	if err != nil {
		return err
	}
	if dir := os.Getenv("APP_DIR"); dir != "" {
		app = os.DirFS(dir)
	}
	// Go falls back to UTC for a zone it doesn't know, which would shift every reminder.
	if tz := os.Getenv("TZ"); tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return err
		}
	}
	dataDir := env("DATA_DIR", "/data")
	accounts, err := openAccounts(dataDir)
	if err != nil {
		return err
	}
	homes, err := openHomes(dataDir, accounts)
	if err != nil {
		return err
	}
	push, err := openPush(dataDir, env("PINO_PUSH_SUBJECT", "https://github.com/bxker/pino"), homes)
	if err != nil {
		return err
	}
	srv := newServer(app, homes, push, strings.Split(os.Getenv("PINO_HOSTS"), ","))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ln, err := net.Listen("tcp", ":"+env("PORT", "8080"))
	if err != nil {
		return err
	}
	// No WriteTimeout: live update streams stay open.
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, BaseContext: func(net.Listener) context.Context { return ctx }}
	go push.run(ctx)
	failed := make(chan error, 1)
	go func() { failed <- hs.Serve(ln) }()
	log.Printf("Pino on %s", ln.Addr())
	if accounts.setupCode != "" {
		log.Printf("No accounts yet. Open Pino and enter this setup code: %s", accounts.setupCode)
	}

	select {
	case err = <-failed:
	case <-ctx.Done():
		// Finish requests first, so a write that got an answer is always in the file.
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if hs.Shutdown(sctx) != nil {
			hs.Close()
		}
		err = nil
	}
	if e := push.flush(); e != nil {
		log.Println("push state not saved:", e)
	}
	return errors.Join(err, accounts.flush(), homes.flush())
}
