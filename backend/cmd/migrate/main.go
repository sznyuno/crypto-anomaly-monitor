package main

import (
	"context"
	"log"
	"os"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/database"
)

func main() {
	if err := database.Migrate(context.Background(), os.Getenv("DATABASE_URL")); err != nil {
		log.Fatal(err)
	}
}
