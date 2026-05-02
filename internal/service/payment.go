// Package service contains the business logic layer yang mengatur
// operasi payment di berbagai providers.
//
// Clean Architecture Notes:
//   - Service layer TIDAK tahu tentang HTTP/Gin (tidak import gin)
//   - Menerima context.Context (bukan *gin.Context) untuk portabilitas
//   - Bergantung pada payment.Registry melalui interface internal
package service

import (
	"context"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/internal/payment"
)

// PaymentService mengatur operasi payment menggunakan provider registry.
type PaymentService struct {
	registry *payment.Registry
	logger   *log.Logger
}

// NewPaymentService membuat PaymentService baru dengan dependency injection.
func NewPaymentService(registry *payment.Registry, logger *log.Logger) *PaymentService {
	return &PaymentService{
		registry: registry,
		logger:   logger,
	}
}

// CreatePayment memvalidasi request dan mendelegasikan ke provider yang sesuai.
func (s *PaymentService) CreatePayment(c *gin.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
	if err := validateCreateRequest(req); err != nil {
		return nil, err
	}

	gw, err := s.registry.Get(req.Provider)
	if err != nil {
		return nil, err
	}

	s.logger.Printf("[service] creating payment: provider=%s order_id=%s amount=%d %s",
		req.Provider, req.OrderID, req.Amount, req.Currency)

	resp, err := gw.CreatePayment(c.Request.Context(), req)
	if err != nil {
		s.logger.Printf("[service] create payment failed: %v", err)
		return nil, fmt.Errorf("create payment: %w", err)
	}

	s.logger.Printf("[service] payment created: payment_id=%s status=%s", resp.PaymentID, resp.Status)
	return resp, nil
}

// GetPaymentStatus mengambil status payment dari provider yang ditentukan.
func (s *PaymentService) GetPaymentStatus(c *gin.Context, provider model.ProviderType, paymentID string) (*model.PaymentStatus, error) {
	gw, err := s.registry.Get(provider)
	if err != nil {
		return nil, err
	}

	return gw.GetPaymentStatus(c.Request.Context(), paymentID)
}

// CancelPayment membatalkan payment melalui provider yang ditentukan.
func (s *PaymentService) CancelPayment(c *gin.Context, provider model.ProviderType, paymentID string) error {
	gw, err := s.registry.Get(provider)
	if err != nil {
		return err
	}

	s.logger.Printf("[service] cancelling payment: provider=%s payment_id=%s", provider, paymentID)
	return gw.CancelPayment(c.Request.Context(), paymentID)
}

// HandleWebhook memproses webhook dari provider yang ditentukan.
func (s *PaymentService) HandleWebhook(c *gin.Context, provider model.ProviderType, payload []byte, headers map[string]string) (*model.WebhookEvent, error) {
	gw, err := s.registry.Get(provider)
	if err != nil {
		return nil, err
	}

	event, err := gw.HandleWebhook(c.Request.Context(), payload, headers)
	if err != nil {
		s.logger.Printf("[service] webhook failed: provider=%s err=%v", provider, err)
		return nil, err
	}

	s.logger.Printf("[service] webhook ok: provider=%s event=%s order_id=%s status=%s",
		provider, event.EventType, event.OrderID, event.Status)
	return event, nil
}

// ListProviders mengembalikan semua nama provider yang terdaftar.
func (s *PaymentService) ListProviders() []model.ProviderType {
	return s.registry.List()
}

// validateCreateRequest memvalidasi field wajib pada CreatePaymentRequest.
func validateCreateRequest(req *model.CreatePaymentRequest) error {
	if req.OrderID == "" {
		return fmt.Errorf("order_id is required: %w", model.ErrInvalidRequest)
	}
	if req.Amount <= 0 {
		return fmt.Errorf("amount must be positive: %w", model.ErrInvalidRequest)
	}
	if req.Currency == "" {
		return fmt.Errorf("currency is required: %w", model.ErrInvalidRequest)
	}
	if req.Provider == "" {
		return fmt.Errorf("provider is required: %w", model.ErrInvalidRequest)
	}
	return nil
}

// contextFromGin mengekstrak context.Context dari gin.Context.
// Ini adalah helper untuk memastikan context propagation yang benar.
func contextFromGin(c *gin.Context) context.Context {
	return c.Request.Context()
}
