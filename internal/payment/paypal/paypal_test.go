package paypal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wayanberdyanto/payment-gateway/internal/config"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/pkg/httpclient"
)

func newTestGateway(serverURL string) *Gateway {
	return NewGateway(
		config.PayPalConfig{
			ClientID:     "test-client-id",
			ClientSecret: "test-secret",
			BaseURL:      serverURL,
		},
		httpclient.New(httpclient.WithMaxRetries(0)),
	)
}

func TestCreatePayment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/oauth2/token":
			w.Header().Set("Content-Type", "application/json")
			resp := `{"access_token":"test-token","token_type":"Bearer","expires_in":32400}`
			if _, err := w.Write([]byte(resp)); err != nil {
				t.Fatalf("write token: %v", err)
			}
		case "/v2/checkout/orders":
			w.WriteHeader(http.StatusCreated)
			resp := orderResponse{
				ID:     "PAYPAL-ORDER-123",
				Status: "CREATED",
				Links: []linkResponse{
					{Href: "https://www.sandbox.paypal.com/checkoutnow?token=xxx", Rel: "approve"},
				},
				CreateTime: "2024-01-01T00:00:00Z",
			}
			if err := json.NewEncoder(w).Encode(resp); err != nil {
				t.Fatalf("encode: %v", err)
			}
		}
	}))
	defer server.Close()

	gw := newTestGateway(server.URL)
	resp, err := gw.CreatePayment(context.Background(), &model.CreatePaymentRequest{
		OrderID:       "order-123",
		Amount:        10000,
		Currency:      "USD",
		Provider:      model.ProviderPayPal,
		PaymentMethod: model.PaymentMethodPayPal,
	})
	if err != nil {
		t.Fatalf("CreatePayment() error = %v", err)
	}
	if resp.PaymentID != "PAYPAL-ORDER-123" {
		t.Errorf("payment_id = %v, want PAYPAL-ORDER-123", resp.PaymentID)
	}
	if resp.RedirectURL == "" {
		t.Error("expected non-empty redirect_url")
	}
}

func TestHandleWebhook(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		payload map[string]interface{}
		wantErr bool
	}{
		{
			name: "valid webhook",
			headers: map[string]string{
				"paypal-transmission-id": "test-id",
			},
			payload: map[string]interface{}{
				"event_type": "CHECKOUT.ORDER.COMPLETED",
				"resource": map[string]interface{}{
					"id":     "ORDER-123",
					"status": "COMPLETED",
				},
			},
			wantErr: false,
		},
		{
			name:    "missing transmission id",
			headers: map[string]string{},
			payload: map[string]interface{}{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gw := newTestGateway("")
			payload, _ := json.Marshal(tt.payload)

			event, err := gw.HandleWebhook(context.Background(), payload, tt.headers)
			if (err != nil) != tt.wantErr {
				t.Fatalf("HandleWebhook() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && event.Status != model.StatusPaid {
				t.Errorf("status = %v, want PAID", event.Status)
			}
		})
	}
}

func TestMapPayPalStatus(t *testing.T) {
	tests := []struct {
		input string
		want  model.PaymentStatusType
	}{
		{"COMPLETED", model.StatusPaid},
		{"CREATED", model.StatusPending},
		{"APPROVED", model.StatusPending},
		{"VOIDED", model.StatusCancelled},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := mapPayPalStatus(tt.input)
			if got != tt.want {
				t.Errorf("mapPayPalStatus(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestFormatPayPalAmount(t *testing.T) {
	tests := []struct {
		amount   int64
		currency string
		want     string
	}{
		{100000, "IDR", "100000.00"},
		{1000, "USD", "10.00"},
		{9999, "EUR", "99.99"},
	}

	for _, tt := range tests {
		t.Run(tt.currency, func(t *testing.T) {
			got := formatPayPalAmount(tt.amount, tt.currency)
			if got != tt.want {
				t.Errorf("formatPayPalAmount(%d, %q) = %q, want %q",
					tt.amount, tt.currency, got, tt.want)
			}
		})
	}
}
