// Package handler provides HTTP handlers for the payment gateway REST API.
// Uses standard net/http (no framework) for maximum learning value.
package handler

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/internal/service"
)

// PaymentHandler handles HTTP requests for payment operations.
type PaymentHandler struct {
	service *service.PaymentService
	logger  *log.Logger
}

// NewPaymentHandler creates a new payment handler.
func NewPaymentHandler(svc *service.PaymentService, logger *log.Logger) *PaymentHandler {
	return &PaymentHandler{service: svc, logger: logger}
}

// RegisterRoutes registers all payment routes on the given mux.
func (h *PaymentHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/payments", h.CreatePayment)
	mux.HandleFunc("GET /api/v1/payments/{provider}/{id}/status", h.GetPaymentStatus)
	mux.HandleFunc("POST /api/v1/payments/{provider}/{id}/cancel", h.CancelPayment)
	mux.HandleFunc("POST /api/v1/webhooks/{provider}", h.HandleWebhook)
	mux.HandleFunc("GET /api/v1/providers", h.ListProviders)
	mux.HandleFunc("GET /health", h.HealthCheck)
}

// CreatePayment handles POST /api/v1/payments
func (h *PaymentHandler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	var req model.CreatePaymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	resp, err := h.service.CreatePayment(r.Context(), &req)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	h.writeJSON(w, http.StatusCreated, resp)
}

// GetPaymentStatus handles GET /api/v1/payments/{provider}/{id}/status
func (h *PaymentHandler) GetPaymentStatus(w http.ResponseWriter, r *http.Request) {
	provider := model.ProviderType(r.PathValue("provider"))
	paymentID := r.PathValue("id")

	status, err := h.service.GetPaymentStatus(r.Context(), provider, paymentID)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	h.writeJSON(w, http.StatusOK, status)
}

// CancelPayment handles POST /api/v1/payments/{provider}/{id}/cancel
func (h *PaymentHandler) CancelPayment(w http.ResponseWriter, r *http.Request) {
	provider := model.ProviderType(r.PathValue("provider"))
	paymentID := r.PathValue("id")

	if err := h.service.CancelPayment(r.Context(), provider, paymentID); err != nil {
		h.handleServiceError(w, err)
		return
	}

	h.writeJSON(w, http.StatusOK, map[string]string{"message": "payment cancelled"})
}

// HandleWebhook handles POST /api/v1/webhooks/{provider}
func (h *PaymentHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	provider := model.ProviderType(r.PathValue("provider"))

	payload, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}

	// Collect headers for signature verification
	headers := make(map[string]string)
	for key, values := range r.Header {
		if len(values) > 0 {
			headers[key] = values[0]
			headers[strings.ToLower(key)] = values[0]
		}
	}

	event, err := h.service.HandleWebhook(r.Context(), provider, payload, headers)
	if err != nil {
		h.handleServiceError(w, err)
		return
	}

	h.writeJSON(w, http.StatusOK, event)
}

// ListProviders handles GET /api/v1/providers
func (h *PaymentHandler) ListProviders(w http.ResponseWriter, r *http.Request) {
	providers := h.service.ListProviders()
	h.writeJSON(w, http.StatusOK, map[string]interface{}{
		"providers": providers,
	})
}

// HealthCheck handles GET /health
func (h *PaymentHandler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
	})
}

// --- Response Helpers ---

type errorResponse struct {
	Error   string `json:"error"`
	Code    int    `json:"code"`
}

func (h *PaymentHandler) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.Printf("[handler] failed to encode response: %v", err)
	}
}

func (h *PaymentHandler) writeError(w http.ResponseWriter, status int, message string) {
	h.writeJSON(w, status, errorResponse{Error: message, Code: status})
}

func (h *PaymentHandler) handleServiceError(w http.ResponseWriter, err error) {
	switch {
	case containsError(err, model.ErrPaymentNotFound):
		h.writeError(w, http.StatusNotFound, err.Error())
	case containsError(err, model.ErrInvalidRequest):
		h.writeError(w, http.StatusBadRequest, err.Error())
	case containsError(err, model.ErrUnsupportedProvider):
		h.writeError(w, http.StatusBadRequest, err.Error())
	case containsError(err, model.ErrInvalidWebhookSignature):
		h.writeError(w, http.StatusUnauthorized, err.Error())
	case containsError(err, model.ErrAuthenticationFailed):
		h.writeError(w, http.StatusUnauthorized, err.Error())
	case containsError(err, model.ErrRateLimited):
		h.writeError(w, http.StatusTooManyRequests, err.Error())
	default:
		h.logger.Printf("[handler] internal error: %v", err)
		h.writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

// containsError checks if err's chain contains target using string matching
// as a fallback since errors.Is may not work across wrapped ProviderErrors.
func containsError(err, target error) bool {
	if err == nil {
		return false
	}
	return strings.Contains(err.Error(), target.Error())
}
