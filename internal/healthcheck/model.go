package healthcheck

import (
	"time"
)

// HealthResponse represents the JSON response structure for health checks.
type HealthResponse struct {
	Status        string `json:"status"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	Timestamp     string `json:"timestamp"`
}

// HealthStatus represents possible health status values.
type HealthStatus string

const (
	StatusOK       HealthStatus = "ok"
	StatusDegraded HealthStatus = "degraded"
)

// NewHealthResponse creates a new health response with the given status and startup time.
func NewHealthResponse(status HealthStatus, startupTime time.Time) *HealthResponse {
	now := time.Now().UTC()
	uptime := now.Sub(startupTime)

	return &HealthResponse{
		Status:        string(status),
		UptimeSeconds: int64(uptime.Seconds()),
		Timestamp:     now.Format(time.RFC3339),
	}
}
