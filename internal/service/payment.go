// Package service contains the business logic layer that orchestrates
// payment operations across different providers.
package service

import (
	"context"
	"fmt"
	"log"

	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/internal/payment"
)

// PaymentService orchestrates payment operations using the provider registry.
type PaymentService struct {
	registry *payment.Registry
	logger   *log.Logger
}

// NewPaymentService creates a new payment service.
func NewPaymentService(registry *payment.Registry, logger *log.Logger) *PaymentService {
	return &PaymentService{
		registry: registry,
		logger:   logger,
	}
}

// CreatePayment validates the request and delegates to the appropriate provider.
func (s *PaymentService) CreatePayment(ctx context.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
	// Validate request
	if err := validateCreateRequest(req); err != nil {
		return nil, err
	}

	// Resolve provider
	gw, err := s.registry.Get(req.Provider)
	if err != nil {
		return nil, err
	}

	s.logger.Printf("[service] creating payment: provider=%s order_id=%s amount=%d %s",
		req.Provider, req.OrderID, req.Amount, req.Currency)

	// Delegate to provider
	resp, err := gw.CreatePayment(ctx, req)
	if err != nil {
		s.logger.Printf("[service] create payment failed: %v", err)
		return nil, fmt.Errorf("create payment: %w", err)
	}

	s.logger.Printf("[service] payment created: payment_id=%s status=%s", resp.PaymentID, resp.Status)
	return resp, nil
}

// GetPaymentStatus retrieves payment status from the specified provider.
func (s *PaymentService) GetPaymentStatus(ctx context.Context, provider model.ProviderType, paymentID string) (*model.PaymentStatus, error) {
	gw, err := s.registry.Get(provider)
	if err != nil {
		return nil, err
	}

	return gw.GetPaymentStatus(ctx, paymentID)
}

// CancelPayment cancels a payment via the specified provider.
func (s *PaymentService) CancelPayment(ctx context.Context, provider model.ProviderType, paymentID string) error {
	gw, err := s.registry.Get(provider)
	if err != nil {
		return err
	}

	s.logger.Printf("[service] cancelling payment: provider=%s payment_id=%s", provider, paymentID)
	return gw.CancelPayment(ctx, paymentID)
}

// HandleWebhook processes a webhook from the specified provider.
func (s *PaymentService) HandleWebhook(ctx context.Context, provider model.ProviderType, payload []byte, headers map[string]string) (*model.WebhookEvent, error) {
	gw, err := s.registry.Get(provider)
	if err != nil {
		return nil, err
	}

	event, err := gw.HandleWebhook(ctx, payload, headers)
	if err != nil {
		s.logger.Printf("[service] webhook processing failed: provider=%s err=%v", provider, err)
		return nil, err
	}

	s.logger.Printf("[service] webhook processed: provider=%s event=%s order_id=%s status=%s",
		provider, event.EventType, event.OrderID, event.Status)
	return event, nil
}

// ListProviders returns all registered provider names.
func (s *PaymentService) ListProviders() []model.ProviderType {
	return s.registry.List()
}

// validateCreateRequest validates the payment creation request.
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
