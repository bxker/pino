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
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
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

// version is set when a release is built.
var version string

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
	var bk *backups
	if dir := os.Getenv("PINO_BACKUP_DIR"); dir != "" {
		bk = &backups{dir: dir, data: dataDir}
		if err := bk.restore(os.Getenv("PINO_RESTORE"), time.Now()); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
		// Not a reason to stay down: the nightly one tries again, and shows if it fails too.
		if err := bk.beforeUpdate(version, time.Now()); err != nil {
			log.Println("backup before the update failed:", err)
		}
	}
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

	srv.backups = bk

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ln, err := net.Listen("tcp", ":"+env("PORT", "8080"))
	if err != nil {
		return err
	}
	// No WriteTimeout: live update streams stay open.
	hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, BaseContext: func(net.Listener) context.Context { return ctx }}
	go push.run(ctx)
	if bk != nil {
		bk.flush = func() error { return errors.Join(accounts.flush(), homes.flush(), push.flush()) }
		go bk.run(ctx)
	}
	failed := make(chan error, 1)
	go func() { failed <- hs.Serve(ln) }()
	log.Printf("Pino %s on %s", cmp.Or(version, "(development)"), ln.Addr())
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
