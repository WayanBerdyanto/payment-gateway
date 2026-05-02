// Package xendit - mapper.go handles the mapping between unified domain models
// and Xendit-specific API request/response formats.
//
// Learning Notes:
//   - This file isolates the provider-specific mapping logic
//   - When Xendit changes their API, only this file needs updating
//   - The main xendit.go file stays focused on HTTP communication
package xendit

import (
	"time"

	"github.com/wayanberdyanto/payment-gateway/internal/model"
)

// mapToXenditRequest converts a unified CreatePaymentRequest into a Xendit
// Payment Request API request body.
//
// Mapping Table:
//
//	Unified PaymentMethod     →  Xendit Type
//	─────────────────────────────────────────
//	EWALLET                   →  "EWALLET"
//	VIRTUAL_ACCOUNT           →  "VIRTUAL_ACCOUNT"
//	QR_CODE                   →  "QR_CODE"
//
// Channel Code Examples (Xendit format):
//
//	E-Wallet:   ID_SHOPEEPAY, ID_OVO, ID_DANA, ID_LINKAJA, ID_GOPAY
//	VA:         BCA, BNI, BRI, MANDIRI, PERMATA
//	QR Code:    QRIS
func mapToXenditRequest(req *model.CreatePaymentRequest) *paymentRequestRequest {
	xenditReq := &paymentRequestRequest{
		ReferenceID: req.OrderID,
		Amount:      req.Amount,
		Currency:    req.Currency,
		Description: req.Description,
		PaymentMethod: paymentMethodRequest{
			Type:        mapPaymentMethodType(req.PaymentMethod),
			Reusability: "ONE_TIME_USE",
		},
	}

	// Build channel properties for redirect URLs
	var chanProps *channelProperties
	if req.SuccessRedirectURL != "" || req.FailureRedirectURL != "" {
		chanProps = &channelProperties{
			SuccessReturnURL: req.SuccessRedirectURL,
			FailureReturnURL: req.FailureRedirectURL,
		}
	}
	if req.Customer != nil && chanProps != nil {
		chanProps.CustomerName = req.Customer.Name
	}

	// Set payment method specific fields
	switch req.PaymentMethod {
	case model.PaymentMethodEWallet:
		xenditReq.PaymentMethod.EWallet = &ewalletRequest{
			ChannelCode:       req.ChannelCode,
			ChannelProperties: chanProps,
		}
	case model.PaymentMethodVirtualAcc:
		xenditReq.PaymentMethod.VirtualAcc = &virtualAccRequest{
			ChannelCode:       req.ChannelCode,
			ChannelProperties: chanProps,
		}
	case model.PaymentMethodQRCode:
		xenditReq.PaymentMethod.QRCode = &qrCodeRequest{
			ChannelCode: req.ChannelCode,
		}
	}

	return xenditReq
}

// mapFromXenditResponse converts a Xendit Payment Request API response
// into a unified PaymentResponse.
//
// Learning Notes:
//   - The "actions" array contains URLs for the user to complete payment
//   - For E-Wallets: action URL is a deeplink or redirect URL
//   - For VA: the response contains the virtual account number
//   - For QR: the action URL contains the QR code image
func mapFromXenditResponse(resp *paymentRequestResponse, req *model.CreatePaymentRequest) *model.PaymentResponse {
	createdAt := parseXenditTime(resp.Created)
	result := &model.PaymentResponse{
		PaymentID:     resp.ID,
		OrderID:       resp.ReferenceID,
		Status:        mapXenditStatus(resp.Status),
		Amount:        resp.Amount,
		Currency:      resp.Currency,
		Provider:      model.ProviderXendit,
		PaymentMethod: req.PaymentMethod,
		CreatedAt:     createdAt,
		RawResponse:   structToMap(resp),
	}

	// Extract redirect URL from actions
	for _, action := range resp.Actions {
		if action.Action == "AUTH" || action.Action == "PRESENT_TO_CUSTOMER" {
			result.RedirectURL = action.URL
			break
		}
	}

	// Extract QR code URL
	for _, action := range resp.Actions {
		if action.Action == "QR_CHECKOUT_STRING" || action.Action == "PRESENT_TO_CUSTOMER" {
			if req.PaymentMethod == model.PaymentMethodQRCode {
				result.QRCodeURL = action.URL
			}
		}
	}

	return result
}

