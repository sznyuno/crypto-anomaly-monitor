package database

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/golang-migrate/migrate/v4"
	pgm "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"

	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/config"
	"github.com/sznyuno/crypto-anomaly-monitor/backend/internal/detection"
)

//go:embed migrations/*.up.sql
var migrations embed.FS

func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, errors.New("DATABASE_URL required")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	cfg.RuntimeParams["timezone"] = "UTC"
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(6)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Migrate owns a separate database/sql pool. Closing the migrate driver closes that pool.
func Migrate(ctx context.Context, dsn string) error {
	db, err := Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	driver, err := pgm.WithInstance(db, &pgm.Config{})
	if err != nil {
		return err
	}
	src, err := iofs.New(migrations, "migrations")
	if err != nil {
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "pgx5", driver)
	if err != nil {
		return err
	}
	defer m.Close()
	if err = m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	return Seed(ctx, db)
}

func Seed(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(85420311)"); err != nil {
		return err
	}
	d := detection.Defaults()
	_, err = tx.ExecContext(ctx, `INSERT INTO detection_settings(thresholds,weights,filters,cooldown_min,baseline_days,updated_at)
 SELECT $1,$2,$3,$4,$5,now() WHERE NOT EXISTS(SELECT FROM detection_settings)`, d.Thresholds, d.Weights, d.Filters, d.Cooldown, d.Days)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO alert_settings(telegram_enabled,telegram_bot_token,telegram_chat_id,updated_at)
 SELECT true,$1,$2,now() WHERE NOT EXISTS(SELECT FROM alert_settings)`, config.Env("TELEGRAM_BOT_TOKEN", ""), config.Env("TELEGRAM_CHAT_ID", ""))
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO telegram_sync_state(updates_offset,updated_at) SELECT 0,now() WHERE NOT EXISTS(SELECT FROM telegram_sync_state)`)
	if err != nil {
		return err
	}
	var users bool
	if err = tx.QueryRowContext(ctx, "select exists(select from users)").Scan(&users); err != nil {
		return err
	}
	if !users {
		password := config.Env("DEFAULT_ADMIN_PASSWORD", "")
		if password == "" {
			return fmt.Errorf("DEFAULT_ADMIN_PASSWORD required for empty database")
		}
		hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if e != nil {
			return e
		}
		if _, err = tx.ExecContext(ctx, "insert into users(username,password_hash,is_active,created_at) values($1,$2,true,now())", config.Env("DEFAULT_ADMIN_USERNAME", "admin"), string(hash)); err != nil {
			return err
		}
	}
	if err = upgradeScores(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func Settings(ctx context.Context, db *sql.DB) (detection.Settings, time.Time, error) {
	var thresholds, filters, weights []byte
	var updated time.Time
	s := detection.Defaults()
	err := db.QueryRowContext(ctx, "select thresholds,weights,filters,cooldown_min,baseline_days,updated_at from detection_settings order by id limit 1").Scan(&thresholds, &weights, &filters, &s.Cooldown, &s.Days, &updated)
	if err != nil {
		return s, updated, err
	}
	delete(s.Thresholds, "score_model_version")
	if err = errors.Join(json.Unmarshal(thresholds, &s.Thresholds), json.Unmarshal(weights, &s.Weights), json.Unmarshal(filters, &s.Filters)); err != nil {
		return s, updated, err
	}
	s.Thresholds["composite"] = detection.Threshold(s.Thresholds["composite"], int(s.Thresholds["score_model_version"]))
	s.Thresholds["score_model_version"] = 3
	return s, updated, nil
}
