package xendit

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

func TestCreatePayment(t *testing.T) {
	tests := []struct {
		name           string
		request        *model.CreatePaymentRequest
		serverResponse paymentRequestResponse
		serverStatus   int
		wantErr        bool
		wantStatus     model.PaymentStatusType
	}{
		{
			name: "successful ewallet payment",
			request: &model.CreatePaymentRequest{
				OrderID:       "order-123",
				Amount:        100000,
				Currency:      "IDR",
				Provider:      model.ProviderXendit,
				PaymentMethod: model.PaymentMethodEWallet,
				ChannelCode:   "ID_SHOPEEPAY",
			},
			serverResponse: paymentRequestResponse{
				ID:          "pr_123",
				ReferenceID: "order-123",
				Status:      "PENDING",
				Amount:      100000,
				Currency:    "IDR",
				Created:     "2024-01-01T00:00:00Z",
				Actions: []actionResponse{
					{Action: "AUTH", URL: "https://pay.xendit.co/xxx"},
				},
			},
			serverStatus: http.StatusCreated,
			wantErr:      false,
			wantStatus:   model.StatusPending,
		},
		{
			name: "server error returns error",
			request: &model.CreatePaymentRequest{
				OrderID:       "order-456",
				Amount:        50000,
				Currency:      "IDR",
				Provider:      model.ProviderXendit,
				PaymentMethod: model.PaymentMethodEWallet,
				ChannelCode:   "ID_OVO",
			},
			serverStatus: http.StatusUnauthorized,
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setup mock server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Verify auth header is present
				if r.Header.Get("Authorization") == "" {
					t.Error("expected Authorization header")
				}

				w.WriteHeader(tt.serverStatus)
				if tt.serverStatus < 400 {
					if err := json.NewEncoder(w).Encode(tt.serverResponse); err != nil {
						t.Fatalf("encode response: %v", err)
					}
				} else {
					if _, err := w.Write([]byte(`{"error_code":"API_ERROR","message":"test error"}`)); err != nil {
						t.Fatalf("write error: %v", err)
					}
				}
			}))
			defer server.Close()

			gw := NewGateway(
				config.XenditConfig{
					APIKey:  "test-key",
					BaseURL: server.URL,
				},
				httpclient.New(httpclient.WithMaxRetries(0)),
			)

			resp, err := gw.CreatePayment(context.Background(), tt.request)
			if (err != nil) != tt.wantErr {
				t.Fatalf("CreatePayment() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if resp.Status != tt.wantStatus {
					t.Errorf("status = %v, want %v", resp.Status, tt.wantStatus)
				}
				if resp.PaymentID != tt.serverResponse.ID {
					t.Errorf("payment_id = %v, want %v", resp.PaymentID, tt.serverResponse.ID)
				}
			}
		})
	}
}

func TestHandleWebhook(t *testing.T) {
	tests := []struct {
		name       string
		token      string
		payload    map[string]interface{}
		wantErr    bool
		wantStatus model.PaymentStatusType
	}{
		{
			name:  "valid webhook",
			token: "test-callback-token",
			payload: map[string]interface{}{
				"event": "payment.succeeded",
				"data": map[string]interface{}{
					"id":           "pr_123",
					"reference_id": "order-123",
					"status":       "SUCCEEDED",
					"amount":       float64(100000),
					"currency":     "IDR",
					"updated":      "2024-01-01T01:00:00Z",
				},
			},
			wantErr:    false,
			wantStatus: model.StatusPaid,
		},
		{
			name:  "invalid token",
			token: "wrong-token",
			payload: map[string]interface{}{
				"event": "payment.succeeded",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gw := NewGateway(
				config.XenditConfig{
					APIKey:        "test-key",
					CallbackToken: "test-callback-token",
				},
				httpclient.New(),
			)

			payload, err := json.Marshal(tt.payload)
			if err != nil {
				t.Fatalf("marshal payload: %v", err)
			}

			headers := map[string]string{
				"x-callback-token": tt.token,
			}

			event, err := gw.HandleWebhook(context.Background(), payload, headers)
			if (err != nil) != tt.wantErr {
				t.Fatalf("HandleWebhook() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && event.Status != tt.wantStatus {
				t.Errorf("status = %v, want %v", event.Status, tt.wantStatus)
			}
		})
	}
}

func TestProviderName(t *testing.T) {
	gw := NewGateway(config.XenditConfig{}, httpclient.New())
	if gw.ProviderName() != model.ProviderXendit {
		t.Errorf("ProviderName() = %v, want %v", gw.ProviderName(), model.ProviderXendit)
	}
}
