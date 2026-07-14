// Package store is the persistence layer for the GTM pipeline. Every engine
// (business, campaign, planner, discovery, people, qualification, outreach)
// writes its stage output to PostgreSQL (Supabase) through the repositories in
// this package; the dashboard reads exclusively from the same tables. JSON
// artifacts remain optional debug exports — the database is the single source
// of truth.
//
// Architecture: Engine → store repository → pgx pool → PostgreSQL.
package store

import (
	"context"
	"embed"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store wraps a pgx connection pool and exposes stage repositories.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to PostgreSQL using the given DSN.
func Open(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("store: parse dsn: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("store: connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("store: ping: %w", err)
	}
	return &Store{pool: pool}, nil
}

// OpenFromEnv connects using DATABASE_URL. It returns (nil, nil) when the
// variable is unset so callers can treat persistence as optional and keep the
// JSON debug export as the only output.
func OpenFromEnv(ctx context.Context) (*Store, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, nil
	}
	return Open(ctx, dsn)
}

// WithStore opens the database from DATABASE_URL, applies pending migrations,
// runs fn, and closes the pool. It reports attempted=false (with no error)
// when DATABASE_URL is unset, so engines can treat persistence as optional in
// development while the database remains the source of truth when configured.
func WithStore(ctx context.Context, fn func(*Store) error) (attempted bool, err error) {
	st, err := OpenFromEnv(ctx)
	if err != nil {
		return true, err
	}
	if st == nil {
		return false, nil
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return true, err
	}
	return true, fn(st)
}

// Close releases the pool.
// Pool exposes the underlying connection pool for ops tools (rescore, smoke).
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func (s *Store) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}

// Exec executes a raw query on the underlying connection pool.
func (s *Store) Exec(ctx context.Context, query string, args ...any) error {
	_, err := s.pool.Exec(ctx, query, args...)
	return err
}

// Migrate applies all embedded migrations that have not run yet, tracked in
// schema_migrations by filename.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `
		create table if not exists schema_migrations (
			version    text primary key,
			applied_at timestamptz not null default now()
		)`); err != nil {
		return fmt.Errorf("store: create schema_migrations: %w", err)
	}

	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("store: read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var exists bool
		if err := s.pool.QueryRow(ctx,
			`select exists(select 1 from schema_migrations where version = $1)`, name,
		).Scan(&exists); err != nil {
			return fmt.Errorf("store: check migration %s: %w", name, err)
		}
		if exists {
			continue
		}

		sql, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("store: read migration %s: %w", name, err)
		}

		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("store: begin migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("store: apply migration %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx,
			`insert into schema_migrations (version) values ($1)`, name); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("store: record migration %s: %w", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("store: commit migration %s: %w", name, err)
		}
	}
	return nil
}
