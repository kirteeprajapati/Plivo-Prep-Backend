// Package main demonstrates a complete SMS Gateway system combining all patterns.
//
// INTERVIEW TIP: This shows how all components work together
// - Rate limiting per customer
// - Job scheduling with backpressure
// - Webhook delivery with retries
// - LRU caching for performance
//
// This is a realistic example of what Plivo/Twilio backend looks like.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	lrucache "github.com/plivo-prep/interview-prep/lru_cache"
	ratelimiter "github.com/plivo-prep/interview-prep/rate_limiter"
	scheduler "github.com/plivo-prep/interview-prep/job_scheduler"
	webhook "github.com/plivo-prep/interview-prep/webhook"
)

// SMSRequest represents an incoming SMS request
type SMSRequest struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Message    string `json:"message"`
	WebhookURL string `json:"webhookUrl,omitempty"`
}

// SMSResponse is the API response
type SMSResponse struct {
	MessageID string `json:"messageId,omitempty"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
}

// SMSGateway is the main application
type SMSGateway struct {
	scheduler  *scheduler.Scheduler
	rateLimiter *ratelimiter.MultiKeyLimiter
	webhookSvc *webhook.WebhookDelivery
	cache      *lrucache.LRUCache // Cache for phone number validation
}

// NewSMSGateway creates the gateway with all components
func NewSMSGateway() *SMSGateway {
	// Create job scheduler for SMS processing
	// INTERVIEW TIP: Separate job processing from HTTP handling
	sched := scheduler.New(scheduler.Config{
		Name:       "sms-processor",
		QueueSize:  1000,
		NumWorkers: 10,
		Handler:    nil, // Set below
	})

	// Create rate limiter: 10 req/sec per account, burst of 20
	limiter := ratelimiter.NewMultiKeyLimiter(20, 10)

	// Create webhook delivery service
	webhookSvc := webhook.New(webhook.Config{
		NumWorkers:  5,
		QueueSize:   500,
		BaseDelay:   time.Second,
		MaxDelay:    30 * time.Second,
		MaxRetries:  5,
		HTTPTimeout: 10 * time.Second,
	})

	// Create LRU cache for phone validation (cache valid numbers)
	cache := lrucache.New(10000)

	gw := &SMSGateway{
		scheduler:   sched,
		rateLimiter: limiter,
		webhookSvc:  webhookSvc,
		cache:       cache,
	}

	// Set the handler after gateway is created
	sched = scheduler.New(scheduler.Config{
		Name:       "sms-processor",
		QueueSize:  1000,
		NumWorkers: 10,
		Handler:    gw.processSMS,
	})
	gw.scheduler = sched

	return gw
}

// Start initializes all background services
func (g *SMSGateway) Start() {
	g.scheduler.Start()
	g.webhookSvc.Start()

	// Start result processor
	go g.processResults()
}

// Stop gracefully shuts down all services
func (g *SMSGateway) Stop() {
	log.Println("Shutting down SMS Gateway...")
	g.scheduler.DrainAndStop(10 * time.Second)
	g.webhookSvc.Stop()
	log.Println("Shutdown complete")
}

// processSMS is the job handler
func (g *SMSGateway) processSMS(ctx context.Context, job *scheduler.Job) error {
	// Extract SMS details from payload
	from := job.Payload["from"].(string)
	to := job.Payload["to"].(string)
	message := job.Payload["message"].(string)

	log.Printf("[Processor] Sending SMS from %s to %s: %s", from, to, message[:min(len(message), 20)])

	// Simulate sending (in reality, call carrier API)
	time.Sleep(100 * time.Millisecond)

	// Check for webhook
	if webhookURL, ok := job.Payload["webhookUrl"].(string); ok && webhookURL != "" {
		// Queue webhook delivery
		g.webhookSvc.Submit(&webhook.Webhook{
			ID:  job.ID,
			URL: webhookURL,
			Payload: map[string]interface{}{
				"messageId": job.ID,
				"from":      from,
				"to":        to,
				"status":    "delivered",
				"timestamp": time.Now().Unix(),
			},
			Secret:     "webhook-secret", // In reality, per-customer secret
			MaxRetries: 3,
		})
	}

	return nil
}

// processResults handles async job results
func (g *SMSGateway) processResults() {
	for result := range g.scheduler.Results() {
		if result.Success {
			log.Printf("[Results] SMS %s delivered in %v", result.JobID[:8], result.Duration)
		} else {
			log.Printf("[Results] SMS %s failed: %v", result.JobID[:8], result.Error)
		}
	}
}

// SendSMS handles POST /sms
func (g *SMSGateway) SendSMS(w http.ResponseWriter, r *http.Request) {
	// Extract account ID from header (authentication done by middleware)
	accountID := r.Header.Get("X-Account-ID")
	if accountID == "" {
		accountID = "anonymous" // Fallback for demo
	}

	// Rate limiting check
	// INTERVIEW TIP: Always rate limit before processing
	if !g.rateLimiter.Allow(accountID) {
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusTooManyRequests, SMSResponse{
			Status: "rejected",
			Error:  "Rate limit exceeded",
		})
		return
	}

	// Parse request
	var req SMSRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, SMSResponse{
			Status: "error",
			Error:  "Invalid JSON",
		})
		return
	}

	// Validate required fields
	if req.From == "" || req.To == "" || req.Message == "" {
		writeJSON(w, http.StatusBadRequest, SMSResponse{
			Status: "error",
			Error:  "from, to, and message are required",
		})
		return
	}

	// Check cache for phone validation
	// INTERVIEW TIP: Use cache for expensive operations
	cacheKey := "valid:" + req.To
	if _, found := g.cache.Get(cacheKey); !found {
		// Simulate phone validation (expensive operation)
		if !validatePhoneNumber(req.To) {
			writeJSON(w, http.StatusBadRequest, SMSResponse{
				Status: "error",
				Error:  "Invalid phone number",
			})
			return
		}
		// Cache valid numbers for 5 minutes
		g.cache.PutWithTTL(cacheKey, true, 5*time.Minute)
	}

	// Create job
	job := &scheduler.Job{
		ID:   generateID(),
		Type: "sms",
		Payload: map[string]interface{}{
			"from":       req.From,
			"to":         req.To,
			"message":    req.Message,
			"webhookUrl": req.WebhookURL,
			"accountId":  accountID,
		},
		Priority:   scheduler.PriorityNormal,
		MaxRetries: 3,
		RetryDelay: time.Second,
		Timeout:    30 * time.Second,
	}

	// Submit to scheduler with backpressure handling
	if err := g.scheduler.Submit(job); err == scheduler.ErrQueueFull {
		// INTERVIEW TIP: 503 tells client to retry later
		writeJSON(w, http.StatusServiceUnavailable, SMSResponse{
			Status: "rejected",
			Error:  "System busy, please retry",
		})
		return
	}

	// Return 202 Accepted for async processing
	// INTERVIEW TIP: 202 means "accepted for processing"
	writeJSON(w, http.StatusAccepted, SMSResponse{
		MessageID: job.ID,
		Status:    "accepted",
	})
}

// GetStats handles GET /stats
func (g *SMSGateway) GetStats(w http.ResponseWriter, r *http.Request) {
	schedStats := g.scheduler.Stats()
	webhookStats := g.webhookSvc.Stats()
	cacheHits, cacheMisses := g.cache.Stats()

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"scheduler": map[string]interface{}{
			"queued":      schedStats.Queued,
			"processed":   schedStats.Processed,
			"failed":      schedStats.Failed,
			"dropped":     schedStats.Dropped,
			"queueDepth":  g.scheduler.QueueDepth(),
		},
		"webhook": map[string]interface{}{
			"delivered": webhookStats.Delivered,
			"failed":    webhookStats.Failed,
			"retried":   webhookStats.Retried,
			"dlqSize":   webhookStats.DLQSize,
		},
		"cache": map[string]interface{}{
			"hits":    cacheHits,
			"misses":  cacheMisses,
			"hitRate": g.cache.HitRate(),
			"size":    g.cache.Len(),
		},
	})
}

// HealthCheck handles GET /health
func (g *SMSGateway) HealthCheck(w http.ResponseWriter, r *http.Request) {
	dropRate := g.scheduler.DropRate()
	status := "healthy"

	if dropRate > 5 {
		status = "degraded"
	}
	if dropRate > 20 {
		status = "unhealthy"
	}

	statusCode := http.StatusOK
	if status != "healthy" {
		statusCode = http.StatusServiceUnavailable
	}

	writeJSON(w, statusCode, map[string]interface{}{
		"status":     status,
		"dropRate":   dropRate,
		"queueDepth": g.scheduler.QueueDepth(),
	})
}

// Utility functions

func writeJSON(w http.ResponseWriter, statusCode int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

func validatePhoneNumber(number string) bool {
	// Simplified validation - in reality, use libphonenumber
	return len(number) >= 10 && len(number) <= 15
}

func generateID() string {
	return time.Now().Format("20060102150405") + "-" + randomHex(8)
}

func randomHex(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = "0123456789abcdef"[time.Now().UnixNano()%16]
		time.Sleep(time.Nanosecond)
	}
	return string(b)
}

func main() {
	// Create gateway
	gateway := NewSMSGateway()
	gateway.Start()

	// Set up HTTP routes
	mux := http.NewServeMux()
	mux.HandleFunc("/sms", gateway.SendSMS)
	mux.HandleFunc("/stats", gateway.GetStats)
	mux.HandleFunc("/health", gateway.HealthCheck)

	// Create server
	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// Start server
	go func() {
		log.Println("SMS Gateway started on :8080")
		log.Println("Endpoints:")
		log.Println("  POST /sms    - Send SMS")
		log.Println("  GET  /stats  - Get statistics")
		log.Println("  GET  /health - Health check")
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server.Shutdown(ctx)

	gateway.Stop()
}
