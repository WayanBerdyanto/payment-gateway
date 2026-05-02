// Package midtrans implements the PaymentGateway interface for Midtrans.
//
// Midtrans Integration Guide:
//   - Two main APIs: Snap API (redirect) and Core API (direct charge)
//   - Authentication: Basic Auth with Server Key as username
//   - Webhook: SHA-512 signature verification (order_id + status_code + gross_amount + server_key)
//   - API docs: https://docs.midtrans.com/
//
// Supported Payment Methods:
//   - Credit Card: Direct charge via Core API
//   - Bank Transfer: BCA VA, BNI VA, BRI VA, Mandiri Bill, Permata VA
//   - E-Wallet: GoPay, ShopeePay
//   - Convenience Store: Alfamart, Indomaret
//   - QR Code: QRIS
package midtrans

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"net/http"

	"github.com/wayanberdyanto/payment-gateway/internal/config"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/internal/payment"
	"github.com/wayanberdyanto/payment-gateway/pkg/httpclient"
)

// Compile-time interface verification.
var _ payment.PaymentGateway = (*Gateway)(nil)

// Gateway is the Midtrans implementation of PaymentGateway.
type Gateway struct {
	client *httpclient.Client
	config config.MidtransConfig
}

// NewGateway creates a new Midtrans payment gateway instance.
func NewGateway(cfg config.MidtransConfig, client *httpclient.Client) *Gateway {
	return &Gateway{
		client: client,
		config: cfg,
	}
}

// ProviderName returns the provider identifier.
func (g *Gateway) ProviderName() model.ProviderType {
	return model.ProviderMidtrans
}

// CreatePayment creates a new payment transaction via Midtrans Snap API.
//
// Learning Notes:
//   - Snap API creates a payment page that supports ALL payment methods
//   - Returns a token and redirect_url for the Snap payment page
//   - Endpoint: POST {snap_url}/snap/v1/transactions
//   - Auth: Basic Auth (ServerKey as username, empty password)
//
// Flow:
//  1. Map unified request → Midtrans Snap request format
//  2. Set Basic Auth header
//  3. POST to /snap/v1/transactions
//  4. Response contains token + redirect_url
//  5. Map to unified PaymentResponse
func (g *Gateway) CreatePayment(ctx context.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
	// Step 1: Map to Midtrans request format
	snapReq := mapToSnapRequest(req)

	// Step 2: Make API call to Snap API
	url := g.config.SnapURL + "/snap/v1/transactions"
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodPost,
		URL:     url,
		Headers: g.authHeaders(),
		Body:    snapReq,
	})
	if err != nil {
		return nil, fmt.Errorf("midtrans create payment: %w", err)
	}

	// Step 3: Handle error responses
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return nil, g.handleErrorResponse(resp)
	}

	// Step 4: Parse response
	var snapResp snapResponse
	if err := httpclient.DecodeJSON(resp.Body, &snapResp); err != nil {
		return nil, fmt.Errorf("midtrans decode response: %w", err)
	}

	// Step 5: Map to unified response
	return mapFromSnapResponse(&snapResp, req), nil
}

// GetPaymentStatus retrieves the current status of a Midtrans transaction.
//
// Learning Notes:
//   - Endpoint: GET {base_url}/v2/{order_id}/status
//   - This uses the Core API, not Snap API
//   - Returns detailed transaction status including fraud_status for credit cards
//
// Status Flow (Midtrans):
//
//	authorize → capture → settlement (for credit cards)
//	pending → settlement (for bank transfer, e-wallet)
//	pending → expire (if not paid within time limit)
//	any → cancel (if cancelled by merchant)
//	settlement → refund (if refunded)
func (g *Gateway) GetPaymentStatus(ctx context.Context, paymentID string) (*model.PaymentStatus, error) {
	url := fmt.Sprintf("%s/v2/%s/status", g.config.BaseURL, paymentID)
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodGet,
		URL:     url,
		Headers: g.authHeaders(),
	})
	if err != nil {
		return nil, fmt.Errorf("midtrans get payment status: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("midtrans payment %s: %w", paymentID, model.ErrPaymentNotFound)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, g.handleErrorResponse(resp)
	}

	var statusResp transactionStatusResponse
	if err := httpclient.DecodeJSON(resp.Body, &statusResp); err != nil {
		return nil, fmt.Errorf("midtrans decode status response: %w", err)
	}

	return mapFromTransactionStatus(&statusResp), nil
}

