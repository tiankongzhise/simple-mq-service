package auth

import "testing"

func TestSessionTokenRoundTripAndTamperDetection(t *testing.T) {
	service := NewService(nil, "invite", "abcdefghijklmnopqrstuvwxyz123456")
	token := service.SignSessionID("session-id")

	sessionID, err := service.VerifySessionToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if sessionID != "session-id" {
		t.Fatalf("expected session-id, got %s", sessionID)
	}

	if _, err := service.VerifySessionToken(token + "x"); err == nil {
		t.Fatal("expected tampered token to fail")
	}
}
