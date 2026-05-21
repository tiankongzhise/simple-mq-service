package queue

import (
	"errors"
	"net/http"
)

var (
	ErrInvalidName       = errors.New("名称只能包含字母、数字、下划线和中划线，长度为 1 到 28")
	ErrQueueNotFound     = errors.New("队列不存在")
	ErrQueueExists       = errors.New("队列已存在")
	ErrMessageNotFound   = errors.New("消息不存在")
	ErrTopicNotFound     = errors.New("topic 不存在")
	ErrTopicExists       = errors.New("topic 已存在")
	ErrBindingExists     = errors.New("绑定关系已存在")
	ErrBindingNotFound   = errors.New("绑定关系不存在")
	ErrInvalidJSON       = errors.New("消息 body 必须是有效 JSON")
	ErrNoTopicBindings   = errors.New("topic 没有绑定任何队列")
	ErrInvalidVisibility = errors.New("可见性超时必须大于 0")
)

func Code(err error) string {
	switch {
	case errors.Is(err, ErrInvalidName),
		errors.Is(err, ErrInvalidJSON),
		errors.Is(err, ErrInvalidVisibility):
		return "invalid_request"
	case errors.Is(err, ErrQueueNotFound):
		return "queue_not_found"
	case errors.Is(err, ErrMessageNotFound):
		return "message_not_found"
	case errors.Is(err, ErrTopicNotFound):
		return "topic_not_found"
	case errors.Is(err, ErrQueueExists):
		return "queue_exists"
	case errors.Is(err, ErrTopicExists):
		return "topic_exists"
	case errors.Is(err, ErrBindingExists):
		return "binding_exists"
	case errors.Is(err, ErrBindingNotFound):
		return "binding_not_found"
	case errors.Is(err, ErrNoTopicBindings):
		return "no_topic_bindings"
	default:
		return "internal_error"
	}
}

func Status(err error) int {
	switch {
	case errors.Is(err, ErrQueueNotFound),
		errors.Is(err, ErrMessageNotFound),
		errors.Is(err, ErrTopicNotFound),
		errors.Is(err, ErrBindingNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrQueueExists),
		errors.Is(err, ErrTopicExists),
		errors.Is(err, ErrBindingExists):
		return http.StatusConflict
	case errors.Is(err, ErrInvalidName),
		errors.Is(err, ErrInvalidJSON),
		errors.Is(err, ErrInvalidVisibility),
		errors.Is(err, ErrNoTopicBindings):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func PublicMessage(err error) string {
	switch {
	case errors.Is(err, ErrInvalidName),
		errors.Is(err, ErrQueueNotFound),
		errors.Is(err, ErrQueueExists),
		errors.Is(err, ErrMessageNotFound),
		errors.Is(err, ErrTopicNotFound),
		errors.Is(err, ErrTopicExists),
		errors.Is(err, ErrBindingExists),
		errors.Is(err, ErrBindingNotFound),
		errors.Is(err, ErrInvalidJSON),
		errors.Is(err, ErrNoTopicBindings),
		errors.Is(err, ErrInvalidVisibility):
		return err.Error()
	default:
		return "内部错误"
	}
}
