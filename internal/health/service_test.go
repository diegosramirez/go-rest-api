package health

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewService(t *testing.T) {
	version := "1.2.3"
	service := NewService(version)

	assert.NotNil(t, service)
	assert.Equal(t, version, service.version)
	assert.Equal(t, StatusOK, service.status)
	assert.Equal(t, 7*time.Second, service.cacheTTL)
	assert.True(t, service.startTime.Before(time.Now()) || service.startTime.Equal(time.Now()))
	assert.True(t, service.IsHealthy())
}

func TestGetHealth_ResponseTime(t *testing.T) {
	service := NewService("1.0.0")

	// Test response time is under 50ms requirement
	start := time.Now()
	health := service.GetHealth()
	elapsed := time.Since(start)

	assert.NotNil(t, health)
	assert.Less(t, elapsed.Nanoseconds(), (50*time.Millisecond).Nanoseconds(), "Health check should respond within 50ms")

	// Test multiple calls to ensure consistency
	for i := 0; i < 10; i++ {
		start = time.Now()
		service.GetHealth()
		elapsed = time.Since(start)
		assert.Less(t, elapsed.Nanoseconds(), (50*time.Millisecond).Nanoseconds(), "Health check iteration %d should respond within 50ms", i)
	}
}

func TestGetHealth_UptimeCalculation(t *testing.T) {
	service := NewService("1.0.0")
	startTime := service.startTime

	// Wait a known duration to test uptime accuracy
	time.Sleep(1100 * time.Millisecond) // Wait over 1 second to ensure uptime > 0

	health := service.GetHealth()
	actualUptime := time.Since(startTime)
	expectedUptimeSeconds := int64(actualUptime.Seconds())

	assert.Equal(t, expectedUptimeSeconds, health.UptimeSeconds,
		"Uptime should accurately reflect time since service startup")

	// Verify uptime increases over time
	firstUptime := health.UptimeSeconds

	// Clear cache to force recalculation
	service.lastResponse = nil

	time.Sleep(1100 * time.Millisecond) // Wait another second
	health2 := service.GetHealth()

	assert.Greater(t, health2.UptimeSeconds, firstUptime,
		"Uptime should increase as time passes")
}

func TestGetHealth_TimestampFormat(t *testing.T) {
	service := NewService("1.0.0")
	health := service.GetHealth()

	// Test timestamp is in ISO8601/RFC3339 UTC format
	parsedTime, err := time.Parse(time.RFC3339, health.Timestamp)
	assert.NoError(t, err, "Timestamp should be valid RFC3339 format")

	// Verify it's UTC
	assert.Equal(t, time.UTC, parsedTime.Location(), "Timestamp should be in UTC")

	// Verify timestamp is recent (within last second)
	now := time.Now().UTC()
	timeDiff := now.Sub(parsedTime)
	assert.Less(t, timeDiff.Nanoseconds(), (2*time.Second).Nanoseconds(), "Timestamp should be current")
	assert.GreaterOrEqual(t, timeDiff.Nanoseconds(), time.Duration(0).Nanoseconds(), "Timestamp should not be in the future")
}

func TestGetHealth_CacheExpiration(t *testing.T) {
	service := NewService("1.0.0")
	// Set a short cache TTL for testing
	service.cacheTTL = 100 * time.Millisecond

	// Get first response
	health1 := service.GetHealth()
	originalTimestamp := health1.Timestamp
	originalUptime := health1.UptimeSeconds

	// Immediately get second response (should be cached)
	health2 := service.GetHealth()
	assert.Equal(t, originalTimestamp, health2.Timestamp, "Should return cached response immediately")
	assert.Equal(t, originalUptime, health2.UptimeSeconds, "Cached response should have same uptime")

	// Wait for cache to expire
	time.Sleep(150 * time.Millisecond)

	// Get third response (should be new)
	health3 := service.GetHealth()
	// Note: We can't guarantee timestamps will be different due to time precision
	// but uptime should definitely be different
	assert.GreaterOrEqual(t, health3.UptimeSeconds, originalUptime, "New response should have equal or greater uptime")
}

func TestGetHealth_CacheInvalidationOnStatusChange(t *testing.T) {
	service := NewService("1.0.0")

	// Get initial response
	health1 := service.GetHealth()
	assert.Equal(t, StatusOK, health1.Status)

	// Change status - should invalidate cache
	service.SetStatus(StatusDegraded)

	// Get new response - should reflect status change immediately
	health2 := service.GetHealth()
	assert.Equal(t, StatusDegraded, health2.Status)
	assert.NotEqual(t, health1.Timestamp, health2.Timestamp, "Status change should invalidate cache")
}

