package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeStore struct {
	mu      sync.Mutex
	users   map[string]string
	pingErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{users: make(map[string]string)}
}

func (s *fakeStore) CreateUser(_ context.Context, hash []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := string(hash)
	if _, exists := s.users[key]; exists {
		return fmt.Errorf("duplicate")
	}
	s.users[key] = ""
	return nil
}

func (s *fakeStore) SetContent(_ context.Context, hash []byte, content string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := string(hash)
	if _, exists := s.users[key]; !exists {
		return false, nil
	}
	s.users[key] = content
	return true, nil
}

func (s *fakeStore) GetContent(_ context.Context, hash []byte) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, exists := s.users[string(hash)]
	return content, exists, nil
}

func (s *fakeStore) Ping(context.Context) error { return s.pingErr }

func testHandler(s *fakeStore) http.Handler {
	return New(s, Config{
		AdminToken:  "admin-token-that-is-long-enough-for-tests",
		TokenPepper: []byte("test-pepper"),
		GenerateToken: func() (string, error) {
			return "user-token-that-is-long-enough-for-tests", nil
		},
	})
}

func request(t *testing.T, handler http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func TestCopyAndPasteAndOverwrite(t *testing.T) {
	store := newFakeStore()
	handler := testHandler(store)
	admin := "admin-token-that-is-long-enough-for-tests"
	user := "user-token-that-is-long-enough-for-tests"

	created := request(t, handler, http.MethodPost, "/admin/users", admin, "")
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), user) {
		t.Fatalf("create user: got %d %q", created.Code, created.Body.String())
	}
	if response := request(t, handler, http.MethodPost, "/copy", user, "first"); response.Code != http.StatusNoContent {
		t.Fatalf("copy: got %d", response.Code)
	}
	if response := request(t, handler, http.MethodGet, "/paste", user, ""); response.Code != http.StatusOK || response.Body.String() != "first" {
		t.Fatalf("paste first: got %d %q", response.Code, response.Body.String())
	}
	if response := request(t, handler, http.MethodPost, "/copy", user, "second"); response.Code != http.StatusNoContent {
		t.Fatalf("overwrite: got %d", response.Code)
	}
	if response := request(t, handler, http.MethodGet, "/paste", user, ""); response.Body.String() != "second" {
		t.Fatalf("paste second: got %q", response.Body.String())
	}
}

func TestAuthenticationAndLimit(t *testing.T) {
	store := newFakeStore()
	handler := testHandler(store)
	if response := request(t, handler, http.MethodPost, "/admin/users", "wrong", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("admin auth: got %d", response.Code)
	}
	if response := request(t, handler, http.MethodGet, "/paste", "unknown-token-that-is-long-enough", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("user auth: got %d", response.Code)
	}
	admin := "admin-token-that-is-long-enough-for-tests"
	user := "user-token-that-is-long-enough-for-tests"
	_ = request(t, handler, http.MethodPost, "/admin/users", admin, "")
	tooLarge := strings.Repeat("x", int(maxClipboardBytes)+1)
	if response := request(t, handler, http.MethodPost, "/copy", user, tooLarge); response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("body limit: got %d", response.Code)
	}
}

func TestEmptyClipboard(t *testing.T) {
	store := newFakeStore()
	handler := testHandler(store)
	admin := "admin-token-that-is-long-enough-for-tests"
	user := "user-token-that-is-long-enough-for-tests"
	_ = request(t, handler, http.MethodPost, "/admin/users", admin, "")
	if response := request(t, handler, http.MethodGet, "/paste", user, ""); response.Code != http.StatusNotFound {
		t.Fatalf("empty paste: got %d", response.Code)
	}
}
