package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/pkg/response"
)

// mockPaymentService adalah mock dari PaymentService interface untuk testing.
type mockPaymentService struct {
	createPaymentFn func(c *gin.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error)
	getStatusFn     func(c *gin.Context, provider model.ProviderType, id string) (*model.PaymentStatus, error)
	cancelFn        func(c *gin.Context, provider model.ProviderType, id string) error
	webhookFn       func(c *gin.Context, provider model.ProviderType, payload []byte, headers map[string]string) (*model.WebhookEvent, error)
	listFn          func() []model.ProviderType
}

func (m *mockPaymentService) CreatePayment(c *gin.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
	return m.createPaymentFn(c, req)
}
func (m *mockPaymentService) GetPaymentStatus(c *gin.Context, provider model.ProviderType, id string) (*model.PaymentStatus, error) {
	return m.getStatusFn(c, provider, id)
}
func (m *mockPaymentService) CancelPayment(c *gin.Context, provider model.ProviderType, id string) error {
	return m.cancelFn(c, provider, id)
}
func (m *mockPaymentService) HandleWebhook(c *gin.Context, provider model.ProviderType, payload []byte, headers map[string]string) (*model.WebhookEvent, error) {
	return m.webhookFn(c, provider, payload, headers)
}
func (m *mockPaymentService) ListProviders() []model.ProviderType {
	return m.listFn()
}

// setupTestRouter membuat Gin router untuk testing.
func setupTestRouter(svc PaymentService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	logger := log.New(io.Discard, "", 0)
	h := NewPaymentHandler(svc, logger)
	h.RegisterRoutes(r)
	return r
}

// decodeSuccess membaca response body dan decode sebagai SuccessResponse.
func decodeSuccess(t *testing.T, body []byte) map[string]interface{} {
	t.Helper()
	var resp map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("decode success response: %v", err)
	}
	return resp
}

// decodeError membaca response body dan decode sebagai ErrorResponse.
func decodeError(t *testing.T, body []byte) response.ErrorResponse {
	t.Helper()
	var resp response.ErrorResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	return resp
}

func TestCreatePayment(t *testing.T) {
	tests := []struct {
		name        string
		body        interface{}
		mockFn      func(c *gin.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error)
		wantCode    int
		wantSuccess bool
	}{
		{
			name: "success - returns 201 with success=true",
			body: model.CreatePaymentRequest{
				OrderID: "order-123", Amount: 100000,
				Currency: "IDR", Provider: model.ProviderMidtrans,
				PaymentMethod: model.PaymentMethodBankTransfer,
			},
			mockFn: func(c *gin.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
				return &model.PaymentResponse{PaymentID: "pay-123", Status: model.StatusPending}, nil
			},
			wantCode:    http.StatusCreated,
			wantSuccess: true,
		},
		{
			name:        "invalid body - returns 400 with success=false",
			body:        "not-valid-json",
			mockFn:      nil,
			wantCode:    http.StatusBadRequest,
			wantSuccess: false,
		},
		{
			name: "unsupported provider - returns 400 with success=false",
			body: model.CreatePaymentRequest{
				OrderID: "order-456", Amount: 50000,
				Currency: "IDR", Provider: "unknown",
			},
			mockFn: func(c *gin.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error) {
				return nil, fmt.Errorf("provider %q: %w", req.Provider, model.ErrUnsupportedProvider)
			},
			wantCode:    http.StatusBadRequest,
			wantSuccess: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockPaymentService{}
			if tt.mockFn != nil {
				mock.createPaymentFn = tt.mockFn
			}

			router := setupTestRouter(mock)
			bodyBytes, _ := json.Marshal(tt.body)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/payments", bytes.NewReader(bodyBytes))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Errorf("status code = %d, want %d (body: %s)", w.Code, tt.wantCode, w.Body.String())
			}

			// Verifikasi field "success" di response body
			var resp map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if resp["success"] != tt.wantSuccess {
				t.Errorf("success = %v, want %v", resp["success"], tt.wantSuccess)
			}
		})
	}
}

