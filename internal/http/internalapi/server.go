package internalapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/tiankongzhise/simple-mq-service/internal/auth"
	"github.com/tiankongzhise/simple-mq-service/internal/http/public"
	"github.com/tiankongzhise/simple-mq-service/internal/http/respond"
	"github.com/tiankongzhise/simple-mq-service/internal/queue"
)

type Server struct {
	auth  *auth.Service
	queue *queue.Service
}

func NewServer(authService *auth.Service, queueService *queue.Service) *Server {
	return &Server{auth: authService, queue: queueService}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/v1/queues", s.handleQueues)
	mux.HandleFunc("/v1/queues/", s.handleQueueByName)
	mux.HandleFunc("/v1/topics", s.handleTopics)
	mux.HandleFunc("/v1/topics/", s.handleTopicByName)
	return mux
}

func (s *Server) tenantID(w http.ResponseWriter, r *http.Request) (string, bool) {
	tenantID := strings.TrimSpace(r.Header.Get("X-Tenant-ID"))
	if tenantID != "" {
		return tenantID, true
	}

	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		respond.Error(w, http.StatusUnauthorized, "missing_identity", "缺少 X-Tenant-ID 或 X-User-ID")
		return "", false
	}
	user, err := s.auth.UserByID(r.Context(), userID)
	if err != nil {
		respond.Error(w, http.StatusUnauthorized, auth.ErrorCode(err), auth.PublicMessage(err))
		return "", false
	}
	return user.TenantID, true
}

func (s *Server) handleQueues(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := s.tenantID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		queues, err := s.queue.ListQueues(r.Context(), tenantID)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "internal_error", "内部错误")
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"queues": queues})
	case http.MethodPost:
		var input queue.QueueInput
		if err := public.ReadJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		created, err := s.queue.CreateQueue(r.Context(), tenantID, input)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusCreated, map[string]any{"queue": created})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleQueueByName(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := s.tenantID(w, r)
	if !ok {
		return
	}
	segments := pathSegments(strings.TrimPrefix(r.URL.Path, "/v1/queues/"))
	if len(segments) == 0 {
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	name := segments[0]
	if len(segments) > 1 {
		s.handleQueueNested(w, r, tenantID, name, segments[1:])
		return
	}

	switch r.Method {
	case http.MethodGet:
		found, err := s.queue.GetQueue(r.Context(), tenantID, name)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"queue": found})
	case http.MethodPatch:
		var input queue.QueueInput
		if err := public.ReadJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		updated, err := s.queue.UpdateQueue(r.Context(), tenantID, name, input)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"queue": updated})
	case http.MethodDelete:
		if err := s.queue.DeleteQueue(r.Context(), tenantID, name); err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleQueueNested(w http.ResponseWriter, r *http.Request, tenantID, name string, segments []string) {
	switch {
	case len(segments) == 1 && segments[0] == "messages":
		s.handleSendMessage(w, r, tenantID, name)
	case len(segments) == 2 && segments[0] == "messages" && segments[1] == "batch":
		s.handleSendBatch(w, r, tenantID, name)
	case len(segments) == 1 && segments[0] == "read":
		s.handleRead(w, r, tenantID, name, false, false)
	case len(segments) == 2 && segments[0] == "read" && segments[1] == "poll":
		s.handleRead(w, r, tenantID, name, true, false)
	case len(segments) == 2 && segments[0] == "read" && segments[1] == "grouped":
		s.handleRead(w, r, tenantID, name, false, true)
	case len(segments) == 3 && segments[0] == "read" && segments[1] == "grouped" && segments[2] == "poll":
		s.handleRead(w, r, tenantID, name, true, true)
	case len(segments) == 1 && segments[0] == "metrics":
		s.handleMetrics(w, r, tenantID, name)
	case len(segments) == 1 && segments[0] == "purge":
		s.handlePurge(w, r, tenantID, name)
	case len(segments) == 3 && segments[0] == "messages" && segments[2] == "delete":
		s.handleMessageAction(w, r, tenantID, name, segments[1], "delete")
	case len(segments) == 3 && segments[0] == "messages" && segments[2] == "archive":
		s.handleMessageAction(w, r, tenantID, name, segments[1], "archive")
	case len(segments) == 3 && segments[0] == "messages" && segments[2] == "visibility":
		s.handleVisibility(w, r, tenantID, name, segments[1])
	default:
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
	}
}

func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.SendInput
	if err := public.ReadJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	result, err := s.queue.SendMessage(r.Context(), tenantID, name, input)
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusCreated, map[string]any{"message": result})
}

func (s *Server) handleSendBatch(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.BatchSendInput
	if err := public.ReadJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	results, err := s.queue.SendBatch(r.Context(), tenantID, name, input)
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusCreated, map[string]any{"messages": results})
}