// mapToPaymentStatus converts a Xendit response to a unified PaymentStatus.
func mapToPaymentStatus(resp *paymentRequestResponse) *model.PaymentStatus {
	status := &model.PaymentStatus{
		PaymentID:     resp.ID,
		OrderID:       resp.ReferenceID,
		Status:        mapXenditStatus(resp.Status),
		Amount:        resp.Amount,
		Currency:      resp.Currency,
		Provider:      model.ProviderXendit,
		PaymentMethod: mapXenditPaymentMethodType(resp.PaymentMethod.Type),
		RawResponse:   structToMap(resp),
	}

	if status.Status == model.StatusPaid {
		t := parseXenditTime(resp.Updated)
		status.PaidAt = &t
	}

	return status
}

// mapFromXenditWebhook converts a raw Xendit webhook payload into a unified WebhookEvent.
//
// Learning Notes:
//   - Xendit webhook payload structure varies by event type
//   - Common fields: "event", "data.id", "data.reference_id", "data.status"
//   - Event types: "payment.succeeded", "payment.failed", etc.
func mapFromXenditWebhook(payload map[string]interface{}) *model.WebhookEvent {
	event := &model.WebhookEvent{
		Provider:   model.ProviderXendit,
		RawPayload: payload,
	}

	// Extract event type
	if eventType, ok := payload["event"].(string); ok {
		event.EventType = eventType
	}

	// Extract data from the nested "data" object
	if data, ok := payload["data"].(map[string]interface{}); ok {
		if id, ok := data["id"].(string); ok {
			event.PaymentID = id
		}
		if refID, ok := data["reference_id"].(string); ok {
			event.OrderID = refID
		}
		if status, ok := data["status"].(string); ok {
			event.Status = mapXenditStatus(status)
		}
		if amount, ok := data["amount"].(float64); ok {
			event.Amount = int64(amount)
		}
		if currency, ok := data["currency"].(string); ok {
			event.Currency = currency
		}
		if updated, ok := data["updated"].(string); ok {
			t := parseXenditTime(updated)
			event.PaidAt = &t
		}
	}

	return event
}

// mapPaymentMethodType maps unified payment method to Xendit's type string.
func mapPaymentMethodType(method model.PaymentMethodType) string {
	switch method {
	case model.PaymentMethodEWallet:
		return "EWALLET"
	case model.PaymentMethodVirtualAcc:
		return "VIRTUAL_ACCOUNT"
	case model.PaymentMethodQRCode:
		return "QR_CODE"
	case model.PaymentMethodCreditCard:
		return "CARD"
	default:
		return string(method)
	}
}

// mapXenditPaymentMethodType maps Xendit's type string back to unified type.
func mapXenditPaymentMethodType(xenditType string) model.PaymentMethodType {
	switch xenditType {
	case "EWALLET":
		return model.PaymentMethodEWallet
	case "VIRTUAL_ACCOUNT":
		return model.PaymentMethodVirtualAcc
	case "QR_CODE":
		return model.PaymentMethodQRCode
	case "CARD":
		return model.PaymentMethodCreditCard
	default:
		return model.PaymentMethodType(xenditType)
	}
}

// mapXenditStatus maps Xendit status strings to unified PaymentStatusType.
//
// Xendit Status Flow:
//
//	REQUIRES_ACTION → PENDING → SUCCEEDED
//	                           → FAILED
//	                           → EXPIRED
func mapXenditStatus(status string) model.PaymentStatusType {
	switch status {
	case "SUCCEEDED":
		return model.StatusPaid
	case "FAILED":
		return model.StatusFailed
	case "PENDING", "REQUIRES_ACTION":
		return model.StatusPending
	case "EXPIRED":
		return model.StatusExpired
	case "VOIDED":
		return model.StatusCancelled
	default:
		return model.StatusPending
	}
}

// structToMap is a helper to convert a struct to map[string]interface{}
// for storing as RawResponse.
func structToMap(v interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	// Simple approach: use time fields directly
	switch resp := v.(type) {
	case *paymentRequestResponse:
		result["id"] = resp.ID
		result["reference_id"] = resp.ReferenceID
		result["status"] = resp.Status
		result["amount"] = resp.Amount
		result["currency"] = resp.Currency
		result["created"] = resp.Created
		result["updated"] = resp.Updated
		if len(resp.Actions) > 0 {
			actions := make([]map[string]string, len(resp.Actions))
			for i, a := range resp.Actions {
				actions[i] = map[string]string{
					"action": a.Action,
					"url":    a.URL,
					"method": a.Method,
				}
			}
			result["actions"] = actions
		}
	}
	return result
}

// timePtr is a helper to create a pointer to a time.Time value.
func timePtr(t time.Time) *time.Time {
	return &t
}
