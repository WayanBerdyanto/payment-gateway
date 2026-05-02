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

	_ "github.com/wayanberdyanto/payment-gateway/docs/swagger" // Swagger docs
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// @title           Payment Gateway API
// @version         1.0
// @description     Modular Payment Gateway with Gin and Clean Architecture.
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.url    http://www.swagger.io/support
// @contact.email  support@swagger.io

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8080
// @BasePath  /api/v1

// @securityDefinitions.basic  BasicAuth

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

	// 4. Buat service layer
	svc := service.NewPaymentService(registry, logger)

	// 5. Setup Gin engine dengan middleware
	if !cfg.Server.Debug {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(middleware.Logger(logger))
	r.Use(middleware.Recovery(logger))
	r.Use(middleware.RequestID())

	// 6. Daftarkan routes
	paymentHandler := handler.NewPaymentHandler(svc, logger)
	paymentHandler.RegisterRoutes(r)

	// Swagger route
	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	// 7. Buat HTTP server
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
		logger.Println("  Swagger UI: http://localhost:8080/swagger/index.html")
		logger.Println("───────────────────────────────────────────────────")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("server error: %v", err)
		}
	}()

	// 9. Graceful shutdown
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
