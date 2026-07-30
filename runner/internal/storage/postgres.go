package storage

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/portfolio/polyglot/runner/internal/domain"
)

type Postgres struct {
	pool *pgxpool.Pool
}

func Connect(ctx context.Context, dsn string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	store := &Postgres{pool: pool}
	if err := store.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return store, nil
}

func (p *Postgres) Close() {
	p.pool.Close()
}

func (p *Postgres) Ping(ctx context.Context) error {
	return p.pool.Ping(ctx)
}

func (p *Postgres) migrate(ctx context.Context) error {
	_, err := p.pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS experiments (
			id UUID PRIMARY KEY,
			config JSONB NOT NULL,
			status TEXT NOT NULL,
			results JSONB NOT NULL DEFAULT '[]'::jsonb,
			error TEXT NOT NULL DEFAULT '',
			conclusion TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			started_at TIMESTAMPTZ,
			completed_at TIMESTAMPTZ
		);
		CREATE INDEX IF NOT EXISTS experiments_created_at_idx
			ON experiments (created_at DESC);
	`)
	return err
}

func (p *Postgres) Create(ctx context.Context, experiment domain.Experiment) error {
	config, err := json.Marshal(experiment.Config)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `
		INSERT INTO experiments (id, config, status, created_at)
		VALUES ($1, $2, $3, $4)
	`, experiment.ID, config, experiment.Status, experiment.CreatedAt)
	return err
}

func (p *Postgres) MarkRunning(ctx context.Context, id string, started time.Time) error {
	_, err := p.pool.Exec(ctx, `
		UPDATE experiments SET status = 'running', started_at = $2 WHERE id = $1
	`, id, started)
	return err
}

func (p *Postgres) Complete(
	ctx context.Context,
	id string,
	results []domain.TargetResult,
	conclusion string,
	completed time.Time,
) error {
	body, err := json.Marshal(results)
	if err != nil {
		return err
	}
	_, err = p.pool.Exec(ctx, `
		UPDATE experiments
		SET status = 'completed', results = $2, conclusion = $3, completed_at = $4
		WHERE id = $1
	`, id, body, conclusion, completed)
	return err
}

func (p *Postgres) Fail(ctx context.Context, id, message string, completed time.Time) error {
	_, err := p.pool.Exec(ctx, `
		UPDATE experiments
		SET status = 'failed', error = $2, completed_at = $3
		WHERE id = $1
	`, id, message, completed)
	return err
}

func (p *Postgres) Get(ctx context.Context, id string) (domain.Experiment, error) {
	return collect(p.pool.QueryRow(ctx, `
		SELECT id, config, status, results, error, conclusion,
		       created_at, started_at, completed_at
		FROM experiments
		WHERE id = $1
	`, id))
}

func (p *Postgres) List(ctx context.Context, limit int) ([]domain.Experiment, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id, config, status, results, error, conclusion,
		       created_at, started_at, completed_at
		FROM experiments
		ORDER BY created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Experiment, error) {
		return collect(row)
	})
}

type scanner interface {
	Scan(dest ...any) error
}

func collect(row scanner) (domain.Experiment, error) {
	var experiment domain.Experiment
	var config, results []byte
	err := row.Scan(
		&experiment.ID,
		&config,
		&experiment.Status,
		&results,
		&experiment.Error,
		&experiment.Conclusion,
		&experiment.CreatedAt,
		&experiment.StartedAt,
		&experiment.CompletedAt,
	)
	if err != nil {
		return experiment, err
	}
	if err := json.Unmarshal(config, &experiment.Config); err != nil {
		return experiment, err
	}
	err = json.Unmarshal(results, &experiment.Results)
	return experiment, err
}
