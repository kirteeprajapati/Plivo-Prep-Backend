package controllers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	beego "github.com/beego/beego/v2/server/web"
	"github.com/plivo-prep/smsqueue/queue"
)

// ============================================================================
// SMS CONTROLLER - BEEGO STYLE (Like Sherlock)
// ============================================================================

// SMSController handles SMS API requests
type SMSController struct {
	beego.Controller
	queue *queue.Queue
}

// Global queue reference (injected from main)
var smsQueue *queue.Queue

// SetQueue sets the queue for controllers
func SetQueue(q *queue.Queue) {
	smsQueue = q
}

// SendSMS handles POST /api/sms
// @router /sms [post]
func (c *SMSController) SendSMS() {
	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ Sherlock style: Parse JSON body                                     │
	// │   json.Unmarshal(c.Ctx.Input.RequestBody, &req)                    │
	// │                                                                     │
	// │ Beego v2 style:                                                     │
	// │   c.BindJSON(&req)                                                  │
	// └─────────────────────────────────────────────────────────────────────┘

	var req struct {
		From    string `json:"from"`
		To      string `json:"to"`
		Message string `json:"message"`
	}

	// Sherlock style: json.Unmarshal(c.Ctx.Input.RequestBody, &req)
	if err := json.Unmarshal(c.Ctx.Input.RequestBody, &req); err != nil {
		c.Ctx.Output.SetStatus(http.StatusBadRequest)
		c.Data["json"] = map[string]string{"error": "Invalid JSON"}
		c.ServeJSON()
		return
	}

	// Validate
	if req.From == "" || req.To == "" || req.Message == "" {
		c.Ctx.Output.SetStatus(http.StatusBadRequest)
		c.Data["json"] = map[string]string{"error": "from, to, and message are required"}
		c.ServeJSON()
		return
	}

	// Create SMS
	sms := &queue.SMS{
		ID:      fmt.Sprintf("sms_%d", time.Now().UnixNano()),
		From:    req.From,
		To:      req.To,
		Message: req.Message,
	}

	// ┌─────────────────────────────────────────────────────────────────────┐
	// │ BACKPRESSURE: If queue is full, return 503                          │
	// │                                                                     │
	// │ This tells client: "Server is busy, try again later"               │
	// └─────────────────────────────────────────────────────────────────────┘

	if err := smsQueue.Enqueue(sms); err != nil {
		c.Ctx.Output.SetStatus(http.StatusServiceUnavailable)
		c.Ctx.Output.Header("Retry-After", "5")
		c.Data["json"] = map[string]interface{}{
			"error":       "queue_full",
			"message":     "Server is busy, please retry later",
			"retry_after": 5,
		}
		c.ServeJSON()
		return
	}

	// Success - SMS queued
	c.Ctx.Output.SetStatus(http.StatusAccepted) // 202 Accepted (async processing)
	c.Data["json"] = map[string]interface{}{
		"status":     "queued",
		"message_id": sms.ID,
		"from":       sms.From,
		"to":         sms.To,
	}
	c.ServeJSON()
}

// GetStats handles GET /api/stats
// @router /stats [get]
func (c *SMSController) GetStats() {
	stats := smsQueue.Stats()

	c.Data["json"] = map[string]interface{}{
		"queue": map[string]interface{}{
			"capacity":  stats.Capacity,
			"pending":   stats.Pending,
			"queued":    stats.Queued,
			"processed": stats.Processed,
			"dropped":   stats.Dropped,
		},
		"backpressure_active": stats.Pending >= stats.Capacity,
	}
	c.ServeJSON()
}

// BulkSMS handles POST /api/sms/bulk
// @router /sms/bulk [post]
func (c *SMSController) BulkSMS() {
	var req struct {
		From     string   `json:"from"`
		To       []string `json:"to"`
		Message  string   `json:"message"`
	}

	if err := json.Unmarshal(c.Ctx.Input.RequestBody, &req); err != nil {
		c.Ctx.Output.SetStatus(http.StatusBadRequest)
		c.Data["json"] = map[string]string{"error": "Invalid JSON"}
		c.ServeJSON()
		return
	}

	queued := 0
	dropped := 0

	for _, to := range req.To {
		sms := &queue.SMS{
			ID:      fmt.Sprintf("sms_%d", time.Now().UnixNano()),
			From:    req.From,
			To:      to,
			Message: req.Message,
		}

		if err := smsQueue.Enqueue(sms); err != nil {
			dropped++
		} else {
			queued++
		}
	}

	status := http.StatusAccepted
	if dropped > 0 {
		status = http.StatusPartialContent // 206 Partial
	}

	c.Ctx.Output.SetStatus(status)
	c.Data["json"] = map[string]interface{}{
		"status":  "partial",
		"queued":  queued,
		"dropped": dropped,
		"total":   len(req.To),
	}
	c.ServeJSON()
}
