// Package xendit implements the PaymentGateway interface for Xendit.
//
// Xendit Integration Guide:
//   - Uses the Payment Request API (POST /payment_requests)
//   - Authentication: Basic Auth with API key as username, no password
//   - Webhook verification: x-callback-token header matching
//   - API docs: https://developers.xendit.co/api-reference/
//
// Supported Payment Methods:
//   - E-Wallet: GoPay, ShopeePay, OVO, DANA, LinkAja
//   - Virtual Account: BCA, BNI, BRI, Mandiri, Permata
//   - QR Code: QRIS
package xendit

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"time"

	"github.com/wayanberdyanto/payment-gateway/internal/config"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/internal/payment"
	"github.com/wayanberdyanto/payment-gateway/pkg/httpclient"
)

// Compile-time interface verification.
// This ensures Gateway implements payment.PaymentGateway at compile time.
var _ payment.PaymentGateway = (*Gateway)(nil)

// Gateway is the Xendit implementation of PaymentGateway.
type Gateway struct {
	client *httpclient.Client
	config config.XenditConfig
}

// NewGateway creates a new Xendit payment gateway instance.
func NewGateway(cfg config.XenditConfig, client *httpclient.Client) *Gateway {
	return &Gateway{
		client: client,
		config: cfg,
	}
}

// ProviderName returns the provider identifier.
func (g *Gateway) ProviderName() model.ProviderType {
	return model.ProviderXendit
}

// CreatePayment creates a new payment via Xendit Payment Request API.
//
// Learning Notes:
//   - Endpoint: POST /payment_requests
//   - Auth: Basic Auth (API key as username, empty password)
//   - The response contains actions[].url which is the redirect/deeplink URL
//   - Different payment methods have different required fields
//
// Flow:
//  1. Map unified request → Xendit-specific request format
//  2. Set Basic Auth header (base64 of "apiKey:")
//  3. POST to /payment_requests
//  4. Map Xendit response → unified PaymentResponse
func (g *Gateway) CreatePayment(ctx context.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
	// Step 1: Map to Xendit request format
	xenditReq := mapToXenditRequest(req)

	// Step 2: Make API call
	url := g.config.BaseURL + "/payment_requests"
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodPost,
		URL:     url,
		Headers: g.authHeaders(),
		Body:    xenditReq,
	})
	if err != nil {
		return nil, fmt.Errorf("xendit create payment: %w", err)
	}

	// Step 3: Handle error responses
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, g.handleErrorResponse(resp)
	}

	// Step 4: Parse response
	var xenditResp paymentRequestResponse
	if err := httpclient.DecodeJSON(resp.Body, &xenditResp); err != nil {
		return nil, fmt.Errorf("xendit decode response: %w", err)
	}

	// Step 5: Map to unified response
	return mapFromXenditResponse(&xenditResp, req), nil
}

// GetPaymentStatus retrieves the current status of a Xendit payment.
//
// Learning Notes:
//   - Endpoint: GET /payment_requests/{id}
//   - Returns the full payment request object with current status
func (g *Gateway) GetPaymentStatus(ctx context.Context, paymentID string) (*model.PaymentStatus, error) {
	url := fmt.Sprintf("%s/payment_requests/%s", g.config.BaseURL, paymentID)
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodGet,
		URL:     url,
		Headers: g.authHeaders(),
	})
	if err != nil {
		return nil, fmt.Errorf("xendit get payment status: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("xendit payment %s: %w", paymentID, model.ErrPaymentNotFound)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, g.handleErrorResponse(resp)
	}

	var xenditResp paymentRequestResponse
	if err := httpclient.DecodeJSON(resp.Body, &xenditResp); err != nil {
		return nil, fmt.Errorf("xendit decode status response: %w", err)
	}

	return mapToPaymentStatus(&xenditResp), nil
}

// CancelPayment cancels a pending Xendit payment.
//
// Learning Notes:
//   - Not all Xendit payment methods support cancellation
//   - For payment requests, we expire them instead of cancelling
func (g *Gateway) CancelPayment(ctx context.Context, paymentID string) error {
	// Xendit uses expire endpoint for payment requests
	url := fmt.Sprintf("%s/payment_requests/%s/expire", g.config.BaseURL, paymentID)
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodPost,
		URL:     url,
		Headers: g.authHeaders(),
	})
	if err != nil {
		return fmt.Errorf("xendit cancel payment: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("xendit payment %s: %w", paymentID, model.ErrPaymentNotFound)
	}

	if resp.StatusCode != http.StatusOK {
		return g.handleErrorResponse(resp)
	}

	return nil
}