func (s *Server) handleRead(w http.ResponseWriter, r *http.Request, tenantID, name string, poll, grouped bool) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.ReadInput
	if err := public.ReadJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}

	var (
		messages []queue.Message
		err      error
	)
	switch {
	case poll && grouped:
		messages, err = s.queue.ReadGroupedMessagesWithPoll(r.Context(), tenantID, name, input)
	case grouped:
		messages, err = s.queue.ReadGroupedMessages(r.Context(), tenantID, name, input)
	case poll:
		messages, err = s.queue.ReadMessagesWithPoll(r.Context(), tenantID, name, input)
	default:
		messages, err = s.queue.ReadMessages(r.Context(), tenantID, name, input)
	}
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"messages": messages})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodGet {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	metrics, err := s.queue.Metrics(r.Context(), tenantID, name)
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"metrics": metrics})
}

func (s *Server) handlePurge(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	count, err := s.queue.PurgeQueue(r.Context(), tenantID, name)
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"purged": count})
}

func (s *Server) handleMessageAction(w http.ResponseWriter, r *http.Request, tenantID, name, messageIDRaw, action string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	messageID, ok := parseMessageID(w, messageIDRaw)
	if !ok {
		return
	}
	var err error
	if action == "delete" {
		err = s.queue.DeleteMessage(r.Context(), tenantID, name, messageID)
	} else {
		err = s.queue.ArchiveMessage(r.Context(), tenantID, name, messageID)
	}
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleVisibility(w http.ResponseWriter, r *http.Request, tenantID, name, messageIDRaw string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	messageID, ok := parseMessageID(w, messageIDRaw)
	if !ok {
		return
	}
	var input struct {
		VisibilityTimeout int `json:"visibility_timeout"`
	}
	if err := public.ReadJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	message, err := s.queue.SetVisibilityTimeout(r.Context(), tenantID, name, messageID, input.VisibilityTimeout)
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"message": message})
}

func (s *Server) handleTopics(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := s.tenantID(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		topics, err := s.queue.ListTopics(r.Context(), tenantID)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "internal_error", "内部错误")
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"topics": topics})
	case http.MethodPost:
		var input queue.TopicInput
		if err := public.ReadJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		topic, err := s.queue.CreateTopic(r.Context(), tenantID, input)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusCreated, map[string]any{"topic": topic})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleTopicByName(w http.ResponseWriter, r *http.Request) {
	tenantID, ok := s.tenantID(w, r)
	if !ok {
		return
	}
	segments := pathSegments(strings.TrimPrefix(r.URL.Path, "/v1/topics/"))
	if len(segments) == 0 {
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	name := segments[0]
	if len(segments) > 1 {
		s.handleTopicNested(w, r, tenantID, name, segments[1:])
		return
	}
	switch r.Method {
	case http.MethodGet:
		topic, err := s.queue.GetTopic(r.Context(), tenantID, name)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"topic": topic})
	case http.MethodPatch:
		var input queue.TopicInput
		if err := public.ReadJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		topic, err := s.queue.UpdateTopic(r.Context(), tenantID, name, input)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"topic": topic})
	case http.MethodDelete:
		if err := s.queue.DeleteTopic(r.Context(), tenantID, name); err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleTopicNested(w http.ResponseWriter, r *http.Request, tenantID, name string, segments []string) {
	switch {
	case len(segments) == 1 && segments[0] == "messages":
		s.handleTopicMessages(w, r, tenantID, name)
	case len(segments) == 1 && segments[0] == "bindings":
		s.handleTopicBindings(w, r, tenantID, name)
	case len(segments) == 2 && segments[0] == "bindings":
		s.handleTopicBindingByQueue(w, r, tenantID, name, segments[1])
	default:
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
	}
}

func (s *Server) handleTopicMessages(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.SendInput
	if err := public.ReadJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	results, err := s.queue.SendTopic(r.Context(), tenantID, name, input)
	if err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusCreated, map[string]any{"messages": results})
}

func (s *Server) handleTopicBindings(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	switch r.Method {
	case http.MethodGet:
		bindings, err := s.queue.ListTopicBindings(r.Context(), tenantID, name)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"bindings": bindings})
	case http.MethodPost:
		var input struct {
			QueueName string `json:"queue_name"`
		}
		if err := public.ReadJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		binding, err := s.queue.BindTopic(r.Context(), tenantID, name, input.QueueName)
		if err != nil {
			respondQueueError(w, err)
			return
		}
		respond.JSON(w, http.StatusCreated, map[string]any{"binding": binding})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleTopicBindingByQueue(w http.ResponseWriter, r *http.Request, tenantID, name, queueName string) {
	if r.Method != http.MethodDelete {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	if err := s.queue.UnbindTopic(r.Context(), tenantID, name, queueName); err != nil {
		respondQueueError(w, err)
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func respondQueueError(w http.ResponseWriter, err error) {
	respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
}

func parseMessageID(w http.ResponseWriter, raw string) (int64, bool) {
	messageID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || messageID <= 0 {
		respond.Error(w, http.StatusBadRequest, "invalid_request", "消息 ID 无效")
		return 0, false
	}
	return messageID, true
}

func pathSegments(path string) []string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, "/")
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			segments = append(segments, part)
		}
	}
	return segments
}
