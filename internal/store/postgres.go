package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Postgres struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL, migrationURL string) (*Postgres, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	config.MaxConns = 8
	config.MinConns = 1

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	migrationPool := pool
	if migrationURL != "" && migrationURL != databaseURL {
		migrationConfig, err := pgxpool.ParseConfig(migrationURL)
		if err != nil {
			pool.Close()
			return nil, fmt.Errorf("parse migration database URL: %w", err)
		}
		migrationPool, err = pgxpool.NewWithConfig(ctx, migrationConfig)
		if err != nil {
			pool.Close()
			return nil, fmt.Errorf("create migration database pool: %w", err)
		}
		if err := migrationPool.Ping(ctx); err != nil {
			migrationPool.Close()
			pool.Close()
			return nil, fmt.Errorf("ping migration database: %w", err)
		}
	}
	if err := migrate(ctx, migrationPool); err != nil {
		if migrationPool != pool {
			migrationPool.Close()
		}
		pool.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}
	if migrationPool != pool {
		migrationPool.Close()
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() {
	p.pool.Close()
}

func (p *Postgres) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

func (p *Postgres) CreateUser(ctx context.Context, tokenHash []byte) error {
	_, err := p.pool.Exec(ctx, `INSERT INTO clipboard_users (token_hash) VALUES ($1)`, tokenHash)
	return err
}

func (p *Postgres) SetContent(ctx context.Context, tokenHash []byte, content string) (bool, error) {
	result, err := p.pool.Exec(ctx, `
		UPDATE clipboard_users
		SET content = $1, updated_at = CURRENT_TIMESTAMP
		WHERE token_hash = $2
	`, content, tokenHash)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}

func (p *Postgres) GetContent(ctx context.Context, tokenHash []byte) (string, bool, error) {
	var content *string
	err := p.pool.QueryRow(ctx, `SELECT content FROM clipboard_users WHERE token_hash = $1`, tokenHash).Scan(&content)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", false, nil
		}
		return "", false, err
	}
	if content == nil {
		return "", true, nil
	}
	return *content, true, nil
}

func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`); err != nil {
		return err
	}

	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return err
	}
	versions := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			versions = append(versions, entry.Name())
		}
	}
	sort.Strings(versions)

	for _, version := range versions {
		contents, err := fs.ReadFile(migrations, "migrations/"+version)
		if err != nil {
			return fmt.Errorf("read %s: %w", version, err)
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		var applied bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, version).Scan(&applied); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if !applied {
			if _, err := tx.Exec(ctx, string(contents)); err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("apply %s: %w", version, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, version); err != nil {
				_ = tx.Rollback(ctx)
				return err
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}
