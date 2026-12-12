package http_test

import (
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/adapters/outbound/logging"
	"github.com/seplatform/backend/internal/config"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
)

func testServer(t *testing.T) *http.Server {
	t.Helper()

	logger := logging.New(logging.Options{
		Level:       slog.LevelError,
		JSON:        false,
		ServiceName: "test-service",
		Version:     "test",
	})

	clock := time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)
	startedAt := clock.Add(-2 * time.Hour)

	healthCheck := healthusecase.NewServiceHealth("test-service", "test", startedAt, func() time.Time {
		return clock
	}, logger)

	cfg := config.Config{
		Env:         config.Test,
		ServiceName: "test-service",
		Version:     "test",
		HTTP: config.HTTP{
			Host:      "127.0.0.1",
			Port:      "0",
			BodyLimit: 1 << 20,
		},
		Log: config.Log{Level: slog.LevelError},
	}

	return http.NewServer(cfg, healthCheck, logger)
}

type healthEnvelope struct {
	Data struct {
		Status        string  `json:"status"`
		Service       string  `json:"service"`
		Version       string  `json:"version"`
		UptimeSeconds float64 `json:"uptime_seconds"`
	} `json:"data"`
}

func TestHealthCheckEndpoint(t *testing.T) {
	server := testServer(t)

	req := httptest.NewRequest(nethttp.MethodGet, "/health", nil)
	resp, err := server.App().Test(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != nethttp.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, nethttp.StatusOK)
	}
	if contentType := resp.Header.Get("Content-Type"); !strings.Contains(contentType, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", contentType)
	}
	if requestID := resp.Header.Get("X-Request-Id"); requestID == "" {
		t.Fatal("X-Request-Id header is empty")
	}

	var body healthEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if body.Data.Status != "up" {
		t.Errorf("status = %q, want %q", body.Data.Status, "up")
	}
	if body.Data.Service != "test-service" {
		t.Errorf("service = %q, want %q", body.Data.Service, "test-service")
	}
	if body.Data.Version != "test" {
		t.Errorf("version = %q, want %q", body.Data.Version, "test")
	}
	if body.Data.UptimeSeconds != 7200 {
		t.Errorf("uptime_seconds = %v, want 7200", body.Data.UptimeSeconds)
	}
}

func TestNotFoundUsesErrorEnvelope(t *testing.T) {
	server := testServer(t)

	req := httptest.NewRequest(nethttp.MethodGet, "/missing", nil)
	resp, err := server.App().Test(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != nethttp.StatusNotFound {
		t.Fatalf("status = %d, want %d", resp.StatusCode, nethttp.StatusNotFound)
	}

	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Error.Code != "not_found" {
		t.Errorf("error code = %q, want %q", body.Error.Code, "not_found")
	}
	if body.Error.Message == "" {
		t.Error("error message is empty")
	}
}
