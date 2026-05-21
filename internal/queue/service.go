package queue

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/tiankongzhise/simple-mq-service/internal/tenant"
)

type Service struct {
	db *sql.DB
}

type Queue struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	Name        string    `json:"name"`
	PGMQName    string    `json:"pgmq_name,omitempty"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type QueueInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

func (s *Service) ListQueues(ctx context.Context, tenantID string) ([]Queue, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, name, pgmq_name, description, created_at, updated_at
		FROM queues
		WHERE tenant_id = $1
		ORDER BY name
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	queues := make([]Queue, 0)
	for rows.Next() {
		queue, err := scanQueue(rows)
		if err != nil {
			return nil, err
		}
		queues = append(queues, queue)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return queues, nil
}

func (s *Service) CreateQueue(ctx context.Context, tenantID string, input QueueInput) (Queue, error) {
	name := strings.TrimSpace(input.Name)
	if err := tenant.ValidateName(name); err != nil {
		return Queue{}, ErrInvalidName
	}
	pgmqName, err := tenant.PGMQName(tenantID, name)
	if err != nil {
		return Queue{}, ErrInvalidName
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Queue{}, err
	}
	defer rollback(tx)

	if _, err := tx.ExecContext(ctx, `SELECT pgmq.create($1)`, pgmqName); err != nil {
		return Queue{}, err
	}

	var queue Queue
	err = tx.QueryRowContext(ctx, `
		INSERT INTO queues (tenant_id, name, pgmq_name, description)
		VALUES ($1, $2, $3, $4)
		RETURNING id, tenant_id, name, pgmq_name, description, created_at, updated_at
	`, tenantID, name, pgmqName, strings.TrimSpace(input.Description)).Scan(
		&queue.ID,
		&queue.TenantID,
		&queue.Name,
		&queue.PGMQName,
		&queue.Description,
		&queue.CreatedAt,
		&queue.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return Queue{}, ErrQueueExists
		}
		return Queue{}, err
	}

	if err := tx.Commit(); err != nil {
		return Queue{}, err
	}
	return queue, nil
}

func (s *Service) GetQueue(ctx context.Context, tenantID, name string) (Queue, error) {
	var queue Queue
	err := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, name, pgmq_name, description, created_at, updated_at
		FROM queues
		WHERE tenant_id = $1 AND name = $2
	`, tenantID, name).Scan(
		&queue.ID,
		&queue.TenantID,
		&queue.Name,
		&queue.PGMQName,
		&queue.Description,
		&queue.CreatedAt,
		&queue.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Queue{}, ErrQueueNotFound
	}
	if err != nil {
		return Queue{}, err
	}
	return queue, nil
}

func (s *Service) UpdateQueue(ctx context.Context, tenantID, name string, input QueueInput) (Queue, error) {
	var queue Queue
	err := s.db.QueryRowContext(ctx, `
		UPDATE queues
		SET description = $3, updated_at = now()
		WHERE tenant_id = $1 AND name = $2
		RETURNING id, tenant_id, name, pgmq_name, description, created_at, updated_at
	`, tenantID, name, strings.TrimSpace(input.Description)).Scan(
		&queue.ID,
		&queue.TenantID,
		&queue.Name,
		&queue.PGMQName,
		&queue.Description,
		&queue.CreatedAt,
		&queue.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Queue{}, ErrQueueNotFound
	}
	if err != nil {
		return Queue{}, err
	}
	return queue, nil
}

func (s *Service) DeleteQueue(ctx context.Context, tenantID, name string) error {
	queue, err := s.GetQueue(ctx, tenantID, name)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollback(tx)

	if _, err := tx.ExecContext(ctx, `DELETE FROM queues WHERE id = $1`, queue.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SELECT pgmq.drop_queue($1)`, queue.PGMQName); err != nil {
		return err
	}
	return tx.Commit()
}

type queueScanner interface {
	Scan(dest ...any) error
}

func scanQueue(scanner queueScanner) (Queue, error) {
	var queue Queue
	err := scanner.Scan(
		&queue.ID,
		&queue.TenantID,
		&queue.Name,
		&queue.PGMQName,
		&queue.Description,
		&queue.CreatedAt,
		&queue.UpdatedAt,
	)
	return queue, err
}

func rollback(tx *sql.Tx) {
	_ = tx.Rollback()
}

func isUniqueViolation(err error) bool {
	return strings.Contains(err.Error(), "SQLSTATE 23505")
}
