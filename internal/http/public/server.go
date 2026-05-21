package public

import (
	"errors"
	"net/http"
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
			respond.Error(w, queue.Status(err), queue.Code(err), queue.Message(err))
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

	name := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/queues/"), "/")
	if name == "" || strings.Contains(name, "/") {
		respond.Error(w, http.StatusNotFound, "not_found", "接口不存在")
		return
	}

	switch r.Method {
	case http.MethodGet:
		found, err := s.queue.GetQueue(r.Context(), session.User.TenantID, name)
		if err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.Message(err))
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
			respond.Error(w, queue.Status(err), queue.Code(err), queue.Message(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"queue": updated})
	case http.MethodDelete:
		if err := s.queue.DeleteQueue(r.Context(), session.User.TenantID, name); err != nil {
			respond.Error(w, queue.Status(err), queue.Code(err), queue.Message(err))
			return
		}
		respond.JSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		respond.Error(w, http.StatusMethodNotAllowed, "method_not_allowed", "方法不允许")
	}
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
