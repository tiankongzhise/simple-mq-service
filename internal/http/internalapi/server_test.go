package internalapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMissingIdentityReturnsUnauthorized(t *testing.T) {
	server := NewServer(nil, nil).Routes()
	req := httptest.NewRequest(http.MethodGet, "/v1/queues", nil)
	recorder := httptest.NewRecorder()

	server.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", recorder.Code)
	}
}
