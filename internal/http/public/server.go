package public

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/tiankongzhise/simple-mq-service/internal/auth"
	"github.com/tiankongzhise/simple-mq-service/internal/http/respond"
	"github.com/tiankongzhise/simple-mq-service/internal/queue"
)

const sessionCookieName = "simple_mq_session"

type Server struct {
	auth         *auth.Service
	queue        *queue.Service
	cookieSecure bool
}

func NewServer(authService *auth.Service, queueService *queue.Service, cookieSecure bool) *Server {
	return &Server{auth: authService, queue: queueService, cookieSecure: cookieSecure}
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/login", s.handleLoginPage)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/api/register", s.handleRegister)
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/logout", s.handleLogout)
	mux.HandleFunc("/api/me", s.handleMe)
	mux.HandleFunc("/api/queues", s.handleQueues)
	mux.HandleFunc("/api/queues/", s.handleQueueByName)
	mux.HandleFunc("/api/topics", s.handleTopics)
	mux.HandleFunc("/api/topics/", s.handleTopicByName)
	return mux
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}

	var req struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		InviteCode string `json:"invite_code"`
	}
	if err := readJSON(r, &req); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}

	user, err := s.auth.Register(r.Context(), req.Email, req.Password, req.InviteCode)
	if err != nil {
		respond.Error(w, statusForAuthError(err), auth.ErrorCode(err), auth.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}

	session, token, err := s.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		respond.Error(w, statusForAuthError(err), auth.ErrorCode(err), auth.PublicMessage(err))
		return
	}
	s.setSessionCookie(w, token, session.ExpiresAt)
	respond.JSON(w, http.StatusOK, map[string]any{"user": session.User, "expires_at": session.ExpiresAt})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err == nil {
		_ = s.auth.Logout(r.Context(), cookie.Value)
	}
	s.clearSessionCookie(w)
	respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	session, ok := s.currentSession(w, r)
	if !ok {
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"user": session.User, "expires_at": session.ExpiresAt})
}

func (s *Server) handleQueues(w http.ResponseWriter, r *http.Request) {
	session, ok := s.currentSession(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		queues, err := s.queue.ListQueues(r.Context(), session.User.TenantID)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "internal_error", "内部错误")
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"queues": queues})
	case http.MethodPost:
		var input queue.QueueInput
		if err := readJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		created, err := s.queue.CreateQueue(r.Context(), session.User.TenantID, input)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusCreated, map[string]any{"queue": created})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleQueueByName(w http.ResponseWriter, r *http.Request) {
	session, ok := s.currentSession(w, r)
	if !ok {
		return
	}

	segments := pathSegments(strings.TrimPrefix(r.URL.Path, "/api/queues/"))
	if len(segments) == 0 {
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	name := segments[0]
	if len(segments) > 1 {
		s.handleQueueNested(w, r, session.User.TenantID, name, segments[1:])
		return
	}

	switch r.Method {
	case http.MethodGet:
		found, err := s.queue.GetQueue(r.Context(), session.User.TenantID, name)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"queue": found})
	case http.MethodPatch:
		var input queue.QueueInput
		if err := readJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		updated, err := s.queue.UpdateQueue(r.Context(), session.User.TenantID, name, input)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"queue": updated})
	case http.MethodDelete:
		if err := s.queue.DeleteQueue(r.Context(), session.User.TenantID, name); err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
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
		s.handleQueueMessages(w, r, tenantID, name)
	case len(segments) == 2 && segments[0] == "messages" && segments[1] == "batch":
		s.handleQueueMessagesBatch(w, r, tenantID, name)
	case len(segments) == 1 && segments[0] == "read":
		s.handleQueueRead(w, r, tenantID, name, false)
	case len(segments) == 2 && segments[0] == "read" && segments[1] == "poll":
		s.handleQueueRead(w, r, tenantID, name, true)
	case len(segments) == 2 && segments[0] == "read" && segments[1] == "grouped":
		s.handleQueueGroupedRead(w, r, tenantID, name, false)
	case len(segments) == 3 && segments[0] == "read" && segments[1] == "grouped" && segments[2] == "poll":
		s.handleQueueGroupedRead(w, r, tenantID, name, true)
	case len(segments) == 1 && segments[0] == "purge":
		s.handleQueuePurge(w, r, tenantID, name)
	case len(segments) == 1 && segments[0] == "metrics":
		s.handleQueueMetrics(w, r, tenantID, name)
	case len(segments) == 3 && segments[0] == "messages" && segments[2] == "delete":
		s.handleQueueMessageAction(w, r, tenantID, name, segments[1], "delete")
	case len(segments) == 3 && segments[0] == "messages" && segments[2] == "archive":
		s.handleQueueMessageAction(w, r, tenantID, name, segments[1], "archive")
	case len(segments) == 3 && segments[0] == "messages" && segments[2] == "visibility":
		s.handleQueueMessageVisibility(w, r, tenantID, name, segments[1])
	default:
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
	}
}

