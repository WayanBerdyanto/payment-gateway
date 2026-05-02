// Package paypal - mapper.go handles mapping between unified domain models
// and PayPal Orders v2 API request/response formats.
package paypal

import (
	"fmt"
	"time"

	"github.com/wayanberdyanto/payment-gateway/internal/model"
)

// --- PayPal API Types ---

// orderRequest is the PayPal Create Order request body.
type orderRequest struct {
	Intent        string         `json:"intent"`
	PurchaseUnits []purchaseUnit `json:"purchase_units"`
	AppContext    *appContext    `json:"application_context,omitempty"`
}

type purchaseUnit struct {
	ReferenceID string  `json:"reference_id,omitempty"`
	Description string  `json:"description,omitempty"`
	Amount      amount  `json:"amount"`
	Items       []item  `json:"items,omitempty"`
}

type amount struct {
	CurrencyCode string         `json:"currency_code"`
	Value        string         `json:"value"`
	Breakdown    *breakdown     `json:"breakdown,omitempty"`
}

type breakdown struct {
	ItemTotal *amount `json:"item_total,omitempty"`
}

type item struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Quantity    string `json:"quantity"`
	UnitAmount  amount `json:"unit_amount"`
}

type appContext struct {
	ReturnURL string `json:"return_url,omitempty"`
	CancelURL string `json:"cancel_url,omitempty"`
}

// orderResponse is the PayPal Order API response.
type orderResponse struct {
	ID            string         `json:"id"`
	Status        string         `json:"status"`
	Links         []linkResponse `json:"links"`
	PurchaseUnits []struct {
		ReferenceID string `json:"reference_id"`
		Amount      struct {
			CurrencyCode string `json:"currency_code"`
			Value        string `json:"value"`
		} `json:"amount"`
		Payments *struct {
			Captures []struct {
				ID     string `json:"id"`
				Status string `json:"status"`
				Amount struct {
					CurrencyCode string `json:"currency_code"`
					Value        string `json:"value"`
				} `json:"amount"`
				CreateTime string `json:"create_time"`
			} `json:"captures"`
		} `json:"payments"`
	} `json:"purchase_units"`
	CreateTime string `json:"create_time"`
	UpdateTime string `json:"update_time"`
}

type linkResponse struct {
	Href   string `json:"href"`
	Rel    string `json:"rel"`
	Method string `json:"method"`
}

// mapToPayPalOrderRequest converts a unified request to PayPal format.
func mapToPayPalOrderRequest(req *model.CreatePaymentRequest) *orderRequest {
	// PayPal uses string amounts like "100.00"
	amountStr := formatPayPalAmount(req.Amount, req.Currency)

	orderReq := &orderRequest{
		Intent: "CAPTURE",
		PurchaseUnits: []purchaseUnit{
			{
				ReferenceID: req.OrderID,
				Description: req.Description,
				Amount: amount{
					CurrencyCode: req.Currency,
					Value:        amountStr,
				},
			},
		},
	}

	// Map items if present
	if len(req.Items) > 0 {
		items := make([]item, len(req.Items))
		for i, it := range req.Items {
			items[i] = item{
				Name:     it.Name,
				Quantity: fmt.Sprintf("%d", it.Quantity),
				UnitAmount: amount{
					CurrencyCode: req.Currency,
					Value:        formatPayPalAmount(it.Price, req.Currency),
				},
			}
		}
		orderReq.PurchaseUnits[0].Items = items
	}

	// Set redirect URLs
	if req.SuccessRedirectURL != "" || req.FailureRedirectURL != "" {
		orderReq.AppContext = &appContext{
			ReturnURL: req.SuccessRedirectURL,
			CancelURL: req.FailureRedirectURL,
		}
	}

	return orderReq
}

// mapFromPayPalOrderResponse converts a PayPal response to unified format.
func mapFromPayPalOrderResponse(resp *orderResponse, req *model.CreatePaymentRequest) *model.PaymentResponse {
	result := &model.PaymentResponse{
		PaymentID:     resp.ID,
		OrderID:       req.OrderID,
		Status:        mapPayPalStatus(resp.Status),
		Amount:        req.Amount,
		Currency:      req.Currency,
		Provider:      model.ProviderPayPal,
		PaymentMethod: model.PaymentMethodPayPal,
		CreatedAt:     parsePayPalTime(resp.CreateTime),
		RawResponse: map[string]interface{}{
			"id":     resp.ID,
			"status": resp.Status,
		},
	}

	// Extract approval URL from links
	for _, link := range resp.Links {
		if link.Rel == "approve" {
			result.RedirectURL = link.Href
			break
		}
	}

	return result
}

