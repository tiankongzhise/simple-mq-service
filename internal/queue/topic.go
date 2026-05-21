package queue

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/tiankongzhise/simple-mq-service/internal/tenant"
)

type Topic struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type TopicInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type TopicBinding struct {
	TopicID   string    `json:"topic_id"`
	QueueID   string    `json:"queue_id"`
	QueueName string    `json:"queue_name"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Service) ListTopics(ctx context.Context, tenantID string) ([]Topic, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, name, description, created_at, updated_at
		FROM topics
		WHERE tenant_id = $1
		ORDER BY name
	`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	topics := make([]Topic, 0)
	for rows.Next() {
		topic, err := scanTopic(rows)
		if err != nil {
			return nil, err
		}
		topics = append(topics, topic)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return topics, nil
}

func (s *Service) CreateTopic(ctx context.Context, tenantID string, input TopicInput) (Topic, error) {
	name := strings.TrimSpace(input.Name)
	if err := tenant.ValidateName(name); err != nil {
		return Topic{}, ErrInvalidName
	}

	var topic Topic
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO topics (tenant_id, name, description)
		VALUES ($1, $2, $3)
		RETURNING id, tenant_id, name, description, created_at, updated_at
	`, tenantID, name, strings.TrimSpace(input.Description)).Scan(
		&topic.ID,
		&topic.TenantID,
		&topic.Name,
		&topic.Description,
		&topic.CreatedAt,
		&topic.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return Topic{}, ErrTopicExists
		}
		return Topic{}, err
	}
	return topic, nil
}

func (s *Service) GetTopic(ctx context.Context, tenantID, name string) (Topic, error) {
	var topic Topic
	err := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, name, description, created_at, updated_at
		FROM topics
		WHERE tenant_id = $1 AND name = $2
	`, tenantID, name).Scan(
		&topic.ID,
		&topic.TenantID,
		&topic.Name,
		&topic.Description,
		&topic.CreatedAt,
		&topic.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Topic{}, ErrTopicNotFound
	}
	if err != nil {
		return Topic{}, err
	}
	return topic, nil
}

func (s *Service) UpdateTopic(ctx context.Context, tenantID, name string, input TopicInput) (Topic, error) {
	var topic Topic
	err := s.db.QueryRowContext(ctx, `
		UPDATE topics
		SET description = $3, updated_at = now()
		WHERE tenant_id = $1 AND name = $2
		RETURNING id, tenant_id, name, description, created_at, updated_at
	`, tenantID, name, strings.TrimSpace(input.Description)).Scan(
		&topic.ID,
		&topic.TenantID,
		&topic.Name,
		&topic.Description,
		&topic.CreatedAt,
		&topic.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Topic{}, ErrTopicNotFound
	}
	if err != nil {
		return Topic{}, err
	}
	return topic, nil
}

func (s *Service) DeleteTopic(ctx context.Context, tenantID, name string) error {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM topics
		WHERE tenant_id = $1 AND name = $2
	`, tenantID, name)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrTopicNotFound
	}
	return nil
}

func (s *Service) BindTopic(ctx context.Context, tenantID, topicName, queueName string) (TopicBinding, error) {
	topic, err := s.GetTopic(ctx, tenantID, topicName)
	if err != nil {
		return TopicBinding{}, err
	}
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return TopicBinding{}, err
	}

	var binding TopicBinding
	err = s.db.QueryRowContext(ctx, `
		INSERT INTO topic_bindings (topic_id, queue_id)
		VALUES ($1, $2)
		RETURNING topic_id, queue_id, created_at
	`, topic.ID, queue.ID).Scan(&binding.TopicID, &binding.QueueID, &binding.CreatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return TopicBinding{}, ErrBindingExists
		}
		return TopicBinding{}, err
	}
	binding.QueueName = queue.Name
	return binding, nil
}

func (s *Service) UnbindTopic(ctx context.Context, tenantID, topicName, queueName string) error {
	topic, err := s.GetTopic(ctx, tenantID, topicName)
	if err != nil {
		return err
	}
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return err
	}

	result, err := s.db.ExecContext(ctx, `
		DELETE FROM topic_bindings
		WHERE topic_id = $1 AND queue_id = $2
	`, topic.ID, queue.ID)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrBindingNotFound
	}
	return nil
}

func (s *Service) ListTopicBindings(ctx context.Context, tenantID, topicName string) ([]TopicBinding, error) {
	topic, err := s.GetTopic(ctx, tenantID, topicName)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT tb.topic_id, tb.queue_id, q.name, tb.created_at
		FROM topic_bindings tb
		JOIN queues q ON q.id = tb.queue_id
		WHERE tb.topic_id = $1
		ORDER BY q.name
	`, topic.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bindings := make([]TopicBinding, 0)
	for rows.Next() {
		var binding TopicBinding
		if err := rows.Scan(&binding.TopicID, &binding.QueueID, &binding.QueueName, &binding.CreatedAt); err != nil {
			return nil, err
		}
		bindings = append(bindings, binding)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return bindings, nil
}

type topicScanner interface {
	Scan(dest ...any) error
}

func scanTopic(scanner topicScanner) (Topic, error) {
	var topic Topic
	err := scanner.Scan(
		&topic.ID,
		&topic.TenantID,
		&topic.Name,
		&topic.Description,
		&topic.CreatedAt,
		&topic.UpdatedAt,
	)
	return topic, err
}
