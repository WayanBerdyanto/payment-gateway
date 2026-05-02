// Package model defines domain-specific errors used across the payment gateway.
// These sentinel errors allow callers to use errors.Is for precise error checking.
package model

import "errors"

// Sentinel errors for payment operations.
// Use errors.Is(err, model.ErrXxx) to check for specific error conditions.
var (
	// ErrPaymentNotFound indicates the payment does not exist on the provider's side.
	ErrPaymentNotFound = errors.New("payment not found")

	// ErrPaymentExpired indicates the payment has expired and can no longer be completed.
	ErrPaymentExpired = errors.New("payment expired")

	// ErrPaymentAlreadyPaid indicates the payment has already been completed.
	ErrPaymentAlreadyPaid = errors.New("payment already paid")

	// ErrPaymentCancelled indicates the payment has been cancelled.
	ErrPaymentCancelled = errors.New("payment cancelled")

	// ErrInvalidWebhookSignature indicates the webhook signature verification failed.
	ErrInvalidWebhookSignature = errors.New("invalid webhook signature")

	// ErrUnsupportedProvider indicates the requested payment provider is not supported.
	ErrUnsupportedProvider = errors.New("unsupported payment provider")

	// ErrUnsupportedPaymentMethod indicates the requested payment method is not supported
	// by the specified provider.
	ErrUnsupportedPaymentMethod = errors.New("unsupported payment method")

	// ErrInvalidRequest indicates the payment request contains invalid or missing fields.
	ErrInvalidRequest = errors.New("invalid payment request")

	// ErrProviderError indicates an unexpected error returned by the payment provider.
	ErrProviderError = errors.New("payment provider error")

	// ErrAuthenticationFailed indicates the API key or credentials are invalid.
	ErrAuthenticationFailed = errors.New("authentication failed")

	// ErrRateLimited indicates the provider has rate-limited the request.
	ErrRateLimited = errors.New("rate limited by provider")
)

// ProviderError wraps a provider error with additional context including the
// HTTP status code and the raw response body from the provider.
type ProviderError struct {
	Provider   string
	StatusCode int
	Message    string
	RawBody    string
	Err        error
}

// Error returns a human-readable error message including provider context.
func (e *ProviderError) Error() string {
	if e.Err != nil {
		return e.Provider + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Provider + ": " + e.Message
}

// Unwrap returns the underlying error for use with errors.Is and errors.As.
func (e *ProviderError) Unwrap() error {
	return e.Err
}
