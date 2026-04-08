package middleware

import (
	"net/http"
)

// LogResponseWriter wraps http.ResponseWriter to capture status code and response size
type LogResponseWriter struct {
	http.ResponseWriter
	Status       int
	BytesWritten int
	wroteHeader  bool
}

// NewLogResponseWriter creates a new LogResponseWriter
func NewLogResponseWriter(w http.ResponseWriter) *LogResponseWriter {
	return &LogResponseWriter{
		ResponseWriter: w,
		Status:         http.StatusOK,
		wroteHeader:    false,
	}
}

// WriteHeader captures the status code and calls the underlying WriteHeader
func (w *LogResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.Status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

// Write captures the number of bytes written and calls the underlying Write
func (w *LogResponseWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(data)
	w.BytesWritten += n
	return n, err
}