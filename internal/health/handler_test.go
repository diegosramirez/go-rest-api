package health

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/qiangxue/go-rest-api/internal/test"
	"github.com/qiangxue/go-rest-api/pkg/log"
)

func TestGetHealth(t *testing.T) {
	logger, _ := log.NewForTest()
	router := test.MockRouter(logger)

	// Initialize health service
	service := NewService("1.0.0")

	// Register handlers
	rg := router.Group("/v1")
	RegisterHandlers(rg, service, logger)

	// Test healthy status
	test.Endpoint(t, router, test.APITestCase{
		Name:         "healthy status",
		Method:       "GET",
		URL:          "/v1/health",
		Body:         "",
		Header:       nil,
		WantStatus:   http.StatusOK,
		WantResponse: "", // We'll check the JSON structure separately
	})

	// Test degraded status
	service.SetStatus(StatusDegraded)
	test.Endpoint(t, router, test.APITestCase{
		Name:         "degraded status",
		Method:       "GET",
		URL:          "/v1/health",
		Body:         "",
		Header:       nil,
		WantStatus:   http.StatusServiceUnavailable,
		WantResponse: "", // We'll check the JSON structure separately
	})
}

func TestHealthResponse(t *testing.T) {
	service := NewService("1.0.0")

	// Wait a small amount to ensure uptime is > 0
	time.Sleep(10 * time.Millisecond)

	health := service.GetHealth()

	// Test basic fields
	if health.Status != StatusOK {
		t.Errorf("Expected status %s, got %s", StatusOK, health.Status)
	}

	if health.UptimeSeconds < 0 {
		t.Errorf("Expected positive uptime, got %d", health.UptimeSeconds)
	}

	if health.Version != "1.0.0" {
		t.Errorf("Expected version 1.0.0, got %s", health.Version)
	}

	// Test timestamp format (should be valid RFC3339)
	_, err := time.Parse(time.RFC3339, health.Timestamp)
	if err != nil {
		t.Errorf("Invalid timestamp format: %v", err)
	}

	// Test JSON marshaling
	_, err = json.Marshal(health)
	if err != nil {
		t.Errorf("Failed to marshal health response to JSON: %v", err)
	}
}

func TestHealthCaching(t *testing.T) {
	service := NewService("1.0.0")

	// Get first response
	first := service.GetHealth()

	// Get second response immediately (should be cached)
	second := service.GetHealth()

	if first.Timestamp != second.Timestamp {
		t.Error("Expected cached response to have same timestamp")
	}

	if first.UptimeSeconds != second.UptimeSeconds {
		t.Error("Expected cached response to have same uptime")
	}
}

func TestStatusChanges(t *testing.T) {
	service := NewService("1.0.0")

	// Initially healthy
	if !service.IsHealthy() {
		t.Error("Expected service to be initially healthy")
	}

	// Set to degraded
	service.SetStatus(StatusDegraded)
	if service.IsHealthy() {
		t.Error("Expected service to be unhealthy after setting degraded status")
	}

	health := service.GetHealth()
	if health.Status != StatusDegraded {
		t.Errorf("Expected degraded status, got %s", health.Status)
	}

	// Set back to healthy
	service.SetStatus(StatusOK)
	if !service.IsHealthy() {
		t.Error("Expected service to be healthy after setting OK status")
	}
}