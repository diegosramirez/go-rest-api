package middleware

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	routing "github.com/go-ozzo/ozzo-routing/v2"
	"github.com/qiangxue/go-rest-api/pkg/log"
	"github.com/stretchr/testify/assert"
)

func TestLoggingMiddleware(t *testing.T) {
	t.Run("normal request processing", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)
		ctx, res := buildContext(handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)
		assert.Equal(t, 1, entries.Len())

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, "GET", requestLog.Method)
		assert.Equal(t, "/users", requestLog.Path)
		assert.Equal(t, http.StatusOK, requestLog.Status)
		assert.True(t, requestLog.DurationMS >= 0)
		assert.NotEmpty(t, requestLog.CorrelationID)
		assert.Equal(t, "go-rest-api", requestLog.ServiceName)
		assert.Nil(t, requestLog.ErrorContext)
	})

	t.Run("correlation ID from header", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		res := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "http://127.0.0.1/users", nil)
		req.Header.Set("X-Correlation-ID", "test-correlation-123")
		ctx := routing.NewContext(res, req, handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, "test-correlation-123", requestLog.CorrelationID)
	})

	t.Run("error response context", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)
		ctx, res := buildContext(handler, handlerNotFound)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusNotFound, res.Code)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, http.StatusNotFound, requestLog.Status)
		assert.NotNil(t, requestLog.ErrorContext)
		assert.Equal(t, "HTTP 404 error", *requestLog.ErrorContext)
	})

	t.Run("health check sampling", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := &LoggingConfig{
			ServiceName:         "test-service",
			HealthCheckSampling: 0.0, // No sampling
			Enabled:             true,
		}
		handler := LoggingMiddleware(logger, config)

		// Test health check endpoint
		res := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "http://127.0.0.1/healthcheck", nil)
		ctx := routing.NewContext(res, req, handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)

		// With 0% sampling, no logs should be generated for health check
		assert.Equal(t, 0, entries.Len())
	})

	t.Run("non-health check always logged", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := &LoggingConfig{
			ServiceName:         "test-service",
			HealthCheckSampling: 0.0, // Even with 0% sampling
			Enabled:             true,
		}
		handler := LoggingMiddleware(logger, config)

		ctx, res := buildContext(handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)

		// Non-health check endpoints should always be logged
		assert.Equal(t, 1, entries.Len())
	})

	t.Run("disabled middleware", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := &LoggingConfig{
			Enabled: false,
		}
		handler := LoggingMiddleware(logger, config)
		ctx, res := buildContext(handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)

		// No logs should be generated when disabled
		assert.Equal(t, 0, entries.Len())
	})

	t.Run("request with content length", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		res := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "http://127.0.0.1/users", strings.NewReader("test body"))
		req.ContentLength = 9
		ctx := routing.NewContext(res, req, handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, "POST", requestLog.Method)
		assert.Equal(t, 9, requestLog.RequestSize)
	})

	t.Run("duration measurement accuracy", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		slowHandler := func(c *routing.Context) error {
			time.Sleep(10 * time.Millisecond)
			return c.Write("test")
		}

		ctx, res := buildContext(handler, slowHandler)

		start := time.Now()
		err := ctx.Next()
		actualDuration := time.Since(start)

		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		// Duration should be close to actual (within 5ms tolerance for test environment)
		assert.True(t, requestLog.DurationMS >= 10, "Duration should be at least 10ms")
		assert.True(t, requestLog.DurationMS <= actualDuration.Milliseconds()+5, "Duration should be within 5ms of actual")
	})

	t.Run("nil config uses defaults", func(t *testing.T) {
		logger, entries := log.NewForTest()
		handler := LoggingMiddleware(logger, nil)
		ctx, res := buildContext(handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)
		assert.Equal(t, 1, entries.Len())

		// Parse the logged JSON to verify defaults
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, "go-rest-api", requestLog.ServiceName)
	})
}

func TestResponseWriter(t *testing.T) {
	t.Run("captures status code", func(t *testing.T) {
		rec := httptest.NewRecorder()
		lrw := NewLogResponseWriter(rec)

		lrw.WriteHeader(http.StatusCreated)
		assert.Equal(t, http.StatusCreated, lrw.Status)
		assert.True(t, lrw.wroteHeader)
	})

	t.Run("captures bytes written", func(t *testing.T) {
		rec := httptest.NewRecorder()
		lrw := NewLogResponseWriter(rec)

		n, err := lrw.Write([]byte("hello world"))
		assert.Nil(t, err)
		assert.Equal(t, 11, n)
		assert.Equal(t, 11, lrw.BytesWritten)
		assert.Equal(t, http.StatusOK, lrw.Status) // Auto-written
	})

	t.Run("prevents duplicate header writes", func(t *testing.T) {
		rec := httptest.NewRecorder()
		lrw := NewLogResponseWriter(rec)

		lrw.WriteHeader(http.StatusCreated)
		lrw.WriteHeader(http.StatusBadRequest) // Should be ignored

		assert.Equal(t, http.StatusCreated, lrw.Status)
	})
}

func TestShouldSample(t *testing.T) {
	tests := []struct {
		path     string
		rate     float64
		expected bool
	}{
		{"/users", 0.0, true},        // Non-health check always logged
		{"/api/users", 1.0, true},    // Non-health check always logged
		{"/healthcheck", 1.0, true},  // Health check with 100% sampling
		{"/health", 0.0, false},      // Health check with 0% sampling
		{"/ready", 0.0, false},       // Health check with 0% sampling
		{"/live", 0.0, false},        // Health check with 0% sampling
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s_rate_%.1f", tt.path, tt.rate), func(t *testing.T) {
			// For deterministic testing, we test the edge cases
			result := shouldSample(tt.path, tt.rate)
			if tt.path != "/healthcheck" && tt.path != "/health" && tt.path != "/ready" && tt.path != "/live" {
				// Non-health endpoints should always return true
				assert.True(t, result)
			} else if tt.rate == 0.0 {
				// Health endpoints with 0% rate should return false
				assert.False(t, result)
			}
			// Note: For 0 < rate < 1, the result is probabilistic and harder to test deterministically
		})
	}
}

func TestGenerateCorrelationID(t *testing.T) {
	id1 := generateCorrelationID()
	id2 := generateCorrelationID()

	// IDs should be non-empty and different
	assert.NotEmpty(t, id1)
	assert.NotEmpty(t, id2)
	assert.NotEqual(t, id1, id2)

	// Should be valid UUID format (basic check)
	assert.Len(t, id1, 36)
	assert.Contains(t, id1, "-")
}

// Helper functions for tests

func buildContext(handlers ...routing.Handler) (*routing.Context, *httptest.ResponseRecorder) {
	res := httptest.NewRecorder()
	req, _ := http.NewRequest("GET", "http://127.0.0.1/users", nil)
	return routing.NewContext(res, req, handlers...), res
}

func handlerOK(c *routing.Context) error {
	return c.Write("test")
}

func handlerNotFound(c *routing.Context) error {
	c.Response.WriteHeader(http.StatusNotFound)
	return c.Write("not found")
}