package hfhub

import (
	"fmt"
	"os"
)

// Auth holds the authentication information.
type Auth struct {
	token string
}

// NewAuthFromEnv returns a new Auth instance from HF_TOKEN, or nil if unset.
// Nil means anonymous access — the client will retry with a token only on 401/403.
func NewAuthFromEnv() *Auth {
	token := os.Getenv("HF_TOKEN")
	if token == "" {
		return nil
	}
	return &Auth{token: token}
}

// EnsureAuth will attempt to load the token from the environment if it is not already loaded.
// Returns an error if the token is not present — it is called only when it is really needed.
func EnsureAuth() (*Auth, error) {
	token := os.Getenv("HF_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("authentication required but HF_TOKEN is not set or empty")
	}
	return &Auth{token: token}, nil
}

// Header returns the Authorization header value, or empty string for anonymous.
func (a *Auth) Header() string {
	if a == nil || a.token == "" {
		return ""
	}
	return "Bearer " + a.token
}
