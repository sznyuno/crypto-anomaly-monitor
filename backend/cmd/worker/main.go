package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/database"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = worker.Run(ctx, db); err != nil {
		log.Fatal(err)
	}
}
