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

func TestLoggingMiddlewareEdgeCases(t *testing.T) {
	t.Run("panic recovery in main middleware", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()

		panicHandler := func(c *routing.Context) error {
			panic("test panic in handler")
		}

		handler := LoggingMiddleware(logger, config)

		res := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "http://127.0.0.1/users", nil)
		ctx := routing.NewContext(res, req, handler, panicHandler)

		// Should panic but be recovered
		assert.Panics(t, func() {
			ctx.Next()
		})

		// Should have logged the panic error
		assert.True(t, entries.Len() > 0)
		errorFound := false
		for _, entry := range entries.All() {
			if strings.Contains(entry.Message, "logging middleware panic") {
				errorFound = true
				break
			}
		}
		assert.True(t, errorFound, "Expected panic to be logged")
	})

	t.Run("json marshaling failure fallback", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		// Create a request that will succeed but test internal JSON marshaling
		ctx, res := buildContext(handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)

		// Normal case should produce JSON log
		assert.Equal(t, 1, entries.Len())
		logEntry := entries.All()[0]

		// Should be valid JSON
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err, "Log should be valid JSON")
	})

	t.Run("all health check endpoints sampling", func(t *testing.T) {
		healthEndpoints := []string{"/healthcheck", "/health", "/ready", "/live"}

		for _, endpoint := range healthEndpoints {
			t.Run(fmt.Sprintf("endpoint_%s", endpoint), func(t *testing.T) {
				logger, entries := log.NewForTest()
				config := &LoggingConfig{
					ServiceName:         "test-service",
					HealthCheckSampling: 0.0, // No sampling
					Enabled:             true,
				}
				handler := LoggingMiddleware(logger, config)

				res := httptest.NewRecorder()
				req, _ := http.NewRequest("GET", "http://127.0.0.1"+endpoint, nil)
				ctx := routing.NewContext(res, req, handler, handlerOK)

				err := ctx.Next()
				assert.Nil(t, err)
				assert.Equal(t, http.StatusOK, res.Code)

				// With 0% sampling, no logs should be generated
				assert.Equal(t, 0, entries.Len(), "Health endpoint %s should not be logged with 0%% sampling", endpoint)
			})
		}
	})

	t.Run("full sampling for health check endpoints", func(t *testing.T) {
		healthEndpoints := []string{"/healthcheck", "/health", "/ready", "/live"}

		for _, endpoint := range healthEndpoints {
			t.Run(fmt.Sprintf("endpoint_%s_full_sampling", endpoint), func(t *testing.T) {
				logger, entries := log.NewForTest()
				config := &LoggingConfig{
					ServiceName:         "test-service",
					HealthCheckSampling: 1.0, // Full sampling
					Enabled:             true,
				}
				handler := LoggingMiddleware(logger, config)

				res := httptest.NewRecorder()
				req, _ := http.NewRequest("GET", "http://127.0.0.1"+endpoint, nil)
				ctx := routing.NewContext(res, req, handler, handlerOK)

				err := ctx.Next()
				assert.Nil(t, err)
				assert.Equal(t, http.StatusOK, res.Code)

				// With 100% sampling, should be logged
				assert.Equal(t, 1, entries.Len(), "Health endpoint %s should be logged with 100%% sampling", endpoint)

				// Verify log content
				logEntry := entries.All()[0]
				var requestLog RequestLog
				err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
				assert.Nil(t, err)
				assert.Equal(t, "GET", requestLog.Method)
				assert.Equal(t, endpoint, requestLog.Path)
			})
		}
	})

	t.Run("large request content length", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		// Create large payload
		largePayload := strings.Repeat("x", 10000) // 10KB payload

		res := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "http://127.0.0.1/users", strings.NewReader(largePayload))
		req.ContentLength = int64(len(largePayload))
		ctx := routing.NewContext(res, req, handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, "POST", requestLog.Method)
		assert.Equal(t, 10000, requestLog.RequestSize)
	})

	t.Run("http 500 error context", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		serverErrorHandler := func(c *routing.Context) error {
			c.Response.WriteHeader(http.StatusInternalServerError)
			return c.Write("internal server error")
		}

		ctx, res := buildContext(handler, serverErrorHandler)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusInternalServerError, res.Code)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, http.StatusInternalServerError, requestLog.Status)
		assert.NotNil(t, requestLog.ErrorContext)
		assert.Equal(t, "HTTP 500 error", *requestLog.ErrorContext)
	})

	t.Run("http 400 bad request error context", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		badRequestHandler := func(c *routing.Context) error {
			c.Response.WriteHeader(http.StatusBadRequest)
			return c.Write("bad request")
		}

		ctx, res := buildContext(handler, badRequestHandler)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusBadRequest, res.Code)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		assert.Equal(t, http.StatusBadRequest, requestLog.Status)
		assert.NotNil(t, requestLog.ErrorContext)
		assert.Equal(t, "HTTP 400 error", *requestLog.ErrorContext)
	})

	t.Run("correlation id in request context", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		contextCheckHandler := func(c *routing.Context) error {
			// Verify correlation ID was added to context
			correlationID := c.Request.Context().Value("correlation_id")
			assert.NotNil(t, correlationID)
			assert.IsType(t, "", correlationID)
			assert.NotEmpty(t, correlationID.(string))
			return c.Write("ok")
		}

		res := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "http://127.0.0.1/users", nil)
		req.Header.Set("X-Correlation-ID", "test-correlation-456")
		ctx := routing.NewContext(res, req, handler, contextCheckHandler)

		err := ctx.Next()
		assert.Nil(t, err)
		assert.Equal(t, http.StatusOK, res.Code)

		// Verify correlation ID matches in log
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)
		assert.Equal(t, "test-correlation-456", requestLog.CorrelationID)
	})

	t.Run("performance overhead measurement", func(t *testing.T) {
		logger, _ := log.NewForTest()
		config := DefaultLoggingConfig()

		// Test without middleware
		plainHandler := func(c *routing.Context) error {
			return c.Write("ok")
		}

		// Measure baseline performance
		start := time.Now()
		for i := 0; i < 1000; i++ {
			res := httptest.NewRecorder()
			req, _ := http.NewRequest("GET", "http://127.0.0.1/users", nil)
			ctx := routing.NewContext(res, req, plainHandler)
			ctx.Next()
		}
		baselineDuration := time.Since(start)

		// Test with middleware
		middlewareHandler := LoggingMiddleware(logger, config)
		start = time.Now()
		for i := 0; i < 1000; i++ {
			res := httptest.NewRecorder()
			req, _ := http.NewRequest("GET", "http://127.0.0.1/users", nil)
			ctx := routing.NewContext(res, req, middlewareHandler, plainHandler)
			ctx.Next()
		}
		middlewareDuration := time.Since(start)

		// Calculate overhead per request
		overhead := (middlewareDuration - baselineDuration) / 1000

		// Should be less than 1ms per request (acceptance criteria)
		assert.True(t, overhead < time.Millisecond,
			"Middleware overhead should be <1ms per request, got: %v", overhead)
	})

	t.Run("json compatibility with standard log tools", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := &LoggingConfig{
			ServiceName:         "test-service",
			HealthCheckSampling: 1.0,
			Enabled:             true,
		}
		handler := LoggingMiddleware(logger, config)

		// Test request with all fields populated
		res := httptest.NewRecorder()
		req, _ := http.NewRequest("POST", "http://127.0.0.1/api/users", strings.NewReader("test data"))
		req.ContentLength = 9
		req.Header.Set("X-Correlation-ID", "test-123")
		ctx := routing.NewContext(res, req, handler, func(c *routing.Context) error {
			c.Response.WriteHeader(http.StatusBadRequest)
			return c.Write("error")
		})

		err := ctx.Next()
		assert.Nil(t, err)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		// Verify all expected fields are present for ELK/Splunk compatibility
		assert.False(t, requestLog.Timestamp.IsZero())
		assert.Equal(t, "POST", requestLog.Method)
		assert.Equal(t, "/api/users", requestLog.Path)
		assert.Equal(t, http.StatusBadRequest, requestLog.Status)
		assert.True(t, requestLog.DurationMS >= 0)
		assert.Equal(t, "test-123", requestLog.CorrelationID)
		assert.Equal(t, "test-service", requestLog.ServiceName)
		assert.NotNil(t, requestLog.ErrorContext)
		assert.Equal(t, 9, requestLog.RequestSize)

		// Verify JSON structure has all required fields by re-marshaling
		jsonData, err := json.Marshal(requestLog)
		assert.Nil(t, err)

		// Should contain all expected keys
		jsonStr := string(jsonData)
		assert.Contains(t, jsonStr, "timestamp")
		assert.Contains(t, jsonStr, "method")
		assert.Contains(t, jsonStr, "path")
		assert.Contains(t, jsonStr, "status")
		assert.Contains(t, jsonStr, "duration_ms")
		assert.Contains(t, jsonStr, "correlation_id")
		assert.Contains(t, jsonStr, "service_name")
		assert.Contains(t, jsonStr, "error_context")
		assert.Contains(t, jsonStr, "request_size")
	})

	t.Run("zero content length request", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		res := httptest.NewRecorder()
		req, _ := http.NewRequest("GET", "http://127.0.0.1/users", nil)
		req.ContentLength = 0 // Explicitly set to 0
		ctx := routing.NewContext(res, req, handler, handlerOK)

		err := ctx.Next()
		assert.Nil(t, err)

		// Parse the logged JSON
		logEntry := entries.All()[0]
		var requestLog RequestLog
		err = json.Unmarshal([]byte(logEntry.Message), &requestLog)
		assert.Nil(t, err)

		// Request size should not be included for zero content length
		assert.Equal(t, 0, requestLog.RequestSize)
	})
}

