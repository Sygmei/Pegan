package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Sygmei/Pegan/internal/httpapi"
	"github.com/Sygmei/Pegan/internal/store"
)

const tokenBytes = 32

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	databaseURL := requireEnv("DATABASE_URL")
	migrationURL := strings.TrimSpace(os.Getenv("DATABASE_URL_ADMIN"))
	adminToken := requireSecretEnv("ADMIN_TOKEN", 32)
	pepperText := requireSecretEnv("TOKEN_PEPPER", 32)
	pepper, err := decodeSecret(pepperText)
	if err != nil {
		logger.Error("invalid TOKEN_PEPPER", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	db, err := store.New(ctx, databaseURL, migrationURL)
	cancel()
	if err != nil {
		logger.Error("database initialization failed", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	handler := httpapi.New(db, httpapi.Config{
		AdminToken:  adminToken,
		TokenPepper: pepper,
		GenerateToken: func() (string, error) {
			value := make([]byte, tokenBytes)
			if _, err := rand.Read(value); err != nil {
				return "", err
			}
			return base64.RawURLEncoding.EncodeToString(value), nil
		},
	})

	address := envOr("BIND_ADDRESS", ":8080")
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		<-serverCtx.Done()
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("server shutdown failed", "error", err)
		}
	}()

	logger.Info("server listening", "address", address)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func requireEnv(name string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		slog.Error("required environment variable is missing", "name", name)
		os.Exit(1)
	}
	return value
}

func requireSecretEnv(name string, minimumLength int) string {
	value := requireEnv(name)
	if len(value) < minimumLength {
		slog.Error("secret environment variable is too short", "name", name, "minimum_bytes", minimumLength)
		os.Exit(1)
	}
	return value
}

func decodeSecret(value string) ([]byte, error) {
	decoded, err := base64.RawStdEncoding.DecodeString(value)
	if err != nil {
		decoded, err = base64.StdEncoding.DecodeString(value)
	}
	if err != nil {
		return nil, err
	}
	if len(decoded) < 32 {
		return nil, strconv.ErrRange
	}
	return decoded, nil
}

func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