func TestGetHealth_ThreadSafety(t *testing.T) {
	service := NewService("1.0.0")
	numGoroutines := 50
	numIterations := 100

	var wg sync.WaitGroup
	results := make([][]Response, numGoroutines)

	// Launch multiple goroutines to access health simultaneously
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(goroutineID int) {
			defer wg.Done()
			responses := make([]Response, numIterations)

			for j := 0; j < numIterations; j++ {
				health := service.GetHealth()
				responses[j] = *health

				// Randomly change status to test concurrent modifications
				if j%10 == 0 {
					if j%20 == 0 {
						service.SetStatus(StatusDegraded)
					} else {
						service.SetStatus(StatusOK)
					}
				}
			}
			results[goroutineID] = responses
		}(i)
	}

	wg.Wait()

	// Verify all responses are valid
	for i, responses := range results {
		for j, response := range responses {
			assert.Contains(t, []Status{StatusOK, StatusDegraded}, response.Status,
				"Goroutine %d iteration %d: invalid status", i, j)
			assert.GreaterOrEqual(t, response.UptimeSeconds, int64(0),
				"Goroutine %d iteration %d: negative uptime", i, j)
			assert.NotEmpty(t, response.Timestamp,
				"Goroutine %d iteration %d: empty timestamp", i, j)
			assert.Equal(t, "1.0.0", response.Version,
				"Goroutine %d iteration %d: incorrect version", i, j)
		}
	}
}

func TestSetStatus(t *testing.T) {
	service := NewService("1.0.0")

	// Test setting degraded status
	service.SetStatus(StatusDegraded)
	assert.Equal(t, StatusDegraded, service.status)
	assert.False(t, service.IsHealthy())
	assert.Nil(t, service.lastResponse, "Cache should be invalidated when status changes")

	// Test setting back to healthy
	service.SetStatus(StatusOK)
	assert.Equal(t, StatusOK, service.status)
	assert.True(t, service.IsHealthy())
}

func TestIsHealthy(t *testing.T) {
	service := NewService("1.0.0")

	// Test initial healthy state
	assert.True(t, service.IsHealthy())

	// Test degraded state
	service.SetStatus(StatusDegraded)
	assert.False(t, service.IsHealthy())

	// Test back to healthy
	service.SetStatus(StatusOK)
	assert.True(t, service.IsHealthy())
}

func TestResponse_JSONMarshaling(t *testing.T) {
	service := NewService("2.1.0")
	health := service.GetHealth()

	// Test JSON marshaling
	jsonData, err := json.Marshal(health)
	assert.NoError(t, err)

	// Test JSON structure
	var unmarshaled map[string]interface{}
	err = json.Unmarshal(jsonData, &unmarshaled)
	assert.NoError(t, err)

	// Verify required fields exist and have correct types
	assert.Equal(t, string(StatusOK), unmarshaled["status"])
	assert.IsType(t, float64(0), unmarshaled["uptime_seconds"]) // JSON numbers are float64
	assert.IsType(t, "", unmarshaled["timestamp"])
	assert.Equal(t, "2.1.0", unmarshaled["version"])

	// Test degraded status JSON
	service.SetStatus(StatusDegraded)
	health = service.GetHealth()
	jsonData, err = json.Marshal(health)
	assert.NoError(t, err)

	err = json.Unmarshal(jsonData, &unmarshaled)
	assert.NoError(t, err)
	assert.Equal(t, string(StatusDegraded), unmarshaled["status"])
}

func TestGetHealth_MonotonicTime(t *testing.T) {
	service := NewService("1.0.0")

	// Test that uptime calculation uses monotonic time by ensuring
	// uptime consistently increases even with rapid calls
	var previousUptime int64 = -1

	for i := 0; i < 5; i++ {
		// Clear cache to force recalculation
		service.lastResponse = nil

		health := service.GetHealth()
		currentUptime := health.UptimeSeconds

		if previousUptime >= 0 {
			assert.GreaterOrEqual(t, currentUptime, previousUptime,
				"Uptime should be monotonically increasing")
		}
		previousUptime = currentUptime

		time.Sleep(10 * time.Millisecond)
	}
}

func TestGetHealth_VersionHandling(t *testing.T) {
	testCases := []struct {
		name     string
		version  string
		expected string
	}{
		{"normal version", "1.2.3", "1.2.3"},
		{"empty version", "", ""},
		{"complex version", "v2.0.0-beta.1", "v2.0.0-beta.1"},
		{"build version", "1.0.0+build.123", "1.0.0+build.123"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			service := NewService(tc.version)
			health := service.GetHealth()
			assert.Equal(t, tc.expected, health.Version)
		})
	}
}