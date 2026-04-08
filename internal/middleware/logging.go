package middleware

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	routing "github.com/go-ozzo/ozzo-routing/v2"
	"github.com/google/uuid"
	"github.com/qiangxue/go-rest-api/pkg/log"
)

// RequestLog represents the structured log entry for HTTP requests
type RequestLog struct {
	Timestamp     time.Time `json:"timestamp"`
	Method        string    `json:"method"`
	Path          string    `json:"path"`
	Status        int       `json:"status"`
	DurationMS    int64     `json:"duration_ms"`
	CorrelationID string    `json:"correlation_id"`
	ServiceName   string    `json:"service_name"`
	ErrorContext  *string   `json:"error_context,omitempty"`
	RequestSize   int       `json:"request_size,omitempty"`
}

// LoggingConfig holds configuration for the logging middleware
type LoggingConfig struct {
	ServiceName         string
	HealthCheckSampling float64 // Sampling rate for health check endpoints (0.0-1.0)
	Enabled             bool
}

// DefaultLoggingConfig returns default configuration
func DefaultLoggingConfig() *LoggingConfig {
	return &LoggingConfig{
		ServiceName:         "go-rest-api",
		HealthCheckSampling: 0.1, // Sample 10% of health check requests
		Enabled:             true,
	}
}

var (
	// Pool to reduce GC pressure on RequestLog structs
	requestLogPool = sync.Pool{
		New: func() interface{} {
			return &RequestLog{}
		},
	}
)

// LoggingMiddleware creates a middleware that logs all HTTP requests in structured JSON format
func LoggingMiddleware(logger log.Logger, config *LoggingConfig) routing.Handler {
	if config == nil {
		config = DefaultLoggingConfig()
	}

	return func(c *routing.Context) (err error) {
		if !config.Enabled {
			return c.Next()
		}

		// Capture start time
		startTime := time.Now()

		// Get RequestLog from pool
		reqLog := requestLogPool.Get().(*RequestLog)
		defer func() {
			// Reset and return to pool
			*reqLog = RequestLog{}
			requestLogPool.Put(reqLog)
		}()

		// Extract or generate correlation ID
		correlationID := c.Request.Header.Get("X-Correlation-ID")
		if correlationID == "" {
			correlationID = generateCorrelationID()
		}

		// Wrap response writer to capture status and bytes written
		lrw := NewLogResponseWriter(c.Response)
		c.Response = lrw

		// Add correlation ID to request context
		ctx := c.Request.Context()
		ctx = context.WithValue(ctx, "correlation_id", correlationID)
		c.Request = c.Request.WithContext(ctx)

		// Defer logging with recovery to ensure request processing continues
		defer func() {
			if r := recover(); r != nil {
				// Log the panic but don't stop request processing
				logger.Errorf("logging middleware panic: %v", r)
				// Don't re-panic - truly recover to protect request processing
			}

			// Calculate duration
			duration := time.Since(startTime)

			// Check for sampling on health check endpoints
			if shouldSample(c.Request.URL.Path, config.HealthCheckSampling) {
				logStructuredRequest(logger, reqLog, correlationID, config.ServiceName,
					c.Request, lrw, startTime, duration)
			}
		}()

		// Continue to next handler
		return c.Next()
	}
}

// shouldSample determines if a request should be sampled based on endpoint and configuration
func shouldSample(path string, healthCheckSampling float64) bool {
	// Always log non-health-check endpoints
	if path != "/healthcheck" && path != "/health" && path != "/ready" && path != "/live" {
		return true
	}

	// Sample health check endpoints based on configuration using crypto/rand for thread safety
	randomVal, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		// On error, default to sampling (safe fallback)
		return true
	}

	return float64(randomVal.Int64())/1000000.0 < healthCheckSampling
}

// logStructuredRequest performs the actual logging with error recovery
func logStructuredRequest(logger log.Logger, reqLog *RequestLog, correlationID, serviceName string,
	req *http.Request, lrw *LogResponseWriter, startTime time.Time, duration time.Duration) {

	defer func() {
		if r := recover(); r != nil {
			// Silent recovery - logging failure should not affect request processing
			logger.Errorf("Failed to log request: %v", r)
		}
	}()

	// Populate request log
	reqLog.Timestamp = startTime
	reqLog.Method = req.Method
	reqLog.Path = req.URL.Path
	reqLog.Status = lrw.Status
	reqLog.DurationMS = duration.Milliseconds()
	reqLog.CorrelationID = correlationID
	reqLog.ServiceName = serviceName

	// Add request size if available
	if req.ContentLength > 0 {
		reqLog.RequestSize = int(req.ContentLength)
	}

	// Add error context for 4xx/5xx responses
	if lrw.Status >= 400 {
		errorContext := fmt.Sprintf("HTTP %d error", lrw.Status)
		reqLog.ErrorContext = &errorContext
	}

	// Marshal to JSON and log
	jsonData, err := json.Marshal(reqLog)
	if err != nil {
		// Fallback to simple log if JSON marshaling fails
		logger.Infof("REQUEST %s %s %d %dms %s",
			reqLog.Method, reqLog.Path, reqLog.Status, reqLog.DurationMS, reqLog.CorrelationID)
		return
	}

	// Log the JSON structure
	logger.Info(string(jsonData))
}

// generateCorrelationID creates a new UUID v4 for correlation tracking
func generateCorrelationID() string {
	return uuid.New().String()
}