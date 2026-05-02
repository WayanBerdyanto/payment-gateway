// Payment Gateway - Entry Point
//
// Dependency injection wiring: semua dependencies dibuat di sini
// lalu disuntikkan ke layer di atasnya. Tidak ada global state.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wayanberdyanto/payment-gateway/internal/config"
	"github.com/wayanberdyanto/payment-gateway/internal/handler"
	"github.com/wayanberdyanto/payment-gateway/internal/middleware"
	"github.com/wayanberdyanto/payment-gateway/internal/payment"
	"github.com/wayanberdyanto/payment-gateway/internal/payment/midtrans"
	"github.com/wayanberdyanto/payment-gateway/internal/payment/paypal"
	"github.com/wayanberdyanto/payment-gateway/internal/payment/xendit"
	"github.com/wayanberdyanto/payment-gateway/internal/service"
	"github.com/wayanberdyanto/payment-gateway/pkg/httpclient"
)

func main() {
	logger := log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile)

	// 1. Load configuration dari environment variables
	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("failed to load config: %v", err)
	}

	// 2. Buat shared HTTP client untuk semua providers
	httpClient := httpclient.New(
		httpclient.WithTimeout(30*time.Second),
		httpclient.WithMaxRetries(2),
		httpclient.WithLogger(logger),
		httpclient.WithDebug(cfg.Server.Debug),
	)

	// 3. Daftarkan providers ke registry
	//    Hanya provider yang punya credentials yang akan diaktifkan.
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

	// 4. Buat service layer (orchestration / business logic)
	svc := service.NewPaymentService(registry, logger)

	// 5. Setup Gin engine dengan middleware
	if !cfg.Server.Debug {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New() // Gunakan gin.New() bukan gin.Default() agar kita kontrol middleware-nya
	r.Use(middleware.Logger(logger))   // Custom structured logger
	r.Use(middleware.Recovery(logger)) // Recovery dari panic
	r.Use(middleware.RequestID())      // Tambahkan X-Request-ID ke setiap response

	// 6. Daftarkan routes
	paymentHandler := handler.NewPaymentHandler(svc, logger)
	paymentHandler.RegisterRoutes(r)

	// 7. Buat HTTP server dengan timeout yang aman
	server := &http.Server{
		Addr:         cfg.Server.Address(),
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	// 8. Start server di goroutine terpisah
	go func() {
		logger.Printf("🚀 Payment Gateway starting on %s", cfg.Server.Address())
		logger.Println("───────────────────────────────────────────────────")
		logger.Println("  POST /api/v1/payments                 → Create payment")
		logger.Println("  GET  /api/v1/payments/:provider/:id/status → Get status")
		logger.Println("  POST /api/v1/payments/:provider/:id/cancel → Cancel")
		logger.Println("  POST /api/v1/webhooks/:provider        → Webhook receiver")
		logger.Println("  GET  /api/v1/providers                 → List providers")
		logger.Println("  GET  /health                           → Health check")
		logger.Println("───────────────────────────────────────────────────")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("server error: %v", err)
		}
	}()

	// 9. Graceful shutdown — tunggu signal SIGINT atau SIGTERM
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
