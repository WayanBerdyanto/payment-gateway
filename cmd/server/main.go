// Payment Gateway - Entry Point
//
// This is where all the dependency injection and wiring happens.
// The main function creates all dependencies, registers providers,
// and starts the HTTP server with graceful shutdown.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wayanberdyanto/payment-gateway/internal/config"
	"github.com/wayanberdyanto/payment-gateway/internal/handler"
	"github.com/wayanberdyanto/payment-gateway/internal/payment"
	"github.com/wayanberdyanto/payment-gateway/internal/payment/midtrans"
	"github.com/wayanberdyanto/payment-gateway/internal/payment/paypal"
	"github.com/wayanberdyanto/payment-gateway/internal/payment/xendit"
	"github.com/wayanberdyanto/payment-gateway/internal/service"
	"github.com/wayanberdyanto/payment-gateway/pkg/httpclient"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile)

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("failed to load config: %v", err)
	}

	// Create shared HTTP client
	httpClient := httpclient.New(
		httpclient.WithTimeout(30*time.Second),
		httpclient.WithMaxRetries(2),
		httpclient.WithLogger(logger),
		httpclient.WithDebug(true),
	)

	// Create provider registry and register all providers
	registry := payment.NewRegistry()

	if cfg.Xendit.APIKey != "" {
		registry.Register(xendit.NewGateway(cfg.Xendit, httpClient))
		logger.Println("✓ Xendit provider registered")
	}
	if cfg.Midtrans.ServerKey != "" {
		registry.Register(midtrans.NewGateway(cfg.Midtrans, httpClient))
		logger.Println("✓ Midtrans provider registered")
	}
	if cfg.PayPal.ClientID != "" {
		registry.Register(paypal.NewGateway(cfg.PayPal, httpClient))
		logger.Println("✓ PayPal provider registered")
	}

	// Create service and handler
	svc := service.NewPaymentService(registry, logger)
	paymentHandler := handler.NewPaymentHandler(svc, logger)

	// Setup routes
	mux := http.NewServeMux()
	paymentHandler.RegisterRoutes(mux)

	// Create server
	server := &http.Server{
		Addr:         cfg.Server.Address(),
		Handler:      mux,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Start server in goroutine
	go func() {
		logger.Printf("🚀 Payment Gateway starting on %s", cfg.Server.Address())
		logger.Println("───────────────────────────────────────")
		logger.Println("  POST /api/v1/payments              → Create payment")
		logger.Println("  GET  /api/v1/payments/{p}/{id}/status → Get status")
		logger.Println("  POST /api/v1/payments/{p}/{id}/cancel → Cancel")
		logger.Println("  POST /api/v1/webhooks/{provider}   → Webhook")
		logger.Println("  GET  /api/v1/providers             → List providers")
		logger.Println("  GET  /health                       → Health check")
		logger.Println("───────────────────────────────────────")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("server error: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Println("🛑 Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		logger.Fatalf("server forced to shutdown: %v", err)
	}
	logger.Println("✅ Server stopped gracefully")
}
