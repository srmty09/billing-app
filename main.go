package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"billing-app/internal/api"
	"billing-app/internal/store"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed web/*
var embeddedWeb embed.FS

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/billing?sslmode=disable"
	}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	backupDir := os.Getenv("BACKUP_DIR")
	if backupDir == "" {
		if exe, err := os.Executable(); err == nil {
			backupDir = filepath.Join(filepath.Dir(exe), "backups")
		} else {
			backupDir = "backups"
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelPing()
	if err := pool.Ping(pingCtx); err != nil {
		log.Fatalf("database unreachable (set DATABASE_URL): %v", err)
	}

	st := store.New(pool)
	if err := st.Migrate(ctx); err != nil {
		log.Fatalf("apply schema migrations: %v", err)
	}

	webFS, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		log.Fatalf("load embedded frontend: %v", err)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewServer(st, webFS, backupDir).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	displayAddr := addr
	if len(addr) > 0 && addr[0] == ':' {
		displayAddr = "localhost" + addr
	}

	go func() {
		log.Printf("Billing app listening on http://%s", displayAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
