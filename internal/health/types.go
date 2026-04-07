package health

import (
	"sync"
	"time"
)

// Status represents the health status values
type Status string

const (
	StatusOK       Status = "ok"
	StatusDegraded Status = "degraded"
)

// Response represents the health check response
type Response struct {
	Status        Status `json:"status"`
	UptimeSeconds int64  `json:"uptime_seconds"`
	Timestamp     string `json:"timestamp"`
	Version       string `json:"version,omitempty"`
}

// Service represents the health service
type Service struct {
	mu           sync.RWMutex
	startTime    time.Time
	version      string
	status       Status
	lastResponse *Response
	lastCheck    time.Time
	cacheTTL     time.Duration
	initialized  bool
}