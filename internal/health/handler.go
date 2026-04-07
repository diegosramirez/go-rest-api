package health

import (
	"net/http"

	routing "github.com/go-ozzo/ozzo-routing/v2"
	"github.com/qiangxue/go-rest-api/pkg/log"
)

// RegisterHandlers registers the health check handlers
func RegisterHandlers(r *routing.RouteGroup, service *Service, logger log.Logger) {
	r.Get("/health", GetHealth(service, logger))
}

// GetHealth returns the health check handler
func GetHealth(service *Service, logger log.Logger) routing.Handler {
	return func(c *routing.Context) error {
		// Get health status
		health := service.GetHealth()

		// Determine HTTP status code
		statusCode := http.StatusOK
		if !service.IsHealthy() {
			statusCode = http.StatusServiceUnavailable
		}

		// Log the health check request
		logger.With(c.Request.Context(),
			"status", health.Status,
			"uptime_seconds", health.UptimeSeconds,
			"user_agent", c.Request.Header.Get("User-Agent"),
		).Info("health check requested")

		// Return JSON response with appropriate status code
		c.Response.WriteHeader(statusCode)
		return c.Write(health)
	}
}