func (s *Server) handleTopics(w http.ResponseWriter, r *http.Request) {
	session, ok := s.currentSession(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodGet:
		topics, err := s.queue.ListTopics(r.Context(), session.User.TenantID)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "internal_error", "内部错误")
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"topics": topics})
	case http.MethodPost:
		var input queue.TopicInput
		if err := readJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		topic, err := s.queue.CreateTopic(r.Context(), session.User.TenantID, input)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusCreated, map[string]any{"topic": topic})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleTopicByName(w http.ResponseWriter, r *http.Request) {
	session, ok := s.currentSession(w, r)
	if !ok {
		return
	}
	segments := pathSegments(strings.TrimPrefix(r.URL.Path, "/api/topics/"))
	if len(segments) == 0 {
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	name := segments[0]
	if len(segments) > 1 {
		s.handleTopicNested(w, r, session.User.TenantID, name, segments[1:])
		return
	}

	switch r.Method {
	case http.MethodGet:
		topic, err := s.queue.GetTopic(r.Context(), session.User.TenantID, name)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"topic": topic})
	case http.MethodPatch:
		var input queue.TopicInput
		if err := readJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		topic, err := s.queue.UpdateTopic(r.Context(), session.User.TenantID, name, input)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"topic": topic})
	case http.MethodDelete:
		if err := s.queue.DeleteTopic(r.Context(), session.User.TenantID, name); err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
}

func (s *Server) handleTopicNested(w http.ResponseWriter, r *http.Request, tenantID, name string, segments []string) {
	switch {
	case len(segments) == 1 && segments[0] == "bindings":
		s.handleTopicBindings(w, r, tenantID, name)
	case len(segments) == 2 && segments[0] == "bindings":
		s.handleTopicBindingByQueue(w, r, tenantID, name, segments[1])
	case len(segments) == 1 && segments[0] == "messages":
		s.handleTopicMessages(w, r, tenantID, name)
	default:
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
	}
}

func (s *Server) handleTopicBindings(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	switch r.Method {
	case http.MethodGet:
		bindings, err := s.queue.ListTopicBindings(r.Context(), tenantID, name)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"bindings": bindings})
	case http.MethodPost:
		var input struct {
			QueueName string `json:"queue_name"`
		}
		if err := readJSON(r, &input); err != nil {
			respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
			return
		}
		binding, err := s.queue.BindTopic(r.Context(), tenantID, name, input.QueueName)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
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
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTopicMessages(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.SendInput
	if err := readJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	results, err := s.queue.SendTopic(r.Context(), tenantID, name, input)
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusCreated, map[string]any{"messages": results})
}

func (s *Server) handleQueueMessages(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.SendInput
	if err := readJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	result, err := s.queue.SendMessage(r.Context(), tenantID, name, input)
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusCreated, map[string]any{"message": result})
}

func (s *Server) handleQueueMessagesBatch(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.BatchSendInput
	if err := readJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	results, err := s.queue.SendBatch(r.Context(), tenantID, name, input)
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusCreated, map[string]any{"messages": results})
}

