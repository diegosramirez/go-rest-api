package healthcheck

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/qiangxue/go-rest-api/internal/test"
	"github.com/qiangxue/go-rest-api/pkg/log"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthEndpoint(t *testing.T) {
	logger, _ := log.NewForTest()
	router := test.MockRouter(logger)

	startupTime := time.Now().UTC().Add(-5 * time.Second) // 5 seconds ago
	RegisterHandlers(router, "1.0.0", startupTime)

	// Test healthy service response
	req, _ := http.NewRequest("GET", "/v1/health", nil)
	res := httptest.NewRecorder()
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	router.ServeHTTP(res, req)

	assert.Equal(t, http.StatusOK, res.Code)

	var response HealthResponse
	err := json.Unmarshal(res.Body.Bytes(), &response)
	require.NoError(t, err)

	assert.Equal(t, "ok", response.Status)
	assert.InDelta(t, 5, response.UptimeSeconds, 1.0)

	// Verify timestamp format (ISO 8601 UTC)
	_, err = time.Parse(time.RFC3339, response.Timestamp)
	require.NoError(t, err, "timestamp should be in valid ISO 8601 format")
}

func TestHealthResponseFormat(t *testing.T) {
	logger, _ := log.NewForTest()
	router := test.MockRouter(logger)

	startupTime := time.Now().UTC().Add(-10 * time.Second) // 10 seconds ago
	RegisterHandlers(router, "1.0.0", startupTime)

	// Make request and verify JSON structure
	req, _ := http.NewRequest("GET", "/v1/health", nil)
	res := httptest.NewRecorder()
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	router.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)

	var response HealthResponse
	err := json.Unmarshal(res.Body.Bytes(), &response)
	require.NoError(t, err)

	// Verify status field
	assert.Equal(t, "ok", response.Status)

	// Verify uptime accuracy (within 1 second tolerance as required)
	expectedUptime := int64(time.Since(startupTime).Seconds())
	assert.InDelta(t, expectedUptime, response.UptimeSeconds, 1.0,
		"uptime should be within 1 second of actual uptime")

	// Verify timestamp format (ISO 8601 UTC)
	parsedTime, err := time.Parse(time.RFC3339, response.Timestamp)
	require.NoError(t, err, "timestamp should be in valid ISO 8601 format")

	// Timestamp should be very recent (within a few seconds of now)
	assert.WithinDuration(t, time.Now().UTC(), parsedTime, 5*time.Second,
		"timestamp should be recent")
}

func TestUptimeAccuracy(t *testing.T) {
	// Test different startup times
	testCases := []struct {
		name           string
		startupOffset  time.Duration
		expectedUptime int64
	}{
		{"1 second ago", -1 * time.Second, 1},
		{"30 seconds ago", -30 * time.Second, 30},
		{"1 minute ago", -60 * time.Second, 60},
		{"5 minutes ago", -5 * time.Minute, 300},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			logger, _ := log.NewForTest()
			router := test.MockRouter(logger) // Create fresh router for each test case

			startupTime := time.Now().UTC().Add(tc.startupOffset)
			RegisterHandlers(router, "1.0.0", startupTime)

			req, _ := http.NewRequest("GET", "/v1/health", nil)
			res := httptest.NewRecorder()
			if req.Header.Get("Content-Type") == "" {
				req.Header.Set("Content-Type", "application/json")
			}
			router.ServeHTTP(res, req)

			var response HealthResponse
			err := json.Unmarshal(res.Body.Bytes(), &response)
			require.NoError(t, err)

			assert.InDelta(t, tc.expectedUptime, response.UptimeSeconds, 1.0,
				"uptime should match expected value within 1 second tolerance")
		})
	}
}

