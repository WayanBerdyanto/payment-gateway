// Package payment defines the core PaymentGateway interface that all payment
// providers must implement. This is the heart of the Strategy Pattern used
// in this architecture.
//
// Learning Notes:
//   - The interface follows "Accept interfaces, return structs" principle
//   - Each method accepts context.Context for cancellation and timeouts
//   - Errors are wrapped with fmt.Errorf("%w", err) for proper error chain
//   - Implementations live in sub-packages: xendit/, midtrans/, paypal/
package payment

import (
	"context"

	"github.com/wayanberdyanto/payment-gateway/internal/model"
)

// PaymentGateway defines the contract that every payment provider must fulfill.
// This interface enables the Strategy Pattern: the service layer works with
// this interface and doesn't need to know which provider it's talking to.
//
// Each method maps to a core payment operation:
//
//	CreatePayment   → Initiate a new payment transaction
//	GetPaymentStatus → Query the current status of a payment
//	CancelPayment   → Cancel a pending payment
//	HandleWebhook   → Parse and verify incoming webhook notifications
type PaymentGateway interface {
	// CreatePayment initiates a new payment transaction with the provider.
	//
	// The provider maps the unified CreatePaymentRequest to its own API format,
	// calls the provider's API, and returns a unified PaymentResponse.
	//
	// Examples:
	//   - Xendit:   POST /payment_requests
	//   - Midtrans: POST /snap/v1/transactions or POST /v2/charge
	//   - PayPal:   POST /v2/checkout/orders
	CreatePayment(ctx context.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error)

	// GetPaymentStatus queries the current status of a payment by its provider-specific ID.
	//
	// Examples:
	//   - Xendit:   GET /payment_requests/{id}
	//   - Midtrans: GET /v2/{order_id}/status
	//   - PayPal:   GET /v2/checkout/orders/{id}
	GetPaymentStatus(ctx context.Context, paymentID string) (*model.PaymentStatus, error)

	// CancelPayment cancels a pending payment transaction.
	// Returns model.ErrPaymentNotFound if the payment doesn't exist,
	// or model.ErrPaymentAlreadyPaid if the payment has been completed.
	CancelPayment(ctx context.Context, paymentID string) error

	// HandleWebhook parses and verifies an incoming webhook notification from the provider.
	// It validates the signature/token, parses the payload, and returns a unified WebhookEvent.
	//
	// The headers parameter contains HTTP headers needed for signature verification:
	//   - Xendit:   "x-callback-token" header
	//   - Midtrans: SHA-512 signature in the payload itself
	//   - PayPal:   "paypal-transmission-sig" and related headers
	HandleWebhook(ctx context.Context, payload []byte, headers map[string]string) (*model.WebhookEvent, error)

	// ProviderName returns the name of this provider for logging and routing purposes.
	ProviderName() model.ProviderType
}