// CancelPayment cancels a pending Midtrans transaction.
//
// Learning Notes:
//   - Endpoint: POST {base_url}/v2/{order_id}/cancel
//   - Only works for transactions in pending/authorize status
//   - Cannot cancel settled transactions (use refund instead)
func (g *Gateway) CancelPayment(ctx context.Context, paymentID string) error {
	url := fmt.Sprintf("%s/v2/%s/cancel", g.config.BaseURL, paymentID)
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodPost,
		URL:     url,
		Headers: g.authHeaders(),
	})
	if err != nil {
		return fmt.Errorf("midtrans cancel payment: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("midtrans payment %s: %w", paymentID, model.ErrPaymentNotFound)
	}

	if resp.StatusCode != http.StatusOK {
		return g.handleErrorResponse(resp)
	}

	return nil
}

// HandleWebhook parses and verifies an incoming Midtrans webhook notification.
//
// Learning Notes - Midtrans Webhook Signature Verification:
//
//	Midtrans uses SHA-512 to verify webhook authenticity.
//	The signature is computed from: order_id + status_code + gross_amount + server_key
//
//	Steps:
//	  1. Parse the JSON payload to extract order_id, status_code, gross_amount
//	  2. Extract the signature_key from the payload
//	  3. Compute: SHA512(order_id + status_code + gross_amount + server_key)
//	  4. Compare computed signature with the one in the payload
//	  5. If they match → webhook is authentic
//
//	This is DIFFERENT from Xendit (which uses a simple token comparison)
//	and PayPal (which uses PKI-based verification).
func (g *Gateway) HandleWebhook(ctx context.Context, payload []byte, headers map[string]string) (*model.WebhookEvent, error) {
	// Step 1: Parse the payload
	var notification map[string]interface{}
	if err := httpclient.DecodeJSON(payload, &notification); err != nil {
		return nil, fmt.Errorf("midtrans parse webhook: %w", err)
	}

	// Step 2: Extract fields for signature verification
	orderID, _ := notification["order_id"].(string)
	statusCode, _ := notification["status_code"].(string)
	grossAmount, _ := notification["gross_amount"].(string)
	signatureKey, _ := notification["signature_key"].(string)

	// Step 3: Verify signature
	// Formula: SHA512(order_id + status_code + gross_amount + ServerKey)
	input := orderID + statusCode + grossAmount + g.config.ServerKey
	computedSignature := fmt.Sprintf("%x", sha512.Sum512([]byte(input)))

	if computedSignature != signatureKey {
		return nil, fmt.Errorf("midtrans webhook: %w", model.ErrInvalidWebhookSignature)
	}

	// Step 4: Map to unified event
	return mapFromMidtransWebhook(notification), nil
}

// authHeaders returns the authorization headers for Midtrans API calls.
//
// Learning Notes:
//   - Midtrans uses HTTP Basic Auth (same as Xendit)
//   - Server Key is the username, password is empty
//   - Format: "Basic base64(ServerKey:)"
func (g *Gateway) authHeaders() map[string]string {
	auth := base64.StdEncoding.EncodeToString([]byte(g.config.ServerKey + ":"))
	return map[string]string{
		"Authorization": "Basic " + auth,
		"Accept":        "application/json",
	}
}

// handleErrorResponse converts a Midtrans error response to a ProviderError.
func (g *Gateway) handleErrorResponse(resp *httpclient.Response) error {
	var errResp struct {
		StatusCode    string   `json:"status_code"`
		StatusMessage string   `json:"status_message"`
		ErrorMessages []string `json:"error_messages"`
	}
	_ = httpclient.DecodeJSON(resp.Body, &errResp) // Best-effort parse

	message := errResp.StatusMessage
	if len(errResp.ErrorMessages) > 0 {
		message = errResp.ErrorMessages[0]
	}

	providerErr := &model.ProviderError{
		Provider:   "midtrans",
		StatusCode: resp.StatusCode,
		Message:    message,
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
