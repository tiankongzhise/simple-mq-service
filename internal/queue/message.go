package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	defaultVisibilityTimeout = 30
	defaultReadQty           = 1
	defaultMaxPollSeconds    = 5
	defaultPollIntervalMS    = 100
	maxReadQty               = 100
)

type SendInput struct {
	Body         json.RawMessage `json:"body"`
	Headers      json.RawMessage `json:"headers,omitempty"`
	DelaySeconds int             `json:"delay_seconds,omitempty"`
	GroupID      string          `json:"group_id,omitempty"`
}

type SendResult struct {
	MessageID int64 `json:"msg_id"`
}

type BatchSendInput struct {
	Messages []SendInput `json:"messages"`
}

type ReadInput struct {
	VisibilityTimeout int `json:"visibility_timeout,omitempty"`
	Qty               int `json:"qty,omitempty"`
	MaxPollSeconds    int `json:"max_poll_seconds,omitempty"`
	PollIntervalMS    int `json:"poll_interval_ms,omitempty"`
}

type Message struct {
	ID         int64           `json:"msg_id"`
	ReadCount  int             `json:"read_count"`
	EnqueuedAt time.Time       `json:"enqueued_at"`
	VT         time.Time       `json:"vt"`
	Body       json.RawMessage `json:"body"`
	Headers    json.RawMessage `json:"headers"`
}

type Metrics struct {
	QueueName          string    `json:"queue_name"`
	QueueLength        int64     `json:"queue_length"`
	NewestMsgAgeSec    *int      `json:"newest_msg_age_sec"`
	OldestMsgAgeSec    *int      `json:"oldest_msg_age_sec"`
	TotalMessages      int64     `json:"total_messages"`
	ScrapeTime         time.Time `json:"scrape_time"`
	QueueVisibleLength int64     `json:"queue_visible_length"`
}

func (s *Service) SendMessage(ctx context.Context, tenantID, queueName string, input SendInput) (SendResult, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return SendResult{}, err
	}
	if err := validateSendInput(input); err != nil {
		return SendResult{}, err
	}

	var msgID int64
	err = s.db.QueryRowContext(ctx, `
		SELECT * FROM pgmq.send($1, $2::jsonb, $3::jsonb, $4::integer)
	`, queue.PGMQName, string(input.Body), headersWithGroup(input.Headers, input.GroupID), normalizedDelay(input.DelaySeconds)).Scan(&msgID)
	if err != nil {
		return SendResult{}, err
	}
	return SendResult{MessageID: msgID}, nil
}

