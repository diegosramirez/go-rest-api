package healthcheck

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewHealthResponse(t *testing.T) {
	tests := []struct {
		name           string
		status         HealthStatus
		startupTime    time.Time
		expectedStatus string
	}{
		{
			name:           "healthy status",
			status:         StatusOK,
			startupTime:    time.Now().UTC().Add(-5 * time.Second),
			expectedStatus: "ok",
		},
		{
			name:           "degraded status",
			status:         StatusDegraded,
			startupTime:    time.Now().UTC().Add(-10 * time.Second),
			expectedStatus: "degraded",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := NewHealthResponse(tt.status, tt.startupTime)

			require.NotNil(t, response)
			assert.Equal(t, tt.expectedStatus, response.Status)

			// Verify uptime calculation accuracy (within 1 second tolerance)
			expectedUptime := int64(time.Since(tt.startupTime).Seconds())
			assert.InDelta(t, expectedUptime, response.UptimeSeconds, 1.0,
				"uptime should be within 1 second of expected value")

			// Verify timestamp format (ISO 8601 UTC)
			parsedTime, err := time.Parse(time.RFC3339, response.Timestamp)
			require.NoError(t, err, "timestamp should be in valid ISO 8601 format")

			// Verify timestamp is UTC
			assert.Equal(t, time.UTC, parsedTime.Location(), "timestamp should be UTC")

			// Verify timestamp ends with Z (UTC indicator)
			assert.True(t, response.Timestamp[len(response.Timestamp)-1:] == "Z",
				"timestamp should end with 'Z' indicating UTC")

			// Verify timestamp is recent (within 2 seconds)
			assert.WithinDuration(t, time.Now().UTC(), parsedTime, 2*time.Second,
				"timestamp should be very recent")
		})
	}
}

func TestNewHealthResponseUptimeEdgeCases(t *testing.T) {
	tests := []struct {
		name        string
		startupTime time.Time
		description string
	}{
		{
			name:        "zero uptime",
			startupTime: time.Now().UTC(),
			description: "service just started",
		},
		{
			name:        "one second uptime",
			startupTime: time.Now().UTC().Add(-1 * time.Second),
			description: "service running for one second",
		},
		{
			name:        "one minute uptime",
			startupTime: time.Now().UTC().Add(-1 * time.Minute),
			description: "service running for one minute",
		},
		{
			name:        "one hour uptime",
			startupTime: time.Now().UTC().Add(-1 * time.Hour),
			description: "service running for one hour",
		},
		{
			name:        "one day uptime",
			startupTime: time.Now().UTC().Add(-24 * time.Hour),
			description: "service running for one day",
		},
		{
			name:        "large uptime",
			startupTime: time.Now().UTC().Add(-365 * 24 * time.Hour), // 1 year
			description: "service running for one year",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := NewHealthResponse(StatusOK, tt.startupTime)

			expectedUptime := int64(time.Since(tt.startupTime).Seconds())
			assert.InDelta(t, expectedUptime, response.UptimeSeconds, 1.0,
				"uptime should be accurate for %s", tt.description)

			// Uptime should never be negative
			assert.GreaterOrEqual(t, response.UptimeSeconds, int64(0),
				"uptime should never be negative")
		})
	}
}

func TestNewHealthResponseTimestampAccuracy(t *testing.T) {
	startupTime := time.Now().UTC().Add(-30 * time.Second)

	response := NewHealthResponse(StatusOK, startupTime)

	// Parse the response timestamp
	responseTime, err := time.Parse(time.RFC3339, response.Timestamp)
	require.NoError(t, err)

	// Timestamp should be recent (within 2 seconds of now)
	now := time.Now().UTC()
	assert.WithinDuration(t, now, responseTime, 2*time.Second,
		"response timestamp should be very recent")
}

func TestNewHealthResponseConcurrentAccess(t *testing.T) {
	// Test that NewHealthResponse works correctly under concurrent access
	const numGoroutines = 100
	startupTime := time.Now().UTC().Add(-1 * time.Minute)

	responseChan := make(chan *HealthResponse, numGoroutines)

	// Launch concurrent requests
	for i := 0; i < numGoroutines; i++ {
		go func() {
			response := NewHealthResponse(StatusOK, startupTime)
			responseChan <- response
		}()
	}

	// Collect responses
	responses := make([]*HealthResponse, 0, numGoroutines)
	for i := 0; i < numGoroutines; i++ {
		responses = append(responses, <-responseChan)
	}

	// Verify all responses are valid
	for i, response := range responses {
		assert.Equal(t, "ok", response.Status, "status should be consistent (response %d)", i)
		assert.Greater(t, response.UptimeSeconds, int64(0), "uptime should be positive (response %d)", i)
		assert.NotEmpty(t, response.Timestamp, "timestamp should not be empty (response %d)", i)

		// Verify timestamp format
		_, err := time.Parse(time.RFC3339, response.Timestamp)
		assert.NoError(t, err, "timestamp should be valid RFC3339 format (response %d)", i)
	}

	// All responses should have similar uptime (within a few seconds due to timing)
	firstResponse := responses[0]
	for i, response := range responses[1:] {
		assert.InDelta(t, firstResponse.UptimeSeconds, response.UptimeSeconds, 2.0,
			"uptime should be similar across concurrent calls (response %d)", i+1)
	}
}

func TestHealthStatusConstants(t *testing.T) {
	// Test that the constants are properly defined
	assert.Equal(t, HealthStatus("ok"), StatusOK)
	assert.Equal(t, HealthStatus("degraded"), StatusDegraded)

	// Test string conversion
	assert.Equal(t, "ok", string(StatusOK))
	assert.Equal(t, "degraded", string(StatusDegraded))
}

func TestHealthResponseStructure(t *testing.T) {
	// Test that the struct has the required fields and JSON tags
	response := &HealthResponse{
		Status:        "ok",
		UptimeSeconds: 123,
		Timestamp:     "2023-01-01T00:00:00Z",
	}

	assert.Equal(t, "ok", response.Status)
	assert.Equal(t, int64(123), response.UptimeSeconds)
	assert.Equal(t, "2023-01-01T00:00:00Z", response.Timestamp)
}

func TestNewHealthResponseWithPastStartupTime(t *testing.T) {
	// Test with a startup time in the past to ensure uptime calculation
	pastTime := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)

	response := NewHealthResponse(StatusOK, pastTime)

	// Uptime should be a reasonable value (years)
	assert.Greater(t, response.UptimeSeconds, int64(365*24*3600), // More than a year
		"uptime should reflect the time since the past startup date")

	// Timestamp should be current time, not the startup time
	parsedTime, err := time.Parse(time.RFC3339, response.Timestamp)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().UTC(), parsedTime, 2*time.Second,
		"timestamp should be current time, not startup time")
}

func TestNewHealthResponseTimestampPrecision(t *testing.T) {
	// Test that timestamp includes proper precision (seconds level)
	startupTime := time.Now().UTC().Add(-5 * time.Second)

	response := NewHealthResponse(StatusOK, startupTime)

	// Verify timestamp format matches RFC3339 which includes seconds
	assert.Regexp(t, `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`, response.Timestamp,
		"timestamp should match RFC3339 format with second precision")
}
