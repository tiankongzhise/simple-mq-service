package public

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadJSONRejectsUnknownFields(t *testing.T) {
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"orders","extra":true}`))
	var body struct {
		Name string `json:"name"`
	}

	if err := ReadJSON(req, &body); err == nil {
		t.Fatal("expected unknown field error")
	}
}