// mapToPayPalPaymentStatus converts a PayPal order response to unified status.
func mapToPayPalPaymentStatus(resp *orderResponse) *model.PaymentStatus {
	status := &model.PaymentStatus{
		PaymentID:     resp.ID,
		Status:        mapPayPalStatus(resp.Status),
		Provider:      model.ProviderPayPal,
		PaymentMethod: model.PaymentMethodPayPal,
		RawResponse: map[string]interface{}{
			"id":     resp.ID,
			"status": resp.Status,
		},
	}

	if len(resp.PurchaseUnits) > 0 {
		pu := resp.PurchaseUnits[0]
		status.OrderID = pu.ReferenceID
		status.Currency = pu.Amount.CurrencyCode
		status.Amount = parsePayPalAmount(pu.Amount.Value)
	}

	if status.Status == model.StatusPaid {
		t := parsePayPalTime(resp.UpdateTime)
		status.PaidAt = &t
	}

	return status
}

// mapFromPayPalCaptureResponse converts a capture response to unified format.
func mapFromPayPalCaptureResponse(resp *orderResponse) *model.PaymentResponse {
	result := &model.PaymentResponse{
		PaymentID:     resp.ID,
		Status:        mapPayPalStatus(resp.Status),
		Provider:      model.ProviderPayPal,
		PaymentMethod: model.PaymentMethodPayPal,
		CreatedAt:     parsePayPalTime(resp.CreateTime),
		RawResponse: map[string]interface{}{
			"id":     resp.ID,
			"status": resp.Status,
		},
	}

	if len(resp.PurchaseUnits) > 0 {
		pu := resp.PurchaseUnits[0]
		result.OrderID = pu.ReferenceID
		result.Currency = pu.Amount.CurrencyCode
		result.Amount = parsePayPalAmount(pu.Amount.Value)
	}

	return result
}

// mapFromPayPalWebhook converts a PayPal webhook payload to unified event.
func mapFromPayPalWebhook(payload map[string]interface{}) *model.WebhookEvent {
	event := &model.WebhookEvent{
		Provider:   model.ProviderPayPal,
		RawPayload: payload,
	}

	if eventType, ok := payload["event_type"].(string); ok {
		event.EventType = eventType
	}

	if resource, ok := payload["resource"].(map[string]interface{}); ok {
		if id, ok := resource["id"].(string); ok {
			event.PaymentID = id
		}
		if status, ok := resource["status"].(string); ok {
			event.Status = mapPayPalStatus(status)
		}
	}

	return event
}

// mapPayPalStatus maps PayPal order status to unified status.
//
// PayPal Order Statuses:
//   CREATED    → buyer hasn't approved yet
//   APPROVED   → buyer approved, ready for capture
//   COMPLETED  → payment captured successfully
//   VOIDED     → order voided
func mapPayPalStatus(status string) model.PaymentStatusType {
	switch status {
	case "COMPLETED":
		return model.StatusPaid
	case "CREATED", "SAVED", "PAYER_ACTION_REQUIRED":
		return model.StatusPending
	case "APPROVED":
		return model.StatusPending // Still needs capture
	case "VOIDED":
		return model.StatusCancelled
	default:
		return model.StatusPending
	}
}

// formatPayPalAmount converts amount (in smallest currency unit) to PayPal format.
// For IDR: 100000 → "100000.00", For USD: 1000 (cents) → "10.00"
func formatPayPalAmount(amount int64, currency string) string {
	switch currency {
	case "IDR", "JPY", "KRW": // Zero-decimal currencies
		return fmt.Sprintf("%d.00", amount)
	default: // Two-decimal currencies (USD, EUR, etc.)
		return fmt.Sprintf("%.2f", float64(amount)/100)
	}
}

// parsePayPalAmount converts PayPal amount string back to int64.
func parsePayPalAmount(value string) int64 {
	var result float64
	fmt.Sscanf(value, "%f", &result)
	return int64(result)
}

// parsePayPalTime parses PayPal's ISO 8601 timestamp.
func parsePayPalTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Now()
	}
	return t
}