func (s *Service) SendBatch(ctx context.Context, tenantID, queueName string, input BatchSendInput) ([]SendResult, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return nil, err
	}
	if len(input.Messages) == 0 {
		return nil, ErrInvalidJSON
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer rollback(tx)

	results := make([]SendResult, 0, len(input.Messages))
	for _, message := range input.Messages {
		if err := validateSendInput(message); err != nil {
			return nil, err
		}
		var msgID int64
		err := tx.QueryRowContext(ctx, `
			SELECT * FROM pgmq.send($1, $2::jsonb, $3::jsonb, $4::integer)
		`, queue.PGMQName, string(message.Body), headersWithGroup(message.Headers, message.GroupID), normalizedDelay(message.DelaySeconds)).Scan(&msgID)
		if err != nil {
			return nil, err
		}
		results = append(results, SendResult{MessageID: msgID})
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return results, nil
}

func (s *Service) ReadGroupedMessages(ctx context.Context, tenantID, queueName string, input ReadInput) ([]Message, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return nil, err
	}
	input = normalizeReadInput(input)
	if input.VisibilityTimeout <= 0 {
		return nil, ErrInvalidVisibility
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT msg_id, read_ct, enqueued_at, vt, message::text, COALESCE(headers, '{}'::jsonb)::text
		FROM pgmq.read_grouped($1, $2::integer, $3::integer)
	`, queue.PGMQName, input.VisibilityTimeout, input.Qty)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (s *Service) ReadGroupedMessagesWithPoll(ctx context.Context, tenantID, queueName string, input ReadInput) ([]Message, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return nil, err
	}
	input = normalizeReadInput(input)
	if input.VisibilityTimeout <= 0 {
		return nil, ErrInvalidVisibility
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT msg_id, read_ct, enqueued_at, vt, message::text, COALESCE(headers, '{}'::jsonb)::text
		FROM pgmq.read_grouped_with_poll($1, $2::integer, $3::integer, $4::integer, $5::integer)
	`, queue.PGMQName, input.VisibilityTimeout, input.Qty, input.MaxPollSeconds, input.PollIntervalMS)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (s *Service) SendTopic(ctx context.Context, tenantID, topicName string, input SendInput) ([]SendResult, error) {
	topic, err := s.GetTopic(ctx, tenantID, topicName)
	if err != nil {
		return nil, err
	}
	if err := validateSendInput(input); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT q.name, q.pgmq_name
		FROM topic_bindings tb
		JOIN queues q ON q.id = tb.queue_id
		WHERE tb.topic_id = $1
		ORDER BY q.name
	`, topic.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type target struct {
		name     string
		pgmqName string
	}
	targets := make([]target, 0)
	for rows.Next() {
		var item target
		if err := rows.Scan(&item.name, &item.pgmqName); err != nil {
			return nil, err
		}
		targets = append(targets, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(targets) == 0 {
		return nil, ErrNoTopicBindings
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer rollback(tx)

	results := make([]SendResult, 0, len(targets))
	for _, target := range targets {
		var msgID int64
		err := tx.QueryRowContext(ctx, `
			SELECT * FROM pgmq.send($1, $2::jsonb, $3::jsonb, $4::integer)
		`, target.pgmqName, string(input.Body), headersWithGroup(input.Headers, input.GroupID), normalizedDelay(input.DelaySeconds)).Scan(&msgID)
		if err != nil {
			return nil, err
		}
		results = append(results, SendResult{MessageID: msgID})
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return results, nil
}

func (s *Service) ReadMessages(ctx context.Context, tenantID, queueName string, input ReadInput) ([]Message, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return nil, err
	}
	input = normalizeReadInput(input)
	if input.VisibilityTimeout <= 0 {
		return nil, ErrInvalidVisibility
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT msg_id, read_ct, enqueued_at, vt, message::text, COALESCE(headers, '{}'::jsonb)::text
		FROM pgmq.read($1, $2::integer, $3::integer)
	`, queue.PGMQName, input.VisibilityTimeout, input.Qty)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (s *Service) ReadMessagesWithPoll(ctx context.Context, tenantID, queueName string, input ReadInput) ([]Message, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return nil, err
	}
	input = normalizeReadInput(input)
	if input.VisibilityTimeout <= 0 {
		return nil, ErrInvalidVisibility
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT msg_id, read_ct, enqueued_at, vt, message::text, COALESCE(headers, '{}'::jsonb)::text
		FROM pgmq.read_with_poll($1, $2::integer, $3::integer, $4::integer, $5::integer)
	`, queue.PGMQName, input.VisibilityTimeout, input.Qty, input.MaxPollSeconds, input.PollIntervalMS)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMessages(rows)
}

func (s *Service) DeleteMessage(ctx context.Context, tenantID, queueName string, messageID int64) error {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return err
	}
	var deleted bool
	if err := s.db.QueryRowContext(ctx, `SELECT pgmq.delete($1, $2)`, queue.PGMQName, messageID).Scan(&deleted); err != nil {
		return err
	}
	if !deleted {
		return ErrMessageNotFound
	}
	return nil
}

func (s *Service) ArchiveMessage(ctx context.Context, tenantID, queueName string, messageID int64) error {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return err
	}
	var archived bool
	if err := s.db.QueryRowContext(ctx, `SELECT pgmq.archive($1, $2)`, queue.PGMQName, messageID).Scan(&archived); err != nil {
		return err
	}
	if !archived {
		return ErrMessageNotFound
	}
	return nil
}

func (s *Service) SetVisibilityTimeout(ctx context.Context, tenantID, queueName string, messageID int64, vt int) (Message, error) {
	if vt <= 0 {
		return Message{}, ErrInvalidVisibility
	}
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return Message{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT msg_id, read_ct, enqueued_at, vt, message::text, COALESCE(headers, '{}'::jsonb)::text
		FROM pgmq.set_vt($1, $2, $3::integer)
	`, queue.PGMQName, messageID, vt)
	if err != nil {
		return Message{}, err
	}
	defer rows.Close()

	messages, err := scanMessages(rows)
	if err != nil {
		return Message{}, err
	}
	if len(messages) == 0 {
		return Message{}, ErrMessageNotFound
	}
	return messages[0], nil
}

