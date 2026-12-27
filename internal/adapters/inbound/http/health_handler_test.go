package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/seplatform/backend/internal/adapters/inbound/http"
	"github.com/seplatform/backend/internal/adapters/outbound/logging"
	"github.com/seplatform/backend/internal/config"
	"github.com/seplatform/backend/internal/ports/inbound"
	healthusecase "github.com/seplatform/backend/internal/usecases/health"
)

type fakePinger struct {
	err   error
	calls int
}

func (p *fakePinger) Ping(context.Context) error {
	p.calls++
	return p.err
}

type fakeReadiness struct {
	err error
}

func (f fakeReadiness) Check(context.Context) error { return f.err }

func testLogger() *logging.SlogLogger {
	return logging.New(logging.Options{
		Level:       slog.LevelError,
		JSON:        false,
		ServiceName: "test-service",
		Version:     "test",
	})
}

func testConfig(env config.Environment) config.Config {
	return config.Config{
		Env:         env,
		ServiceName: "test-service",
		Version:     "test",
		HTTP: config.HTTP{
			Host:      "127.0.0.1",
			Port:      "0",
			BodyLimit: 1 << 20,
		},
		Log: config.Log{Level: slog.LevelError},
	}
}

func testHealthCheck() inbound.HealthCheck {
	clock := time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)
	startedAt := clock.Add(-2 * time.Hour)

	return healthusecase.NewServiceHealth("test-service", "test", startedAt, func() time.Time {
		return clock
	}, testLogger())
}

func testServer(t *testing.T) *http.Server {
	t.Helper()

	return testServerWithReadiness(t, fakeReadiness{})
}

func testServerWithReadiness(t *testing.T, readiness inbound.ReadinessChecker) *http.Server {
	t.Helper()

	server, err := http.NewServer(testConfig(config.Test), http.Dependencies{
		Health:        testHealthCheck(),
		Readiness:     readiness,
		PublicCourses: newTestPublicHandler(t, newFakePublicCoursePorts()),
		Authenticator: newFakeAuthenticator(),
		Courses:       newTestCourseHandler(t, newFakeCoursePorts()),
		PublicLessons: newTestPublicLessonHandler(t),
		Lessons:       newTestLessonHandler(t),
		Sources:       newTestSourceHandler(t),
		Extractions:   newTestExtractionHandler(t),
		Analyses:      newTestAnalysisHandler(t),
		Logger:        testLogger(),
	})
	if err != nil {
		t.Fatalf("build server: %v", err)
	}
	return server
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

func TestReadyEndpoint(t *testing.T) {
	server := testServerWithReadiness(t, healthusecase.NewServiceReadiness(&fakePinger{}))

	req := httptest.NewRequest(nethttp.MethodGet, "/ready", nil)
	resp, err := server.App().Test(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != nethttp.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, nethttp.StatusOK)
	}

	var body struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Data.Status != "ready" {
		t.Fatalf("status = %q, want ready", body.Data.Status)
	}
}

func TestReadyEndpointReportsUnavailable(t *testing.T) {
	server := testServerWithReadiness(t, fakeReadiness{err: errors.New("database is down")})

	req := httptest.NewRequest(nethttp.MethodGet, "/ready", nil)
	resp, err := server.App().Test(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != nethttp.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", resp.StatusCode, nethttp.StatusServiceUnavailable)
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
	if body.Error.Code != "not_ready" {
		t.Fatalf("error code = %q, want not_ready", body.Error.Code)
	}
	if body.Error.Message == "" {
		t.Fatal("error message is empty")
	}
}

func TestReadyEndpointWithFailingPinger(t *testing.T) {
	server := testServerWithReadiness(t, healthusecase.NewServiceReadiness(&fakePinger{err: errors.New("ping failed")}))

	req := httptest.NewRequest(nethttp.MethodGet, "/ready", nil)
	resp, err := server.App().Test(req)
	if err != nil {
		t.Fatalf("send request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != nethttp.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", resp.StatusCode, nethttp.StatusServiceUnavailable)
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