// HandleWebhook parses and verifies an incoming Xendit webhook notification.
//
// Learning Notes:
//   - Xendit sends a callback token in the "x-callback-token" header
//   - You compare this token with the one configured in your Xendit dashboard
//   - This is simpler than HMAC signature verification used by other providers
//   - Webhook events include: payment.succeeded, payment.failed, etc.
//
// Verification Flow:
//  1. Extract x-callback-token from headers
//  2. Compare with configured callback token
//  3. Parse the JSON payload
//  4. Map to unified WebhookEvent
func (g *Gateway) HandleWebhook(ctx context.Context, payload []byte, headers map[string]string) (*model.WebhookEvent, error) {
	// Step 1: Verify callback token
	callbackToken := headers["x-callback-token"]
	if callbackToken == "" {
		callbackToken = headers["X-Callback-Token"]
	}

	if callbackToken != g.config.CallbackToken {
		return nil, fmt.Errorf("xendit webhook: %w", model.ErrInvalidWebhookSignature)
	}

	// Step 2: Parse the payload
	var webhookPayload map[string]interface{}
	if err := httpclient.DecodeJSON(payload, &webhookPayload); err != nil {
		return nil, fmt.Errorf("xendit parse webhook: %w", err)
	}

	// Step 3: Map to unified event
	return mapFromXenditWebhook(webhookPayload), nil
}

// authHeaders returns the authorization headers for Xendit API calls.
//
// Learning Notes:
//   - Xendit uses HTTP Basic Auth
//   - API key is the username, password is empty
//   - Format: "Basic base64(apiKey:)"
func (g *Gateway) authHeaders() map[string]string {
	auth := base64.StdEncoding.EncodeToString([]byte(g.config.APIKey + ":"))
	return map[string]string{
		"Authorization": "Basic " + auth,
	}
}

// handleErrorResponse converts a Xendit error response to a ProviderError.
func (g *Gateway) handleErrorResponse(resp *httpclient.Response) error {
	var errResp struct {
		ErrorCode string `json:"error_code"`
		Message   string `json:"message"`
	}
	_ = httpclient.DecodeJSON(resp.Body, &errResp) // Best-effort parse

	providerErr := &model.ProviderError{
		Provider:   "xendit",
		StatusCode: resp.StatusCode,
		Message:    errResp.Message,
		RawBody:    string(resp.Body),
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		providerErr.Err = model.ErrAuthenticationFailed
	case http.StatusTooManyRequests:
		providerErr.Err = model.ErrRateLimited
	default:
		providerErr.Err = model.ErrProviderError
	}

	return providerErr
}

// --- Xendit API Types (internal to this package) ---

// paymentRequestRequest is the Xendit Payment Request API request body.
type paymentRequestRequest struct {
	ReferenceID   string                `json:"reference_id"`
	Amount        int64                 `json:"amount"`
	Currency      string                `json:"currency"`
	PaymentMethod paymentMethodRequest  `json:"payment_method"`
	Description   string                `json:"description,omitempty"`
	Metadata      map[string]string     `json:"metadata,omitempty"`
}

type paymentMethodRequest struct {
	Type        string              `json:"type"`
	Reusability string              `json:"reusability"`
	EWallet     *ewalletRequest     `json:"ewallet,omitempty"`
	VirtualAcc  *virtualAccRequest  `json:"virtual_account,omitempty"`
	QRCode      *qrCodeRequest      `json:"qr_code,omitempty"`
}

type ewalletRequest struct {
	ChannelCode       string             `json:"channel_code"`
	ChannelProperties *channelProperties `json:"channel_properties,omitempty"`
}

type virtualAccRequest struct {
	ChannelCode       string             `json:"channel_code"`
	ChannelProperties *channelProperties `json:"channel_properties,omitempty"`
}

type qrCodeRequest struct {
	ChannelCode string `json:"channel_code"`
}

type channelProperties struct {
	SuccessReturnURL string `json:"success_return_url,omitempty"`
	FailureReturnURL string `json:"failure_return_url,omitempty"`
	CustomerName     string `json:"customer_name,omitempty"`
}

// paymentRequestResponse is the Xendit Payment Request API response.
type paymentRequestResponse struct {
	ID            string                 `json:"id"`
	ReferenceID   string                 `json:"reference_id"`
	Status        string                 `json:"status"`
	Amount        int64                  `json:"amount"`
	Currency      string                 `json:"currency"`
	PaymentMethod paymentMethodResponse  `json:"payment_method"`
	Actions       []actionResponse       `json:"actions"`
	Created       string                 `json:"created"`
	Updated       string                 `json:"updated"`
}

type paymentMethodResponse struct {
	Type           string                  `json:"type"`
	VirtualAccount *virtualAccResponse     `json:"virtual_account,omitempty"`
	QRCode         *qrCodeResponse         `json:"qr_code,omitempty"`
}

type virtualAccResponse struct {
	ChannelCode string `json:"channel_code"`
	AccountNum  string `json:"channel_properties.virtual_account_number"`
}

type qrCodeResponse struct {
	ChannelCode string `json:"channel_code"`
}

type actionResponse struct {
	Action string `json:"action"`
	URL    string `json:"url"`
	Method string `json:"method"`
}

// parseXenditTime parses Xendit's ISO 8601 timestamp format.
func parseXenditTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Now()
	}
	return t
}
