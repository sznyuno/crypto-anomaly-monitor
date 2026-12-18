package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/api"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/auth"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/database"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	key := os.Getenv("JWT_SECRET_KEY")
	if key == "" || config.Env("JWT_ALGORITHM", "HS256") != "HS256" {
		log.Fatal("JWT_SECRET_KEY and HS256 required")
	}
	handler := api.Server{DB: db, Tokens: auth.Tokens{Key: []byte(key), Lifetime: time.Minute * time.Duration(config.Int("JWT_EXPIRE_MINUTES", 60))}}
	srv := &http.Server{Addr: config.Env("HTTP_ADDR", ":8000"), Handler: handler.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	if err = srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
