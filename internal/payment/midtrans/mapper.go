// Package midtrans - mapper.go handles mapping between unified domain models
// and Midtrans-specific API formats (Snap API and Core API).
//
// Learning Notes:
//   - Midtrans Snap API requires transaction_details and optional enabled_payments
//   - The enabled_payments field controls which payment methods appear on the Snap page
//   - Customer details and item details are optional but recommended
package midtrans

import (
	"strconv"
	"time"

	"github.com/wayanberdyanto/payment-gateway/internal/model"
)

// --- Midtrans API Types (internal to this package) ---

// snapRequest is the Midtrans Snap API request body.
//
// API Reference: https://docs.midtrans.com/reference/request-body-json-parameter
type snapRequest struct {
	TransactionDetails transactionDetails `json:"transaction_details"`
	CustomerDetails    *customerDetails   `json:"customer_details,omitempty"`
	ItemDetails        []itemDetail       `json:"item_details,omitempty"`
	EnabledPayments    []string           `json:"enabled_payments,omitempty"`
	Callbacks          *callbacks         `json:"callbacks,omitempty"`
}

type transactionDetails struct {
	OrderID  string `json:"order_id"`
	GrossAmt int64  `json:"gross_amount"`
}

type customerDetails struct {
	FirstName string           `json:"first_name,omitempty"`
	Email     string           `json:"email,omitempty"`
	Phone     string           `json:"phone,omitempty"`
	BillAddr  *addressDetails  `json:"billing_address,omitempty"`
	ShipAddr  *addressDetails  `json:"shipping_address,omitempty"`
}

type addressDetails struct {
	FirstName   string `json:"first_name,omitempty"`
	Phone       string `json:"phone,omitempty"`
	Address     string `json:"address,omitempty"`
	City        string `json:"city,omitempty"`
	PostalCode  string `json:"postal_code,omitempty"`
	CountryCode string `json:"country_code,omitempty"`
}

type itemDetail struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
	Qty   int    `json:"quantity"`
}

type callbacks struct {
	Finish string `json:"finish,omitempty"`
}

// snapResponse is the Midtrans Snap API response.
type snapResponse struct {
	Token       string   `json:"token"`
	RedirectURL string   `json:"redirect_url"`
	ErrorMsgs   []string `json:"error_messages,omitempty"`
}

