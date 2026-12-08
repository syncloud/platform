package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"path"

	"github.com/syncloud/platform/auth"
	"github.com/syncloud/platform/cli"
	zaplog "github.com/syncloud/platform/log"
	"go.uber.org/zap"
)

type LoginService struct {
	totp      *auth.TOTP
	passkeys  *auth.Passkeys
	elevation *auth.ElevationCode
	ldap      *auth.LdapClient
	session   *AutheliaSession
	logger    *zap.Logger
}

type Response struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Message string      `json:"message,omitempty"`
}

func (s *LoginService) authenticate(w http.ResponseWriter, r *http.Request) (string, int, bool) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return "", 0, false
	}
	username, level, err := s.session.User(r)
	if err != nil {
		s.logger.Info("rejecting unauthenticated request", zap.Error(err))
		writeError(w, "not authenticated", http.StatusUnauthorized)
		return "", 0, false
	}
	return username, level, true
}

func (s *LoginService) handleTOTPStatus(w http.ResponseWriter, r *http.Request) {
	username, _, ok := s.authenticate(w, r)
	if !ok {
		return
	}

	configured, err := s.totp.Has(username)
	if err != nil {
		s.logger.Error("TOTP status check failed", zap.Error(err))
		writeError(w, "failed to check TOTP status", http.StatusInternalServerError)
		return
	}
	writeSuccess(w, map[string]bool{"configured": configured})
}

func (s *LoginService) hasSecondFactor(username string) (bool, error) {
	totp, err := s.totp.Has(username)
	if err != nil {
		return false, err
	}
	if totp {
		return true, nil
	}
	return s.passkeys.Has(username)
}

func (s *LoginService) enrollmentAllowed(w http.ResponseWriter, username string, level int) bool {
	configured, err := s.hasSecondFactor(username)
	if err != nil {
		s.logger.Error("second factor check failed", zap.Error(err))
		writeError(w, "failed to check second factor", http.StatusInternalServerError)
		return false
	}
	if configured && level < 2 {
		writeError(w, "second factor already configured, re-authenticate", http.StatusForbidden)
		return false
	}
	return true
}

func (s *LoginService) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	username, level, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if !s.enrollmentAllowed(w, username, level) {
		return
	}

	s.logger.Info("generating TOTP", zap.String("username", username))
	uri, err := s.totp.Generate(username)
	if err != nil {
		s.logger.Error("TOTP generation failed", zap.Error(err))
		writeError(w, "failed to generate TOTP", http.StatusInternalServerError)
		return
	}
	writeSuccess(w, map[string]string{"uri": uri})
}

func (s *LoginService) handlePasskeyElevation(w http.ResponseWriter, r *http.Request) {
	username, level, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if !s.enrollmentAllowed(w, username, level) {
		return
	}

	email, err := s.ldap.Email(username)
	if err != nil {
		s.logger.Error("email lookup failed", zap.String("username", username), zap.Error(err))
		writeError(w, "failed to look up email", http.StatusInternalServerError)
		return
	}

	code, err := s.elevation.Read(email)
	if err != nil {
		s.logger.Error("elevation code read failed", zap.String("username", username), zap.Error(err))
		writeError(w, "failed to read elevation code", http.StatusInternalServerError)
		return
	}
	writeSuccess(w, ElevationCodeResponse{Code: code})
}

func writeSuccess(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(Response{Success: true, Data: data})
}

func writeError(w http.ResponseWriter, message string, status int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(Response{Success: false, Message: message})
}

func main() {
	socketPath := "/var/snap/platform/current/login.sock"
	if len(os.Args) > 1 {
		socketPath = os.Args[1]
	}

	logger := zaplog.Default()

	dataDir := "/var/snap/platform/current"
	executor := cli.New(logger)

	svc := &LoginService{
		totp:      auth.NewTOTP(executor, dataDir, logger),
		passkeys:  auth.NewPasskeys(dataDir),
		elevation: auth.NewElevationCode(path.Join(dataDir, "authelia-notification.txt")),
		ldap:      auth.NewLdapClient(),
		session:   NewAutheliaSession(path.Join(dataDir, "authelia-internal.socket")),
		logger:    logger,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/login/totp/status", svc.handleTOTPStatus)
	mux.HandleFunc("/login/totp/setup", svc.handleTOTPSetup)
	mux.HandleFunc("/login/passkey/elevation", svc.handlePasskeyElevation)

	os.Remove(socketPath)
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", socketPath, err)
	}
	defer listener.Close()

	logger.Info("login service started", zap.String("socket", socketPath))
	if err := http.Serve(listener, mux); err != nil {
		log.Fatal(err)
	}
}
