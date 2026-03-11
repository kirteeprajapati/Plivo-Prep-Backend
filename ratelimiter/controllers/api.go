package controllers

import (
	"time"

	beego "github.com/beego/beego/v2/server/web"
)

// ============================================================================
// TEST CONTROLLER
// ============================================================================
//
// Simple endpoints to test rate limiting
//
// Sherlock style:
//   type ContactRouter struct {
//       BaseApiRouter
//   }
//
// ============================================================================

// APIController handles test API requests
type APIController struct {
	beego.Controller
}

// Get handles GET /api/test
// @router /test [get]
func (c *APIController) Get() {
	// Simulate some work
	response := map[string]interface{}{
		"status":    "success",
		"message":   "Request processed successfully",
		"timestamp": time.Now().Format(time.RFC3339),
	}

	c.Data["json"] = response
	c.ServeJSON()
}

// SendSMS handles POST /api/sms
// @router /sms [post]
func (c *APIController) SendSMS() {
	// Parse request body (Sherlock style)
	var req struct {
		To      string `json:"to"`
		From    string `json:"from"`
		Message string `json:"message"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = map[string]string{"error": "Invalid JSON"}
		c.ServeJSON()
		return
	}

	// Simulate SMS sending
	response := map[string]interface{}{
		"status":     "queued",
		"message_id": "msg_" + time.Now().Format("20060102150405"),
		"to":         req.To,
		"from":       req.From,
	}

	c.Data["json"] = response
	c.ServeJSON()
}

// MakeCall handles POST /api/call
// @router /call [post]
func (c *APIController) MakeCall() {
	var req struct {
		To   string `json:"to"`
		From string `json:"from"`
	}

	if err := c.BindJSON(&req); err != nil {
		c.Ctx.Output.SetStatus(400)
		c.Data["json"] = map[string]string{"error": "Invalid JSON"}
		c.ServeJSON()
		return
	}

	response := map[string]interface{}{
		"status":  "initiated",
		"call_id": "call_" + time.Now().Format("20060102150405"),
		"to":      req.To,
		"from":    req.From,
	}

	c.Data["json"] = response
	c.ServeJSON()
}

// ============================================================================
// SHERLOCK COMPARISON
// ============================================================================
//
// Sherlock ContactRouter.Post():
//
//   func (c *ContactRouter) Post() {
//       var contact models.Contact
//       json.Unmarshal(c.Ctx.Input.RequestBody, &contact)
//       // ... process
//       c.Ctx.Output.Json(&response, true, false)
//   }
//
// Our APIController.SendSMS():
//
//   func (c *APIController) SendSMS() {
//       var req struct { ... }
//       c.BindJSON(&req)            // Beego v2 style
//       // ... process
//       c.Data["json"] = response
//       c.ServeJSON()
//   }
//
// ============================================================================