func (s *Service) PurgeQueue(ctx context.Context, tenantID, queueName string) (int64, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return 0, err
	}
	var purged int64
	if err := s.db.QueryRowContext(ctx, `SELECT pgmq.purge_queue($1)`, queue.PGMQName).Scan(&purged); err != nil {
		return 0, err
	}
	return purged, nil
}

func (s *Service) Metrics(ctx context.Context, tenantID, queueName string) (Metrics, error) {
	queue, err := s.GetQueue(ctx, tenantID, queueName)
	if err != nil {
		return Metrics{}, err
	}

	var metrics Metrics
	err = s.db.QueryRowContext(ctx, `
		SELECT queue_name, queue_length, newest_msg_age_sec, oldest_msg_age_sec, total_messages, scrape_time, queue_visible_length
		FROM pgmq.metrics($1)
	`, queue.PGMQName).Scan(
		&metrics.QueueName,
		&metrics.QueueLength,
		&metrics.NewestMsgAgeSec,
		&metrics.OldestMsgAgeSec,
		&metrics.TotalMessages,
		&metrics.ScrapeTime,
		&metrics.QueueVisibleLength,
	)
	if err != nil {
		return Metrics{}, err
	}
	metrics.QueueName = queue.Name
	return metrics, nil
}

func validateSendInput(input SendInput) error {
	if len(input.Body) == 0 || !json.Valid(input.Body) {
		return ErrInvalidJSON
	}
	if len(input.Headers) > 0 && !json.Valid(input.Headers) {
		return ErrInvalidJSON
	}
	return nil
}

func normalizedHeaders(headers json.RawMessage) string {
	if len(headers) == 0 {
		return "{}"
	}
	return string(headers)
}

func headersWithGroup(headers json.RawMessage, groupID string) string {
	merged := map[string]any{}
	if len(headers) > 0 {
		_ = json.Unmarshal(headers, &merged)
	}
	if groupID != "" {
		merged["x-pgmq-group"] = groupID
	}
	body, err := json.Marshal(merged)
	if err != nil {
		return fmt.Sprintf(`{"x-pgmq-group":%q}`, groupID)
	}
	return string(body)
}

func normalizedDelay(delay int) int {
	if delay < 0 {
		return 0
	}
	return delay
}

func normalizeReadInput(input ReadInput) ReadInput {
	if input.VisibilityTimeout == 0 {
		input.VisibilityTimeout = defaultVisibilityTimeout
	}
	if input.Qty <= 0 {
		input.Qty = defaultReadQty
	}
	if input.Qty > maxReadQty {
		input.Qty = maxReadQty
	}
	if input.MaxPollSeconds <= 0 {
		input.MaxPollSeconds = defaultMaxPollSeconds
	}
	if input.PollIntervalMS <= 0 {
		input.PollIntervalMS = defaultPollIntervalMS
	}
	return input
}

func scanMessages(rows *sql.Rows) ([]Message, error) {
	messages := make([]Message, 0)
	for rows.Next() {
		var message Message
		var body string
		var headers string
		err := rows.Scan(
			&message.ID,
			&message.ReadCount,
			&message.EnqueuedAt,
			&message.VT,
			&body,
			&headers,
		)
		if err != nil {
			return nil, err
		}
		message.Body = json.RawMessage(body)
		message.Headers = json.RawMessage(headers)
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return messages, nil
		}
		return nil, err
	}
	return messages, nil
}
