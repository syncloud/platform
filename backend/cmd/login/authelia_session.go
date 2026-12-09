package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
)

type AutheliaSession struct {
	client *http.Client
}

func NewAutheliaSession(socketPath string) *AutheliaSession {
	return &AutheliaSession{
		client: &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
				},
			},
		},
	}
}

func (a *AutheliaSession) User(r *http.Request) (string, int, error) {
	req, err := http.NewRequest(http.MethodGet, "http://authelia/api/state", nil)
	if err != nil {
		return "", 0, fmt.Errorf("build state request: %w", err)
	}
	req.Host = r.Host
	req.Header.Set("Cookie", r.Header.Get("Cookie"))

	resp, err := a.client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("authelia state request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("authelia state status %d", resp.StatusCode)
	}

	var state AutheliaState
	if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
		return "", 0, fmt.Errorf("decode authelia state: %w", err)
	}
	if state.Data.Username == "" || state.Data.AuthenticationLevel < 1 {
		return "", 0, fmt.Errorf("session is not authenticated")
	}
	return state.Data.Username, state.Data.AuthenticationLevel, nil
}
