package requests_test

import (
	"strings"
	"testing"

	"github.com/AlexGalhardo/toolsusy/app/requests"
)

func TestLoginAndChangePasswordRejectOverlongPasswords(t *testing.T) {
	t.Parallel()

	okPass := strings.Repeat("a", 256)
	tooLong := strings.Repeat("a", 257)

	if _, err := requests.LoginSchema.Parse(map[string]any{
		"email":    "user@example.com",
		"password": okPass,
	}); err != nil {
		t.Fatalf("LoginSchema rejected 256-char password: %v", err)
	}

	if _, err := requests.LoginSchema.Parse(map[string]any{
		"email":    "user@example.com",
		"password": tooLong,
	}); err == nil {
		t.Fatal("LoginSchema accepted 257-char password")
	}

	if _, err := requests.ChangePasswordSchema.Parse(map[string]any{
		"current_password":      okPass,
		"password":              "NewStr0ng!Pass",
		"password_confirmation": "NewStr0ng!Pass",
	}); err != nil {
		t.Fatalf("ChangePasswordSchema rejected 256-char current_password: %v", err)
	}

	if _, err := requests.ChangePasswordSchema.Parse(map[string]any{
		"current_password":      tooLong,
		"password":              "NewStr0ng!Pass",
		"password_confirmation": "NewStr0ng!Pass",
	}); err == nil {
		t.Fatal("ChangePasswordSchema accepted 257-char current_password")
	}
}
