package healthcheck

import (
	"net/http"
	"time"

	routing "github.com/go-ozzo/ozzo-routing/v2"
)

// HealthService represents the health check service.
type HealthService struct {
	version     string
	startupTime time.Time
}

// isServiceDegraded checks various conditions to determine if the service is in a degraded state.
// This is a placeholder implementation that can be extended to check:
// - Database connectivity
// - External service dependencies
// - Resource availability (memory, CPU, disk)
// - Critical subsystem health
func (s *HealthService) isServiceDegraded() bool {
	// For now, return false (healthy). In a real implementation, this would check:
	// - Database connection health
	// - External service availability
	// - System resource usage thresholds
	// - Application-specific health indicators

	// Example implementation could be:
	// if !s.checkDatabaseHealth() { return true }
	// if !s.checkExternalDependencies() { return true }
	// if s.isResourceUsageHigh() { return true }

	return false
}

// NewService creates a new health check service.
func NewService(version string, startupTime time.Time) *HealthService {
	return &HealthService{
		version:     version,
		startupTime: startupTime,
	}
}

// RegisterHandlers registers the handlers that perform healthchecks.
func RegisterHandlers(r *routing.Router, version string, startupTime time.Time) {
	service := NewService(version, startupTime)

	// Register the new v1 health endpoint
	r.Get("/v1/health", service.health)

	// Keep backward compatibility with the old endpoint
	r.To("GET,HEAD", "/healthcheck", service.legacyHealthcheck)
}

// health responds to a health check request with detailed JSON status.
func (s *HealthService) health(c *routing.Context) error {
	status := StatusOK
	statusCode := http.StatusOK

	// Check if service is degraded
	if s.isServiceDegraded() {
		status = StatusDegraded
		statusCode = http.StatusServiceUnavailable
	}

	response := NewHealthResponse(status, s.startupTime)

	c.Response.WriteHeader(statusCode)
	return c.Write(response)
}

// legacyHealthcheck responds to the legacy healthcheck request for backward compatibility.
func (s *HealthService) legacyHealthcheck(c *routing.Context) error {
	return c.Write("OK " + s.version)
}
