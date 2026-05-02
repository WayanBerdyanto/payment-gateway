// Package model defines the domain models used across all payment gateway providers.
// These models serve as a unified abstraction layer, allowing the business logic
// to remain provider-agnostic while each provider maps to/from its own API format.
package model

import "time"

// PaymentMethodType represents the type of payment method used.
type PaymentMethodType string

const (
	PaymentMethodEWallet      PaymentMethodType = "EWALLET"
	PaymentMethodVirtualAcc   PaymentMethodType = "VIRTUAL_ACCOUNT"
	PaymentMethodCreditCard   PaymentMethodType = "CREDIT_CARD"
	PaymentMethodBankTransfer PaymentMethodType = "BANK_TRANSFER"
	PaymentMethodQRCode       PaymentMethodType = "QR_CODE"
	PaymentMethodPayPal       PaymentMethodType = "PAYPAL"
	PaymentMethodConvStore    PaymentMethodType = "CONVENIENCE_STORE"
)

// PaymentStatusType represents the lifecycle state of a payment.
type PaymentStatusType string

const (
	StatusPending   PaymentStatusType = "PENDING"
	StatusPaid      PaymentStatusType = "PAID"
	StatusFailed    PaymentStatusType = "FAILED"
	StatusCancelled PaymentStatusType = "CANCELLED"
	StatusExpired   PaymentStatusType = "EXPIRED"
	StatusRefunded  PaymentStatusType = "REFUNDED"
	StatusChallenge PaymentStatusType = "CHALLENGE"
)

// ProviderType represents the payment gateway provider.
type ProviderType string

const (
	ProviderXendit   ProviderType = "xendit"
	ProviderMidtrans ProviderType = "midtrans"
	ProviderPayPal   ProviderType = "paypal"
)

// CreatePaymentRequest contains all information needed to create a payment.
// Each provider will map this to its own API format via the mapper layer.
type CreatePaymentRequest struct {
	// OrderID is the merchant-generated unique order identifier.
	OrderID string `json:"order_id"`

	// Amount is the total payment amount.
	Amount int64 `json:"amount"`

	// Currency code (e.g., "IDR", "USD").
	Currency string `json:"currency"`

	// Provider specifies which payment gateway to use.
	Provider ProviderType `json:"provider"`

	// PaymentMethod specifies the type of payment method.
	PaymentMethod PaymentMethodType `json:"payment_method"`

	// ChannelCode is provider-specific channel (e.g., "ID_SHOPEEPAY", "bca", "gopay").
	ChannelCode string `json:"channel_code,omitempty"`

	// Customer contains the payer's information.
	Customer *CustomerInfo `json:"customer,omitempty"`

	// Items is the optional list of purchased items.
	Items []ItemDetail `json:"items,omitempty"`

	// Description is a human-readable description of the payment.
	Description string `json:"description,omitempty"`

	// SuccessRedirectURL is where the user is redirected after successful payment.
	SuccessRedirectURL string `json:"success_redirect_url,omitempty"`

	// FailureRedirectURL is where the user is redirected after failed payment.
	FailureRedirectURL string `json:"failure_redirect_url,omitempty"`
}

// CustomerInfo contains information about the customer making the payment.
type CustomerInfo struct {
	Name        string `json:"name,omitempty"`
	Email       string `json:"email,omitempty"`
	Phone       string `json:"phone,omitempty"`
	Address     string `json:"address,omitempty"`
	City        string `json:"city,omitempty"`
	PostalCode  string `json:"postal_code,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
}

// ItemDetail represents a single item in the payment.
type ItemDetail struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Price    int64  `json:"price"`
	Quantity int    `json:"quantity"`
}

// PaymentResponse is the unified response returned after creating a payment.
type PaymentResponse struct {
	// PaymentID is the provider-generated payment identifier.
	PaymentID string `json:"payment_id"`

	// OrderID is the merchant-generated order identifier.
	OrderID string `json:"order_id"`

	// Status is the current status of the payment.
	Status PaymentStatusType `json:"status"`

	// Amount is the total payment amount.
	Amount int64 `json:"amount"`

	// Currency is the payment currency.
	Currency string `json:"currency"`

	// Provider is the payment gateway used.
	Provider ProviderType `json:"provider"`

	// PaymentMethod is the type of payment method used.
	PaymentMethod PaymentMethodType `json:"payment_method"`

	// RedirectURL is the URL to redirect the user to complete payment (if applicable).
	RedirectURL string `json:"redirect_url,omitempty"`

	// Token is the payment token (e.g., Midtrans Snap token).
	Token string `json:"token,omitempty"`

	// QRCodeURL is the URL for QR code image (if applicable).
	QRCodeURL string `json:"qr_code_url,omitempty"`

	// VirtualAccountNumber is the VA number for bank transfer (if applicable).
	VirtualAccountNumber string `json:"virtual_account_number,omitempty"`

	// ExpiresAt is when the payment link/token expires.
	ExpiresAt *time.Time `json:"expires_at,omitempty"`

	// CreatedAt is when the payment was created.
	CreatedAt time.Time `json:"created_at"`

	// RawResponse stores the original provider response for debugging/learning.
	RawResponse map[string]interface{} `json:"raw_response,omitempty"`
}

// PaymentStatus contains the current status information of a payment.
type PaymentStatus struct {
	PaymentID     string            `json:"payment_id"`
	OrderID       string            `json:"order_id"`
	Status        PaymentStatusType `json:"status"`
	Amount        int64             `json:"amount"`
	Currency      string            `json:"currency"`
	Provider      ProviderType      `json:"provider"`
	PaymentMethod PaymentMethodType `json:"payment_method"`
	PaidAt        *time.Time        `json:"paid_at,omitempty"`
	RawResponse   map[string]interface{} `json:"raw_response,omitempty"`
}

// WebhookEvent represents a parsed webhook notification from a provider.
type WebhookEvent struct {
	// Provider identifies which gateway sent the webhook.
	Provider ProviderType `json:"provider"`

	// EventType is the provider-specific event type (e.g., "payment.succeeded").
	EventType string `json:"event_type"`

	// PaymentID is the provider-generated payment identifier.
	PaymentID string `json:"payment_id"`

	// OrderID is the merchant-generated order identifier.
	OrderID string `json:"order_id"`

	// Status is the payment status derived from the webhook.
	Status PaymentStatusType `json:"status"`

	// Amount is the payment amount.
	Amount int64 `json:"amount"`

	// Currency is the payment currency.
	Currency string `json:"currency"`

	// PaidAt is when the payment was completed (if applicable).
	PaidAt *time.Time `json:"paid_at,omitempty"`

	// RawPayload stores the original webhook payload for debugging/learning.
	RawPayload map[string]interface{} `json:"raw_payload,omitempty"`
}