func TestGetPaymentStatus(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		id       string
		mockFn   func(c *gin.Context, provider model.ProviderType, id string) (*model.PaymentStatus, error)
		wantCode int
	}{
		{
			name:     "success",
			provider: "midtrans", id: "pay-123",
			mockFn: func(c *gin.Context, provider model.ProviderType, id string) (*model.PaymentStatus, error) {
				return &model.PaymentStatus{PaymentID: id, Status: model.StatusPaid}, nil
			},
			wantCode: http.StatusOK,
		},
		{
			name:     "not found - returns 404",
			provider: "xendit", id: "pay-nope",
			mockFn: func(c *gin.Context, provider model.ProviderType, id string) (*model.PaymentStatus, error) {
				return nil, model.ErrPaymentNotFound
			},
			wantCode: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockPaymentService{getStatusFn: tt.mockFn}
			router := setupTestRouter(mock)

			path := "/api/v1/payments/" + tt.provider + "/" + tt.id + "/status"
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Errorf("status code = %d, want %d", w.Code, tt.wantCode)
			}

			// Verifikasi struktur response
			if w.Code == http.StatusOK {
				resp := decodeSuccess(t, w.Body.Bytes())
				if resp["success"] != true {
					t.Error("expected success=true")
				}
			} else {
				resp := decodeError(t, w.Body.Bytes())
				if resp.Success {
					t.Error("expected success=false")
				}
				if resp.Error.Code != tt.wantCode {
					t.Errorf("error.code = %d, want %d", resp.Error.Code, tt.wantCode)
				}
			}
		})
	}
}

func TestHealthCheck(t *testing.T) {
	router := setupTestRouter(&mockPaymentService{})
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	resp := decodeSuccess(t, w.Body.Bytes())
	if resp["success"] != true {
		t.Error("expected success=true")
	}
}

func TestHandleServiceError_AllDomainErrors(t *testing.T) {
	tests := []struct {
		err      error
		wantCode int
	}{
		{model.ErrPaymentNotFound, http.StatusNotFound},
		{model.ErrInvalidRequest, http.StatusBadRequest},
		{model.ErrUnsupportedProvider, http.StatusBadRequest},
		{model.ErrUnsupportedPaymentMethod, http.StatusBadRequest},
		{model.ErrInvalidWebhookSignature, http.StatusUnauthorized},
		{model.ErrAuthenticationFailed, http.StatusUnauthorized},
		{model.ErrRateLimited, http.StatusTooManyRequests},
		{model.ErrPaymentAlreadyPaid, http.StatusConflict},
		{model.ErrPaymentExpired, http.StatusGone},
	}

	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			capturedErr := tt.err
			mock := &mockPaymentService{
				getStatusFn: func(c *gin.Context, provider model.ProviderType, id string) (*model.PaymentStatus, error) {
					return nil, capturedErr
				},
			}
			router := setupTestRouter(mock)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/payments/midtrans/pay-123/status", nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantCode {
				t.Errorf("error %q: status = %d, want %d", tt.err, w.Code, tt.wantCode)
			}

			// Verifikasi bahwa error response selalu punya success=false
			resp := decodeError(t, w.Body.Bytes())
			if resp.Success {
				t.Error("error response must have success=false")
			}
			if resp.Error.Code != tt.wantCode {
				t.Errorf("error.code = %d, want %d", resp.Error.Code, tt.wantCode)
			}
			if resp.Error.Message == "" {
				t.Error("error.message must not be empty")
			}
		})
	}
}

func TestListProviders(t *testing.T) {
	mock := &mockPaymentService{
		listFn: func() []model.ProviderType {
			return []model.ProviderType{model.ProviderXendit, model.ProviderMidtrans}
		},
	}
	router := setupTestRouter(mock)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/providers", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status code = %d, want %d", w.Code, http.StatusOK)
	}

	// Verifikasi menggunakan ListResponse structure
	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp["success"] != true {
		t.Error("expected success=true")
	}
	// Verifikasi meta.total
	if meta, ok := resp["meta"].(map[string]interface{}); ok {
		if total, ok := meta["total"].(float64); !ok || total != 2 {
			t.Errorf("meta.total = %v, want 2", meta["total"])
		}
	}
}
