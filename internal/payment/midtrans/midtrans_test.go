package midtrans

import (
	"context"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wayanberdyanto/payment-gateway/internal/config"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/pkg/httpclient"
)

func TestCreatePayment(t *testing.T) {
	tests := []struct {
		name         string
		request      *model.CreatePaymentRequest
		serverStatus int
		serverBody   string
		wantErr      bool
	}{
		{
			name: "successful snap transaction",
			request: &model.CreatePaymentRequest{
				OrderID:       "order-123",
				Amount:        200000,
				Currency:      "IDR",
				Provider:      model.ProviderMidtrans,
				PaymentMethod: model.PaymentMethodBankTransfer,
			},
			serverStatus: http.StatusCreated,
			serverBody:   `{"token":"snap-token-123","redirect_url":"https://app.sandbox.midtrans.com/snap/v3/redirection/snap-token-123"}`,
			wantErr:      false,
		},
		{
			name: "unauthorized error",
			request: &model.CreatePaymentRequest{
				OrderID:  "order-456",
				Amount:   100000,
				Currency: "IDR",
				Provider: model.ProviderMidtrans,
			},
			serverStatus: http.StatusUnauthorized,
			serverBody:   `{"status_message":"unauthorized"}`,
			wantErr:      true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") == "" {
					t.Error("expected Authorization header")
				}
				w.WriteHeader(tt.serverStatus)
				if _, err := w.Write([]byte(tt.serverBody)); err != nil {
					t.Fatalf("write response: %v", err)
				}
			}))
			defer server.Close()

			gw := NewGateway(
				config.MidtransConfig{
					ServerKey: "test-server-key",
					SnapURL:   server.URL,
					BaseURL:   server.URL,
				},
				httpclient.New(httpclient.WithMaxRetries(0)),
			)

			resp, err := gw.CreatePayment(context.Background(), tt.request)
			if (err != nil) != tt.wantErr {
				t.Fatalf("CreatePayment() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if resp.Token == "" {
					t.Error("expected non-empty token")
				}
				if resp.RedirectURL == "" {
					t.Error("expected non-empty redirect_url")
				}
			}
		})
	}
}

func TestHandleWebhook(t *testing.T) {
	serverKey := "test-server-key"

	// Compute valid signature: SHA512(order_id + status_code + gross_amount + server_key)
	input := "order-123" + "200" + "100000.00" + serverKey
	validSignature := fmt.Sprintf("%x", sha512.Sum512([]byte(input)))

	tests := []struct {
		name       string
		payload    map[string]interface{}
		wantErr    bool
		wantStatus model.PaymentStatusType
	}{
		{
			name: "valid settlement webhook",
			payload: map[string]interface{}{
				"order_id":           "order-123",
				"status_code":        "200",
				"gross_amount":       "100000.00",
				"transaction_status": "settlement",
				"fraud_status":       "accept",
				"payment_type":       "bank_transfer",
				"signature_key":      validSignature,
			},
			wantErr:    false,
			wantStatus: model.StatusPaid,
		},
		{
			name: "invalid signature",
			payload: map[string]interface{}{
				"order_id":           "order-123",
				"status_code":        "200",
				"gross_amount":       "100000.00",
				"transaction_status": "settlement",
				"signature_key":      "invalid-signature",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gw := NewGateway(
				config.MidtransConfig{ServerKey: serverKey},
				httpclient.New(),
			)

			payload, err := json.Marshal(tt.payload)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}

			event, err := gw.HandleWebhook(context.Background(), payload, nil)
			if (err != nil) != tt.wantErr {
				t.Fatalf("HandleWebhook() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && event.Status != tt.wantStatus {
				t.Errorf("status = %v, want %v", event.Status, tt.wantStatus)
			}
		})
	}
}

func TestMapMidtransStatus(t *testing.T) {
	tests := []struct {
		transactionStatus string
		fraudStatus       string
		want              model.PaymentStatusType
	}{
		{"settlement", "", model.StatusPaid},
		{"capture", "accept", model.StatusPaid},
		{"capture", "challenge", model.StatusChallenge},
		{"pending", "", model.StatusPending},
		{"deny", "", model.StatusFailed},
		{"cancel", "", model.StatusCancelled},
		{"expire", "", model.StatusExpired},
		{"refund", "", model.StatusRefunded},
	}

	for _, tt := range tests {
		name := tt.transactionStatus
		if tt.fraudStatus != "" {
			name += "_" + tt.fraudStatus
		}
		t.Run(name, func(t *testing.T) {
			got := mapMidtransStatus(tt.transactionStatus, tt.fraudStatus)
			if got != tt.want {
				t.Errorf("mapMidtransStatus(%q, %q) = %v, want %v",
					tt.transactionStatus, tt.fraudStatus, got, tt.want)
			}
		})
	}
}
