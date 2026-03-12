package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	scheduler "github.com/plivo-prep/interview-prep/job_scheduler"
)

// INTERVIEW TIP: Show a complete working example that can be demonstrated

func main() {
	// Define the job handler
	// INTERVIEW TIP: This is where you'd integrate with your actual services
	handler := func(ctx context.Context, job *scheduler.Job) error {
		log.Printf("[Worker] Processing job %s (type=%s, priority=%d)",
			job.ID[:8], job.Type, job.Priority)

		// Simulate work with variable duration
		workDuration := time.Duration(50+rand.Intn(200)) * time.Millisecond

		select {
		case <-ctx.Done():
			// Job was cancelled or timed out
			return ctx.Err()
		case <-time.After(workDuration):
			// Work completed
		}

		// Simulate occasional failures (10% chance)
		if rand.Float32() < 0.1 {
			return fmt.Errorf("simulated failure")
		}

		log.Printf("[Worker] Completed job %s in %v", job.ID[:8], workDuration)
		return nil
	}

	// Create the scheduler
	sched := scheduler.New(scheduler.Config{
		Name:       "demo-scheduler",
		QueueSize:  100,   // 100 jobs per priority level
		NumWorkers: 5,     // 5 concurrent workers
		Handler:    handler,
	})

	// Start processing
	sched.Start()

	// Start results consumer
	// INTERVIEW TIP: Show how to handle async results
	go func() {
		for result := range sched.Results() {
			if result.Success {
				log.Printf("[Results] Job %s succeeded in %v",
					result.JobID[:8], result.Duration)
			} else {
				log.Printf("[Results] Job %s failed: %v",
					result.JobID[:8], result.Error)
			}
		}
	}()

	// Create HTTP handler
	httpHandler := scheduler.NewHandler(sched)

	// Set up HTTP server
	mux := http.NewServeMux()
	httpHandler.RegisterRoutes(mux)

	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// Start server in background
	go func() {
		log.Println("Starting server on :8080")
		log.Println("Endpoints:")
		log.Println("  POST /jobs       - Submit a job")
		log.Println("  GET  /jobs/stats - Get statistics")
		log.Println("  GET  /health     - Health check")
		if err := server.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM
	// INTERVIEW TIP: Always handle graceful shutdown in production
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.Println("Shutting down...")

	// Shutdown HTTP server
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server.Shutdown(ctx)

	// Drain and stop scheduler
	sched.DrainAndStop(5 * time.Second)

	log.Println("Shutdown complete")
}
