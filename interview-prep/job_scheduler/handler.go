package scheduler

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// INTERVIEW TIP: Always show how your backend components integrate with HTTP

// Handler provides HTTP endpoints for the job scheduler
type Handler struct {
	scheduler *Scheduler
}

// NewHandler creates an HTTP handler for the scheduler
func NewHandler(s *Scheduler) *Handler {
	return &Handler{scheduler: s}
}

// SubmitJobRequest is the API request structure
type SubmitJobRequest struct {
	Type       string                 `json:"type"`
	Payload    map[string]interface{} `json:"payload"`
	Priority   string                 `json:"priority"`   // "high", "normal", "low"
	MaxRetries int                    `json:"maxRetries"`
	TimeoutMs  int                    `json:"timeoutMs"`
}

// SubmitJobResponse is the API response structure
type SubmitJobResponse struct {
	JobID   string `json:"jobId"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

// SubmitJob handles POST /jobs
// INTERVIEW TIP: Return 202 Accepted for async operations, not 200 OK
func (h *Handler) SubmitJob(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req SubmitJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, SubmitJobResponse{
			Status:  "error",
			Message: "Invalid JSON: " + err.Error(),
		})
		return
	}

	// Validate required fields
	if req.Type == "" {
		writeJSON(w, http.StatusBadRequest, SubmitJobResponse{
			Status:  "error",
			Message: "type is required",
		})
		return
	}

	// Map priority string to enum
	priority := PriorityNormal
	switch req.Priority {
	case "high":
		priority = PriorityHigh
	case "low":
		priority = PriorityLow
	}

	job := &Job{
		ID:         uuid.New().String(),
		Type:       req.Type,
		Payload:    req.Payload,
		Priority:   priority,
		MaxRetries: req.MaxRetries,
		RetryDelay: time.Second, // Fixed backoff base
	}

	if req.TimeoutMs > 0 {
		job.Timeout = time.Duration(req.TimeoutMs) * time.Millisecond
	}

	// Submit with backpressure handling
	err := h.scheduler.Submit(job)
	if err == ErrQueueFull {
		// INTERVIEW TIP: 503 Service Unavailable tells client to retry later
		writeJSON(w, http.StatusServiceUnavailable, SubmitJobResponse{
			Status:  "rejected",
			Message: "System is busy, please retry later",
		})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, SubmitJobResponse{
			Status:  "error",
			Message: err.Error(),
		})
		return
	}

	// INTERVIEW TIP: 202 means "accepted for processing" - async pattern
	writeJSON(w, http.StatusAccepted, SubmitJobResponse{
		JobID:  job.ID,
		Status: "accepted",
	})
}

// GetStats handles GET /jobs/stats
func (h *Handler) GetStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	stats := h.scheduler.Stats()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"queued":       stats.Queued,
		"processed":    stats.Processed,
		"failed":       stats.Failed,
		"dropped":      stats.Dropped,
		"queueDepth":   h.scheduler.QueueDepth(),
		"dropRate":     h.scheduler.DropRate(),
		"highPending":  stats.HighPending,
		"normPending":  stats.NormPending,
		"lowPending":   stats.LowPending,
	})
}

// HealthCheck handles GET /health
// INTERVIEW TIP: Health checks should verify system is operational
func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	// Check if scheduler is healthy (drop rate is reasonable)
	dropRate := h.scheduler.DropRate()
	status := "healthy"
	statusCode := http.StatusOK

	if dropRate > 10 { // More than 10% drops = degraded
		status = "degraded"
		statusCode = http.StatusServiceUnavailable
	}

	writeJSON(w, statusCode, map[string]interface{}{
		"status":     status,
		"dropRate":   dropRate,
		"queueDepth": h.scheduler.QueueDepth(),
	})
}

func writeJSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

// RegisterRoutes registers all scheduler HTTP routes
// INTERVIEW TIP: Group your route registration for clarity
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/jobs", h.SubmitJob)
	mux.HandleFunc("/jobs/stats", h.GetStats)
	mux.HandleFunc("/health", h.HealthCheck)
}
