package health

import "time"

// NewService creates a new health service
func NewService(version string) *Service {
	return &Service{
		startTime:   time.Now(),
		version:     version,
		status:      StatusOK,
		cacheTTL:    7 * time.Second, // Cache for 7 seconds (within 5-10 second requirement)
		initialized: true,
	}
}

// GetHealth returns the current health status with caching
func (s *Service) GetHealth() *Response {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()

	// Return cached response if still valid
	if s.lastResponse != nil && now.Sub(s.lastCheck) < s.cacheTTL {
		return s.lastResponse
	}

	// Calculate uptime using monotonic time
	uptime := now.Sub(s.startTime)

	// Determine current status
	currentStatus := s.status
	if !s.initialized {
		currentStatus = StatusDegraded
	}

	// Create new response
	response := &Response{
		Status:        currentStatus,
		UptimeSeconds: int64(uptime.Seconds()),
		Timestamp:     now.UTC().Format(time.RFC3339),
		Version:       s.version,
	}

	// Cache the response
	s.lastResponse = response
	s.lastCheck = now

	return response
}

// SetStatus updates the health status
func (s *Service) SetStatus(status Status) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.status = status
	// Invalidate cache when status changes
	s.lastResponse = nil
}

// SetInitialized marks the service as fully initialized
func (s *Service) SetInitialized() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.initialized = true
	// Invalidate cache when initialization status changes
	s.lastResponse = nil
}

// IsHealthy returns true if the service is healthy
func (s *Service) IsHealthy() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.initialized && s.status == StatusOK
}