func TestConcurrentAccess(t *testing.T) {
	logger, _ := log.NewForTest()
	router := test.MockRouter(logger)

	startupTime := time.Now().UTC().Add(-30 * time.Second)
	RegisterHandlers(router, "1.0.0", startupTime)

	const numGoroutines = 50
	const requestsPerGoroutine = 10

	var wg sync.WaitGroup
	var mutex sync.Mutex
	responses := make([]*HealthResponse, 0, numGoroutines*requestsPerGoroutine)
	errors := make([]error, 0)

	// Launch concurrent requests
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for j := 0; j < requestsPerGoroutine; j++ {
				req, _ := http.NewRequest("GET", "/v1/health", nil)
				res := httptest.NewRecorder()
				if req.Header.Get("Content-Type") == "" {
					req.Header.Set("Content-Type", "application/json")
				}
				router.ServeHTTP(res, req)

				if res.Code != http.StatusOK {
					mutex.Lock()
					errors = append(errors, fmt.Errorf("unexpected status code: %d", res.Code))
					mutex.Unlock()
					continue
				}

				var response HealthResponse
				if err := json.Unmarshal(res.Body.Bytes(), &response); err != nil {
					mutex.Lock()
					errors = append(errors, err)
					mutex.Unlock()
					continue
				}

				mutex.Lock()
				responses = append(responses, &response)
				mutex.Unlock()
			}
		}()
	}

	wg.Wait()

	// Verify no errors occurred
	require.Empty(t, errors, "no errors should occur during concurrent access")

	// Verify all responses are consistent
	require.Len(t, responses, numGoroutines*requestsPerGoroutine,
		"should receive all expected responses")

	firstResponse := responses[0]
	for i, response := range responses {
		assert.Equal(t, firstResponse.Status, response.Status,
			"status should be consistent across all responses (response %d)", i)

		// Uptime should be similar (within a few seconds due to request timing)
		assert.InDelta(t, firstResponse.UptimeSeconds, response.UptimeSeconds, 5.0,
			"uptime should be similar across concurrent requests (response %d)", i)
	}
}

func TestUTCTimestamps(t *testing.T) {
	logger, _ := log.NewForTest()
	router := test.MockRouter(logger)

	startupTime := time.Now().UTC()
	RegisterHandlers(router, "1.0.0", startupTime)

	req, _ := http.NewRequest("GET", "/v1/health", nil)
	res := httptest.NewRecorder()
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	router.ServeHTTP(res, req)

	var response HealthResponse
	err := json.Unmarshal(res.Body.Bytes(), &response)
	require.NoError(t, err)

	// Parse timestamp and verify it's UTC
	parsedTime, err := time.Parse(time.RFC3339, response.Timestamp)
	require.NoError(t, err)

	// Verify timezone is UTC
	assert.Equal(t, time.UTC, parsedTime.Location(),
		"timestamp should be in UTC timezone")

	// Verify timestamp ends with Z (UTC indicator)
	assert.True(t, response.Timestamp[len(response.Timestamp)-1:] == "Z",
		"timestamp should end with 'Z' indicating UTC")
}

func TestThreadSafety(t *testing.T) {
	logger, _ := log.NewForTest()
	router := test.MockRouter(logger)

	startupTime := time.Now().UTC()
	RegisterHandlers(router, "1.0.0", startupTime)

	// Test rapid concurrent access to ensure no race conditions
	const concurrency = 100

	var wg sync.WaitGroup
	errorChan := make(chan error, concurrency)

	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			req, _ := http.NewRequest("GET", "/v1/health", nil)
			res := httptest.NewRecorder()
			if req.Header.Get("Content-Type") == "" {
				req.Header.Set("Content-Type", "application/json")
			}
			router.ServeHTTP(res, req)

			if res.Code != http.StatusOK {
				errorChan <- fmt.Errorf("unexpected status code: %d", res.Code)
				return
			}

			var response HealthResponse
			if err := json.Unmarshal(res.Body.Bytes(), &response); err != nil {
				errorChan <- err
				return
			}

			// Validate response structure
			if response.Status == "" || response.UptimeSeconds < 0 || response.Timestamp == "" {
				errorChan <- fmt.Errorf("invalid response structure")
				return
			}
		}()
	}

	wg.Wait()
	close(errorChan)

	// Check for any errors
	var errors []error
	for err := range errorChan {
		errors = append(errors, err)
	}

	assert.Empty(t, errors, "no race conditions or data corruption should occur")
}

func TestLegacyEndpoint(t *testing.T) {
	// Test backward compatibility with the old endpoint
	logger, _ := log.NewForTest()
	router := test.MockRouter(logger)

	startupTime := time.Now().UTC()
	RegisterHandlers(router, "1.0.0", startupTime)

	test.Endpoint(t, router, test.APITestCase{
		Name:         "legacy healthcheck",
		Method:       "GET",
		URL:          "/healthcheck",
		Body:         "",
		Header:       nil,
		WantStatus:   http.StatusOK,
		WantResponse: `"OK 1.0.0"`,
	})
}