// transactionStatusResponse is the Midtrans Core API status response.
//
// Learning Notes - Key Fields:
//   - transaction_status: main status (capture, settlement, pending, deny, cancel, expire, refund)
//   - fraud_status: for credit card (accept, challenge, deny)
//   - payment_type: the payment method used (credit_card, bank_transfer, gopay, etc.)
//   - status_code: HTTP-like status code as string ("200", "201", etc.)
type transactionStatusResponse struct {
	TransactionID     string `json:"transaction_id"`
	OrderID           string `json:"order_id"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	PaymentType       string `json:"payment_type"`
	TransactionTime   string `json:"transaction_time"`
	SettlementTime    string `json:"settlement_time"`
	Currency          string `json:"currency_code"`
	SignatureKey      string `json:"signature_key"`
}

// mapToSnapRequest converts a unified CreatePaymentRequest into a Midtrans
// Snap API request body.
//
// Payment Method Mapping (unified → Midtrans enabled_payments):
//
//	CREDIT_CARD      → ["credit_card"]
//	BANK_TRANSFER    → ["bank_transfer", "echannel"] (echannel = Mandiri Bill)
//	EWALLET          → ["gopay", "shopeepay"]
//	QR_CODE          → ["gopay"] (QRIS via GoPay)
//	CONVENIENCE_STORE → ["cstore"]
//
// If ChannelCode is specified, it maps to specific methods:
//
//	"gopay"       → ["gopay"]
//	"shopeepay"   → ["shopeepay"]
//	"bca"         → ["bca_va"]
//	"bni"         → ["bni_va"]
//	"bri"         → ["bri_va"]
//	"mandiri"     → ["echannel"]
//	"permata"     → ["permata_va"]
//	"alfamart"    → ["alfamart"]
//	"indomaret"   → ["indomaret"]
func mapToSnapRequest(req *model.CreatePaymentRequest) *snapRequest {
	snapReq := &snapRequest{
		TransactionDetails: transactionDetails{
			OrderID:  req.OrderID,
			GrossAmt: req.Amount,
		},
	}

	// Map enabled payments based on payment method
	snapReq.EnabledPayments = mapToEnabledPayments(req.PaymentMethod, req.ChannelCode)

	// Map customer details
	if req.Customer != nil {
		snapReq.CustomerDetails = &customerDetails{
			FirstName: req.Customer.Name,
			Email:     req.Customer.Email,
			Phone:     req.Customer.Phone,
		}
		if req.Customer.Address != "" {
			addr := &addressDetails{
				FirstName:   req.Customer.Name,
				Phone:       req.Customer.Phone,
				Address:     req.Customer.Address,
				City:        req.Customer.City,
				PostalCode:  req.Customer.PostalCode,
				CountryCode: req.Customer.CountryCode,
			}
			snapReq.CustomerDetails.BillAddr = addr
			snapReq.CustomerDetails.ShipAddr = addr
		}
	}

	// Map item details
	if len(req.Items) > 0 {
		snapReq.ItemDetails = make([]itemDetail, len(req.Items))
		for i, item := range req.Items {
			snapReq.ItemDetails[i] = itemDetail{
				ID:    item.ID,
				Name:  item.Name,
				Price: item.Price,
				Qty:   item.Quantity,
			}
		}
	}

	// Set callback URL
	if req.SuccessRedirectURL != "" {
		snapReq.Callbacks = &callbacks{
			Finish: req.SuccessRedirectURL,
		}
	}

	return snapReq
}

// mapToEnabledPayments maps unified payment method and channel to Midtrans enabled_payments list.
func mapToEnabledPayments(method model.PaymentMethodType, channelCode string) []string {
	// If specific channel is requested, use it directly
	if channelCode != "" {
		return mapChannelToMidtrans(channelCode)
	}

	// Otherwise, enable all methods for the payment type
	switch method {
	case model.PaymentMethodCreditCard:
		return []string{"credit_card"}
	case model.PaymentMethodBankTransfer:
		return []string{"bank_transfer", "echannel"}
	case model.PaymentMethodEWallet:
		return []string{"gopay", "shopeepay"}
	case model.PaymentMethodQRCode:
		return []string{"gopay"} // QRIS via GoPay
	case model.PaymentMethodConvStore:
		return []string{"alfamart", "indomaret"}
	default:
		return nil // Enable all payment methods
	}
}

// mapChannelToMidtrans maps a channel code to Midtrans payment type names.
func mapChannelToMidtrans(channel string) []string {
	switch channel {
	case "gopay":
		return []string{"gopay"}
	case "shopeepay":
		return []string{"shopeepay"}
	case "bca":
		return []string{"bca_va"}
	case "bni":
		return []string{"bni_va"}
	case "bri":
		return []string{"bri_va"}
	case "mandiri":
		return []string{"echannel"}
	case "permata":
		return []string{"permata_va"}
	case "alfamart":
		return []string{"alfamart"}
	case "indomaret":
		return []string{"indomaret"}
	default:
		return []string{channel}
	}
}

// mapFromSnapResponse converts a Midtrans Snap API response into a unified PaymentResponse.
func mapFromSnapResponse(resp *snapResponse, req *model.CreatePaymentRequest) *model.PaymentResponse {
	return &model.PaymentResponse{
		PaymentID:     req.OrderID, // Midtrans uses order_id as the transaction identifier
		OrderID:       req.OrderID,
		Status:        model.StatusPending,
		Amount:        req.Amount,
		Currency:      req.Currency,
		Provider:      model.ProviderMidtrans,
		PaymentMethod: req.PaymentMethod,
		RedirectURL:   resp.RedirectURL,
		Token:         resp.Token,
		CreatedAt:     time.Now(),
		RawResponse: map[string]interface{}{
			"token":        resp.Token,
			"redirect_url": resp.RedirectURL,
		},
	}
}

// mapFromTransactionStatus converts a Midtrans transaction status response
// into a unified PaymentStatus.
func mapFromTransactionStatus(resp *transactionStatusResponse) *model.PaymentStatus {
	amount, _ := strconv.ParseInt(resp.GrossAmount, 10, 64)

	status := &model.PaymentStatus{
		PaymentID:     resp.TransactionID,
		OrderID:       resp.OrderID,
		Status:        mapMidtransStatus(resp.TransactionStatus, resp.FraudStatus),
		Amount:        amount,
		Currency:      resp.Currency,
		Provider:      model.ProviderMidtrans,
		PaymentMethod: mapMidtransPaymentType(resp.PaymentType),
		RawResponse: map[string]interface{}{
			"transaction_id":     resp.TransactionID,
			"order_id":           resp.OrderID,
			"transaction_status": resp.TransactionStatus,
			"fraud_status":       resp.FraudStatus,
			"payment_type":       resp.PaymentType,
			"gross_amount":       resp.GrossAmount,
		},
	}

	if resp.SettlementTime != "" {
		t := parseMidtransTime(resp.SettlementTime)
		status.PaidAt = &t
	}

	return status
}

// mapFromMidtransWebhook converts a raw Midtrans webhook notification
// into a unified WebhookEvent.
//
// Learning Notes - Midtrans Notification Structure:
//
//	{
//	  "transaction_status": "settlement",
//	  "order_id": "order-123",
//	  "gross_amount": "100000.00",
//	  "payment_type": "bank_transfer",
//	  "status_code": "200",
//	  "signature_key": "sha512hash...",
//	  "fraud_status": "accept"
//	}
func mapFromMidtransWebhook(payload map[string]interface{}) *model.WebhookEvent {
	event := &model.WebhookEvent{
		Provider:   model.ProviderMidtrans,
		RawPayload: payload,
	}

	transactionStatus, _ := payload["transaction_status"].(string)
	fraudStatus, _ := payload["fraud_status"].(string)

	event.EventType = transactionStatus
	event.Status = mapMidtransStatus(transactionStatus, fraudStatus)

	if orderID, ok := payload["order_id"].(string); ok {
		event.OrderID = orderID
		event.PaymentID = orderID // Midtrans uses order_id as primary reference
	}
	if txID, ok := payload["transaction_id"].(string); ok {
		event.PaymentID = txID
	}

	if grossAmount, ok := payload["gross_amount"].(string); ok {
		amount, _ := strconv.ParseInt(grossAmount, 10, 64)
		event.Amount = amount
	}

	if currency, ok := payload["currency"].(string); ok {
		event.Currency = currency
	}

	if settlementTime, ok := payload["settlement_time"].(string); ok {
		t := parseMidtransTime(settlementTime)
		event.PaidAt = &t
	}

	return event
}

// mapMidtransStatus maps Midtrans transaction_status + fraud_status to unified status.
//
// Midtrans Status Reference:
//
//	capture + accept    → PAID (credit card, immediately captured)
//	capture + challenge → CHALLENGE (needs manual review on Midtrans dashboard)
//	settlement          → PAID (all payment types, funds received)
//	pending             → PENDING (waiting for payment)
//	deny                → FAILED (payment denied)
//	cancel              → CANCELLED (cancelled by merchant or system)
//	expire              → EXPIRED (payment expired, not completed in time)
//	refund              → REFUNDED (refunded by merchant)
//	partial_refund      → REFUNDED (partially refunded)
func mapMidtransStatus(transactionStatus, fraudStatus string) model.PaymentStatusType {
	switch transactionStatus {
	case "capture":
		if fraudStatus == "accept" {
			return model.StatusPaid
		}
		return model.StatusChallenge
	case "settlement":
		return model.StatusPaid
	case "pending":
		return model.StatusPending
	case "deny":
		return model.StatusFailed
	case "cancel":
		return model.StatusCancelled
	case "expire":
		return model.StatusExpired
	case "refund", "partial_refund":
		return model.StatusRefunded
	default:
		return model.StatusPending
	}
}

// mapMidtransPaymentType maps Midtrans payment_type to unified PaymentMethodType.
func mapMidtransPaymentType(paymentType string) model.PaymentMethodType {
	switch paymentType {
	case "credit_card":
		return model.PaymentMethodCreditCard
	case "bank_transfer", "echannel":
		return model.PaymentMethodBankTransfer
	case "gopay", "shopeepay":
		return model.PaymentMethodEWallet
	case "qris":
		return model.PaymentMethodQRCode
	case "cstore", "alfamart", "indomaret":
		return model.PaymentMethodConvStore
	default:
		return model.PaymentMethodType(paymentType)
	}
}

// parseMidtransTime parses Midtrans timestamp format "2006-01-02 15:04:05".
func parseMidtransTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04:05", s)
	if err != nil {
		return time.Now()
	}
	return t
}