func (s *Server) handleQueueRead(w http.ResponseWriter, r *http.Request, tenantID, name string, poll bool) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.ReadInput
	if err := readJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	var (
		messages []queue.Message
		err      error
	)
	if poll {
		messages, err = s.queue.ReadMessagesWithPoll(r.Context(), tenantID, name, input)
	} else {
		messages, err = s.queue.ReadMessages(r.Context(), tenantID, name, input)
	}
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"messages": messages})
}

func (s *Server) handleQueueGroupedRead(w http.ResponseWriter, r *http.Request, tenantID, name string, poll bool) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	var input queue.ReadInput
	if err := readJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	var (
		messages []queue.Message
		err      error
	)
	if poll {
		messages, err = s.queue.ReadGroupedMessagesWithPoll(r.Context(), tenantID, name, input)
	} else {
		messages, err = s.queue.ReadGroupedMessages(r.Context(), tenantID, name, input)
	}
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"messages": messages})
}

func (s *Server) handleQueueMessageAction(w http.ResponseWriter, r *http.Request, tenantID, name, messageIDRaw, action string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	messageID, err := strconv.ParseInt(messageIDRaw, 10, 64)
	if err != nil || messageID <= 0 {
		respond.Error(w, http.StatusBadRequest, "invalid_request", "消息 ID 无效")
		return
	}

	switch action {
	case "delete":
		err = s.queue.DeleteMessage(r.Context(), tenantID, name, messageID)
	case "archive":
		err = s.queue.ArchiveMessage(r.Context(), tenantID, name, messageID)
	default:
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleQueueMessageVisibility(w http.ResponseWriter, r *http.Request, tenantID, name, messageIDRaw string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	messageID, err := strconv.ParseInt(messageIDRaw, 10, 64)
	if err != nil || messageID <= 0 {
		respond.Error(w, http.StatusBadRequest, "invalid_request", "消息 ID 无效")
		return
	}
	var input struct {
		VisibilityTimeout int `json:"visibility_timeout"`
	}
	if err := readJSON(r, &input); err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_json", "请求 JSON 无效")
		return
	}
	message, err := s.queue.SetVisibilityTimeout(r.Context(), tenantID, name, messageID, input.VisibilityTimeout)
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"message": message})
}

func (s *Server) handleQueuePurge(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodPost {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	count, err := s.queue.PurgeQueue(r.Context(), tenantID, name)
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"purged": count})
}

func (s *Server) handleQueueMetrics(w http.ResponseWriter, r *http.Request, tenantID, name string) {
	if r.Method != http.MethodGet {
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
		return
	}
	metrics, err := s.queue.Metrics(r.Context(), tenantID, name)
	if err != nil {
		respond.Error(w, queue.Status(err), queue.Code(err), queue.PublicMessage(err))
		return
	}
	respond.JSON(w, http.StatusOK, map[string]any{"metrics": metrics})
}

func (s *Server) currentSession(w http.ResponseWriter, r *http.Request) (auth.Session, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if errors.Is(err, http.ErrNoCookie) {
		respond.Error(w, http.StatusUnauthorized, "unauthenticated", "未登录")
		return auth.Session{}, false
	}
	if err != nil {
		respond.Error(w, http.StatusBadRequest, "invalid_cookie", "会话 Cookie 无效")
		return auth.Session{}, false
	}
	session, err := s.auth.Authenticate(r.Context(), cookie.Value)
	if err != nil {
		respond.Error(w, statusForAuthError(err), auth.ErrorCode(err), auth.PublicMessage(err))
		return auth.Session{}, false
	}
	return session, true
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cookieSecure,
		Expires:  expiresAt,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.cookieSecure,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func statusForAuthError(err error) int {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials),
		errors.Is(err, auth.ErrInvalidSession),
		errors.Is(err, auth.ErrUnauthenticated),
		errors.Is(err, auth.ErrSessionTokenInvalid):
		return http.StatusUnauthorized
	case errors.Is(err, auth.ErrEmailAlreadyExists):
		return http.StatusConflict
	case errors.Is(err, auth.ErrInvalidInvite),
		errors.Is(err, auth.ErrPasswordTooShort),
		errors.Is(err, auth.ErrEmailInvalid):
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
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