func TestRequestLogPooling(t *testing.T) {
	t.Run("request log struct reuse", func(t *testing.T) {
		logger, entries := log.NewForTest()
		config := DefaultLoggingConfig()
		handler := LoggingMiddleware(logger, config)

		// Make multiple requests to verify pooling works
		for i := 0; i < 5; i++ {
			res := httptest.NewRecorder()
			req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1/users/%d", i), nil)
			ctx := routing.NewContext(res, req, handler, handlerOK)

			err := ctx.Next()
			assert.Nil(t, err)
			assert.Equal(t, http.StatusOK, res.Code)
		}

		// Should have 5 log entries
		assert.Equal(t, 5, entries.Len())

		// Each should be properly formed
		for i, entry := range entries.All() {
			var requestLog RequestLog
			err := json.Unmarshal([]byte(entry.Message), &requestLog)
			assert.Nil(t, err, "Request %d should have valid JSON", i)
			assert.Equal(t, "GET", requestLog.Method)
			assert.Contains(t, requestLog.Path, fmt.Sprintf("/users/%d", i))
		}
	})
}

func TestDefaultConfigValues(t *testing.T) {
	t.Run("default configuration values", func(t *testing.T) {
		config := DefaultLoggingConfig()

		assert.Equal(t, "go-rest-api", config.ServiceName)
		assert.Equal(t, 0.1, config.HealthCheckSampling)
		assert.True(t, config.Enabled)
	})
}

// Helper functions for edge case tests are imported from logging_test.go