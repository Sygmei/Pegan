package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/Sygmei/Pegan/internal/store"
)

const maxClipboardBytes int64 = 10 * 1024 * 1024

type Config struct {
	AdminToken    string
	TokenPepper   []byte
	GenerateToken func() (string, error)
}

type Handler struct {
	store         store.ClipboardStore
	adminToken    string
	pepper        []byte
	generateToken func() (string, error)
}

func New(clipboardStore store.ClipboardStore, config Config) http.Handler {
	handler := &Handler{
		store:         clipboardStore,
		adminToken:    config.AdminToken,
		pepper:        append([]byte(nil), config.TokenPepper...),
		generateToken: config.GenerateToken,
	}
	return http.HandlerFunc(handler.ServeHTTP)
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")

	switch r.URL.Path {
	case "/healthz":
		h.handleHealth(w, r)
	case "/readyz":
		h.handleReady(w, r)
	case "/admin/users":
		h.handleAdminUsers(w, r)
	case "/copy":
		h.handleCopy(w, r)
	case "/paste":
		h.handlePaste(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !bearerMatches(r, h.adminToken) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if h.generateToken == nil {
		http.Error(w, "service unavailable", http.StatusInternalServerError)
		return
	}

	token, err := h.generateToken()
	if err != nil {
		slog.Error("generate user token failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if err := h.store.CreateUser(r.Context(), tokenHash(h.pepper, token)); err != nil {
		slog.Error("create user failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, struct {
		Token string `json:"token"`
	}{Token: token})
}

func (h *Handler) handleCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	token, ok := h.userToken(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	reader := http.MaxBytesReader(w, r.Body, maxClipboardBytes+1)
	content, err := io.ReadAll(reader)
	if err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			http.Error(w, "clipboard content exceeds 10 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "could not read request body", http.StatusBadRequest)
		return
	}
	if int64(len(content)) > maxClipboardBytes {
		http.Error(w, "clipboard content exceeds 10 MiB", http.StatusRequestEntityTooLarge)
		return
	}

	updated, err := h.store.SetContent(r.Context(), tokenHash(h.pepper, token), string(content))
	if err != nil {
		slog.Error("copy failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !updated {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handlePaste(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	token, ok := h.userToken(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	content, exists, err := h.store.GetContent(r.Context(), tokenHash(h.pepper, token))
	if err != nil {
		slog.Error("paste failed", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !exists {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if content == "" {
		http.Error(w, "clipboard is empty", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, content)
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ok\n")
}

func (h *Handler) handleReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if err := h.store.Ping(r.Context()); err != nil {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, "ready\n")
}

func (h *Handler) userToken(r *http.Request) (string, bool) {
	token, ok := bearerToken(r)
	return token, ok && len(token) >= 32 && len(token) <= 256
}

func bearerToken(r *http.Request) (string, bool) {
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(value) <= len("Bearer ") || !strings.EqualFold(value[:len("Bearer ")], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(value[len("Bearer "):])
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}

func bearerMatches(r *http.Request, expected string) bool {
	got, ok := bearerToken(r)
	if !ok || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func tokenHash(pepper []byte, token string) []byte {
	mac := hmac.New(sha256.New, pepper)
	_, _ = mac.Write([]byte(token))
	return mac.Sum(nil)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}
