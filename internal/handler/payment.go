// Package handler provides HTTP handlers using the Gin framework.
//
// Clean Architecture Notes:
//   - Handler hanya menangani HTTP concerns: parse request, kirim response
//   - Business logic ada di service layer
//   - Bergantung pada interface PaymentService (bukan concrete struct)
//   - Semua response menggunakan pkg/response untuk format yang konsisten
package handler

import (
	"io"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/pkg/response"
)

// PaymentService mendefinisikan kontrak yang dibutuhkan handler dari service layer.
// Interface ini didefinisikan di sini (consumer), bukan di package service.
type PaymentService interface {
	CreatePayment(c *gin.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error)
	GetPaymentStatus(c *gin.Context, provider model.ProviderType, paymentID string) (*model.PaymentStatus, error)
	CancelPayment(c *gin.Context, provider model.ProviderType, paymentID string) error
	HandleWebhook(c *gin.Context, provider model.ProviderType, payload []byte, headers map[string]string) (*model.WebhookEvent, error)
	ListProviders() []model.ProviderType
}

// PaymentHandler handles HTTP requests menggunakan Gin.
type PaymentHandler struct {
	service PaymentService
	logger  *log.Logger
}

// NewPaymentHandler creates a new PaymentHandler dengan dependency injection.
func NewPaymentHandler(svc PaymentService, logger *log.Logger) *PaymentHandler {
	return &PaymentHandler{service: svc, logger: logger}
}

// RegisterRoutes mendaftarkan semua routes payment pada Gin engine.
func (h *PaymentHandler) RegisterRoutes(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	{
		payments := v1.Group("/payments")
		{
			payments.POST("", h.CreatePayment)
			payments.GET("/:provider/:id/status", h.GetPaymentStatus)
			payments.POST("/:provider/:id/cancel", h.CancelPayment)
		}

		v1.POST("/webhooks/:provider", h.HandleWebhook)
		v1.GET("/providers", h.ListProviders)
	}

	r.GET("/health", h.HealthCheck)
}

// CreatePayment handles POST /api/v1/payments
//
// Request Body: model.CreatePaymentRequest (JSON)
// Response 201: SuccessResponse[model.PaymentResponse]
// Response 400: ErrorResponse
func (h *PaymentHandler) CreatePayment(c *gin.Context) {
	var req model.CreatePaymentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.service.CreatePayment(c, &req)
	if err != nil {
		response.HandleDomainError(c, err, h.logger)
		return
	}

	response.Created(c, resp, "payment created successfully")
}

// GetPaymentStatus handles GET /api/v1/payments/:provider/:id/status
func (h *PaymentHandler) GetPaymentStatus(c *gin.Context) {
	provider := model.ProviderType(c.Param("provider"))
	paymentID := c.Param("id")

	status, err := h.service.GetPaymentStatus(c, provider, paymentID)
	if err != nil {
		response.HandleDomainError(c, err, h.logger)
		return
	}

	response.OK(c, status)
}

// CancelPayment handles POST /api/v1/payments/:provider/:id/cancel
func (h *PaymentHandler) CancelPayment(c *gin.Context) {
	provider := model.ProviderType(c.Param("provider"))
	paymentID := c.Param("id")

	if err := h.service.CancelPayment(c, provider, paymentID); err != nil {
		response.HandleDomainError(c, err, h.logger)
		return
	}

	response.OK(c, gin.H{"payment_id": paymentID}, "payment cancelled successfully")
}

// HandleWebhook handles POST /api/v1/webhooks/:provider
func (h *PaymentHandler) HandleWebhook(c *gin.Context) {
	provider := model.ProviderType(c.Param("provider"))

	payload, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.BadRequest(c, "failed to read request body")
		return
	}

	headers := make(map[string]string, len(c.Request.Header))
	for key, values := range c.Request.Header {
		if len(values) > 0 {
			headers[key] = values[0]
		}
	}

	event, err := h.service.HandleWebhook(c, provider, payload, headers)
	if err != nil {
		response.HandleDomainError(c, err, h.logger)
		return
	}

	response.OK(c, event, "webhook processed successfully")
}

// ListProviders handles GET /api/v1/providers
func (h *PaymentHandler) ListProviders(c *gin.Context) {
	providers := h.service.ListProviders()
	response.List(c, providers, response.Meta{Total: len(providers)})
}

// HealthCheck handles GET /health
func (h *PaymentHandler) HealthCheck(c *gin.Context) {
	response.OK(c, gin.H{"status": "ok"})
}
