// Package paypal implements the PaymentGateway interface for PayPal.
//
// PayPal Integration Guide:
//   - Uses the Orders v2 API (POST /v2/checkout/orders)
//   - Authentication: OAuth2 Client Credentials flow
//   - Two-step payment: Create Order → Buyer Approval → Capture Order
//   - API docs: https://developer.paypal.com/docs/api/orders/v2/
package paypal

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/wayanberdyanto/payment-gateway/internal/config"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/internal/payment"
	"github.com/wayanberdyanto/payment-gateway/pkg/httpclient"
)

var _ payment.PaymentGateway = (*Gateway)(nil)

// Gateway is the PayPal implementation of PaymentGateway.
type Gateway struct {
	client      *httpclient.Client
	config      config.PayPalConfig
	mu          sync.RWMutex
	accessToken string
	tokenExpiry time.Time
}

// NewGateway creates a new PayPal payment gateway instance.
func NewGateway(cfg config.PayPalConfig, client *httpclient.Client) *Gateway {
	return &Gateway{client: client, config: cfg}
}

// ProviderName returns the provider identifier.
func (g *Gateway) ProviderName() model.ProviderType {
	return model.ProviderPayPal
}

// CreatePayment creates a new order via PayPal Orders v2 API.
func (g *Gateway) CreatePayment(ctx context.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
	token, err := g.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("paypal auth: %w", err)
	}

	orderReq := mapToPayPalOrderRequest(req)
	url := g.config.BaseURL + "/v2/checkout/orders"
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodPost,
		URL:     url,
		Headers: map[string]string{"Authorization": "Bearer " + token},
		Body:    orderReq,
	})
	if err != nil {
		return nil, fmt.Errorf("paypal create order: %w", err)
	}
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return nil, g.handleErrorResponse(resp)
	}

	var orderResp orderResponse
	if err := httpclient.DecodeJSON(resp.Body, &orderResp); err != nil {
		return nil, fmt.Errorf("paypal decode response: %w", err)
	}
	return mapFromPayPalOrderResponse(&orderResp, req), nil
}

// GetPaymentStatus retrieves the current status of a PayPal order.
func (g *Gateway) GetPaymentStatus(ctx context.Context, paymentID string) (*model.PaymentStatus, error) {
	token, err := g.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("paypal auth: %w", err)
	}

	url := fmt.Sprintf("%s/v2/checkout/orders/%s", g.config.BaseURL, paymentID)
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodGet,
		URL:     url,
		Headers: map[string]string{"Authorization": "Bearer " + token},
	})
	if err != nil {
		return nil, fmt.Errorf("paypal get order status: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("paypal order %s: %w", paymentID, model.ErrPaymentNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, g.handleErrorResponse(resp)
	}

	var orderResp orderResponse
	if err := httpclient.DecodeJSON(resp.Body, &orderResp); err != nil {
		return nil, fmt.Errorf("paypal decode status: %w", err)
	}
	return mapToPayPalPaymentStatus(&orderResp), nil
}

// CancelPayment - PayPal orders expire automatically if not captured.
func (g *Gateway) CancelPayment(ctx context.Context, paymentID string) error {
	return fmt.Errorf("paypal: orders expire automatically: %w", model.ErrUnsupportedPaymentMethod)
}

// HandleWebhook parses an incoming PayPal webhook notification.
func (g *Gateway) HandleWebhook(ctx context.Context, payload []byte, headers map[string]string) (*model.WebhookEvent, error) {
	var webhookPayload map[string]interface{}
	if err := httpclient.DecodeJSON(payload, &webhookPayload); err != nil {
		return nil, fmt.Errorf("paypal parse webhook: %w", err)
	}

	transmissionID := headers["paypal-transmission-id"]
	if transmissionID == "" {
		transmissionID = headers["PAYPAL-TRANSMISSION-ID"]
	}
	if transmissionID == "" {
		return nil, fmt.Errorf("paypal webhook missing transmission ID: %w", model.ErrInvalidWebhookSignature)
	}

	return mapFromPayPalWebhook(webhookPayload), nil
}

// CaptureOrder captures an approved PayPal order to collect funds.
// This is PayPal-specific (not in the PaymentGateway interface).
func (g *Gateway) CaptureOrder(ctx context.Context, orderID string) (*model.PaymentResponse, error) {
	token, err := g.getAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("paypal auth: %w", err)
	}

	url := fmt.Sprintf("%s/v2/checkout/orders/%s/capture", g.config.BaseURL, orderID)
	resp, err := g.client.Do(ctx, &httpclient.Request{
		Method:  http.MethodPost,
		URL:     url,
		Headers: map[string]string{"Authorization": "Bearer " + token, "Content-Type": "application/json"},
	})
	if err != nil {
		return nil, fmt.Errorf("paypal capture: %w", err)
	}
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return nil, g.handleErrorResponse(resp)
	}

	var orderResp orderResponse
	if err := httpclient.DecodeJSON(resp.Body, &orderResp); err != nil {
		return nil, fmt.Errorf("paypal decode capture: %w", err)
	}
	return mapFromPayPalCaptureResponse(&orderResp), nil
}

// getAccessToken retrieves a valid OAuth2 token, refreshing if expired.
//
// OAuth2 Client Credentials Flow:
//  1. Base64 encode client_id:client_secret
//  2. POST /v1/oauth2/token with grant_type=client_credentials
//  3. Cache token until expiry
func (g *Gateway) getAccessToken(ctx context.Context) (string, error) {
	g.mu.RLock()
	if g.accessToken != "" && time.Now().Before(g.tokenExpiry) {
		token := g.accessToken
		g.mu.RUnlock()
		return token, nil
	}
	g.mu.RUnlock()

	g.mu.Lock()
	defer g.mu.Unlock()

	// Double-check after write lock
	if g.accessToken != "" && time.Now().Before(g.tokenExpiry) {
		return g.accessToken, nil
	}

	url := g.config.BaseURL + "/v1/oauth2/token"
	auth := base64.StdEncoding.EncodeToString([]byte(g.config.ClientID + ":" + g.config.ClientSecret))

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return "", fmt.Errorf("paypal create token request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Basic "+auth)
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.URL.RawQuery = "grant_type=client_credentials"

	httpResp, err := (&http.Client{Timeout: 30 * time.Second}).Do(httpReq)
	if err != nil {
		return "", fmt.Errorf("paypal token request: %w", err)
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("paypal token failed status %d: %w", httpResp.StatusCode, model.ErrAuthenticationFailed)
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	buf := make([]byte, 4096)
	n, _ := httpResp.Body.Read(buf)
	if err := httpclient.DecodeJSON(buf[:n], &tokenResp); err != nil {
		return "", fmt.Errorf("paypal decode token: %w", err)
	}

	g.accessToken = tokenResp.AccessToken
	g.tokenExpiry = time.Now().Add(time.Duration(tokenResp.ExpiresIn)*time.Second - 5*time.Minute)
	return g.accessToken, nil
}

func (g *Gateway) handleErrorResponse(resp *httpclient.Response) error {
	var errResp struct {
		Name    string `json:"name"`
		Message string `json:"message"`
	}
	_ = httpclient.DecodeJSON(resp.Body, &errResp)

	providerErr := &model.ProviderError{
		Provider: "paypal", StatusCode: resp.StatusCode,
		Message: errResp.Message, RawBody: string(resp.Body),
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
