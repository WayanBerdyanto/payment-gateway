# Payment Gateway - Arsitektur Modular Golang

Sistem payment gateway modular sebagai referensi pembelajaran. Menggunakan **Strategy Pattern** + **Interface-driven design** agar setiap provider (Xendit, Midtrans, PayPal) bisa di-swap tanpa mengubah business logic.

## Arsitektur Overview

```mermaid
graph TD
    A[cmd/server/main.go] --> B[internal/config]
    A --> C[internal/handler]
    C --> D[internal/service]
    D --> E[internal/payment]
    E --> F[payment/xendit]
    E --> G[payment/midtrans]
    E --> H[payment/paypal]
    D --> I[internal/model]
    C --> I
    E --> J[pkg/httpclient]
    style E fill:#f9a825,stroke:#333
    style F fill:#4caf50,stroke:#333
    style G fill:#2196f3,stroke:#333
    style H fill:#1565c0,stroke:#333
```

> [!IMPORTANT]
> **Design Philosophy**: Setiap payment provider diimplementasikan sebagai **module terpisah** yang memenuhi interface `PaymentGateway`. Ketika ada project baru, tinggal baca logic di masing-masing module tanpa perlu memahami keseluruhan sistem.

## Proposed Changes

### Project Structure

```
payment-gateway/
├── cmd/
│   └── server/
│       └── main.go                    # Entry point, DI wiring
├── internal/
│   ├── config/
│   │   └── config.go                 # App & provider config
│   ├── handler/
│   │   └── payment.go                # HTTP handlers (REST API)
│   ├── model/
│   │   ├── payment.go                # Domain models (Order, Transaction)
│   │   └── errors.go                 # Domain errors
│   ├── service/
│   │   └── payment.go                # Business logic, orchestration
│   └── payment/
│       ├── gateway.go                # Core interface: PaymentGateway
│       ├── factory.go                # Factory: provider name → implementation
│       ├── xendit/
│       │   ├── xendit.go             # Xendit implementation
│       │   ├── mapper.go             # Request/Response mapping
│       │   └── xendit_test.go        # Tests
│       ├── midtrans/
│       │   ├── midtrans.go           # Midtrans implementation (Snap + CoreAPI)
│       │   ├── mapper.go             # Request/Response mapping
│       │   └── midtrans_test.go      # Tests
│       └── paypal/
│           ├── paypal.go             # PayPal implementation (Orders v2)
│           ├── mapper.go             # Request/Response mapping
│           └── paypal_test.go        # Tests
├── pkg/
│   └── httpclient/
│       └── client.go                 # Reusable HTTP client with retry & timeout
├── .env.example                       # Environment variables template
├── .golangci.yml                      # Linter config
├── go.mod
├── Makefile
└── README.md
```

---

### Core Interface - Payment Gateway Contract

#### [NEW] [gateway.go](file:///Users/wayanberdyanto/Documents/payment-gateway/internal/payment/gateway.go)

Ini adalah **inti dari arsitektur**. Semua provider harus implement interface ini:

```go
type PaymentGateway interface {
    CreatePayment(ctx context.Context, req *model.CreatePaymentRequest) (*model.PaymentResponse, error)
    GetPaymentStatus(ctx context.Context, paymentID string) (*model.PaymentStatus, error)
    CancelPayment(ctx context.Context, paymentID string) error
    HandleWebhook(ctx context.Context, payload []byte, headers map[string]string) (*model.WebhookEvent, error)
}
```

**Mengapa interface ini penting untuk learning:**
- `CreatePayment` — Pelajari bagaimana setiap provider membuat transaksi (Xendit: Payment Request API, Midtrans: Snap/CoreAPI, PayPal: Orders v2)
- `GetPaymentStatus` — Pelajari polling status transaksi per provider
- `CancelPayment` — Pelajari mekanisme pembatalan
- `HandleWebhook` — Pelajari verifikasi signature & parsing callback dari masing-masing provider

---

### Domain Models

#### [NEW] [payment.go](file:///Users/wayanberdyanto/Documents/payment-gateway/internal/model/payment.go)

Unified models yang digunakan semua provider:
- `CreatePaymentRequest` — amount, currency, payment method, customer info
- `PaymentResponse` — payment ID, status, redirect URL, raw provider response
- `PaymentStatus` — status enum (pending, paid, failed, cancelled, expired, refunded)
- `WebhookEvent` — parsed webhook data

#### [NEW] [errors.go](file:///Users/wayanberdyanto/Documents/payment-gateway/internal/model/errors.go)

Domain-specific sentinel errors:
- `ErrPaymentNotFound`, `ErrPaymentExpired`, `ErrInvalidWebhookSignature`, dll.

---

### Provider Implementations

#### [NEW] Xendit Module (`internal/payment/xendit/`)

Menggunakan **raw HTTP client** (bukan SDK) agar logic integrasi terlihat jelas untuk pembelajaran:
- Payment Request API (`POST /payment_requests`)
- Status check via API
- Webhook signature verification menggunakan `x-callback-token`
- Support: E-Wallet (GoPay, ShopeePay, OVO), VA, QR Code

#### [NEW] Midtrans Module (`internal/payment/midtrans/`)

Implementasi **Snap API** + **Core API**:
- Snap: `POST /snap/v1/transactions` → redirect URL + token
- Core API: `POST /v2/charge` → direct charge
- Status check via `GET /v2/{order_id}/status`
- Webhook notification handler dengan signature verification (SHA-512)
- Support: Credit Card, Bank Transfer, E-Wallet, Convenience Store

#### [NEW] PayPal Module (`internal/payment/paypal/`)

Implementasi **Orders v2 API**:
- OAuth2 token management (client credentials flow)
- Create Order: `POST /v2/checkout/orders`
- Capture Order: `POST /v2/checkout/orders/{id}/capture`
- Webhook signature verification
- Support: PayPal balance, Credit/Debit Card

---

### Service Layer

#### [NEW] [payment.go](file:///Users/wayanberdyanto/Documents/payment-gateway/internal/service/payment.go)

Business logic orchestrator:
- Menerima request dari handler
- Resolve provider yang tepat via Factory
- Delegate ke PaymentGateway implementation
- Logging & error wrapping

---

### HTTP Handler

#### [NEW] [payment.go](file:///Users/wayanberdyanto/Documents/payment-gateway/internal/handler/payment.go)

REST API endpoints (menggunakan `net/http` standard library):
- `POST /api/v1/payments` — Create payment
- `GET /api/v1/payments/{id}/status` — Check status
- `POST /api/v1/payments/{id}/cancel` — Cancel payment
- `POST /api/v1/webhooks/{provider}` — Webhook receiver

---

### Configuration

#### [NEW] [config.go](file:///Users/wayanberdyanto/Documents/payment-gateway/internal/config/config.go)

Menggunakan environment variables:
```go
type Config struct {
    Server   ServerConfig
    Xendit   XenditConfig   // API key, callback token, webhook URL
    Midtrans MidtransConfig // Server key, client key, environment
    PayPal   PayPalConfig   // Client ID, secret, sandbox/live
}
```

---

### Supporting Files

#### [NEW] [client.go](file:///Users/wayanberdyanto/Documents/payment-gateway/pkg/httpclient/client.go)

Reusable HTTP client dengan:
- Configurable timeout
- Retry logic dengan exponential backoff
- Request/Response logging
- Context support

#### [NEW] [Makefile](file:///Users/wayanberdyanto/Documents/payment-gateway/Makefile)

Build automation: `make run`, `make test`, `make lint`, `make build`

#### [NEW] [.golangci.yml](file:///Users/wayanberdyanto/Documents/payment-gateway/.golangci.yml)

Linter configuration sesuai best practices dari golang-patterns skill.

#### [NEW] [.env.example](file:///Users/wayanberdyanto/Documents/payment-gateway/.env.example)

Template environment variables untuk semua provider.

---

## User Review Required

> [!IMPORTANT]
> **Pilihan SDK vs Raw HTTP**: Saya merencanakan implementasi menggunakan **raw HTTP client** (bukan official SDK). Ini lebih cocok untuk tujuan pembelajaran karena kamu bisa melihat setiap detail integrasi (auth, request format, response parsing, webhook verification). Apakah setuju atau lebih prefer pakai official SDK (xendit-go, midtrans-go)?

> [!IMPORTANT]
> **Standard Library Only**: Rencana menggunakan `net/http` tanpa framework (Gin/Echo/Chi). Ini supaya fokus pada logic payment gateway-nya, bukan framework. Apakah setuju?

## Open Questions

1. **Database**: Apakah perlu menyimpan transaction data ke database (PostgreSQL/SQLite) atau cukup in-memory untuk saat ini?
2. **Docker**: Perlu setup Docker Compose untuk development?
3. **Payment Methods**: Untuk Xendit, apakah mau fokus ke metode tertentu (E-Wallet, VA, QR) atau semua?

## Verification Plan

### Automated Tests
```bash
go test -v -race -cover ./...
go vet ./...
```

- Table-driven tests untuk setiap provider implementation
- Mock HTTP server untuk testing API calls
- Test webhook signature verification

### Manual Verification
- `make run` → Server berjalan di `:8080`
- Test create payment via `curl` untuk masing-masing provider
- Verify webhook handling via manual HTTP POST


### Summary Clean Architecture Notes:

Request → Middleware (Logger, Recovery, RequestID)
        → Handler (parse HTTP, call service, format response)
        → Service (business logic, validation)
        → Gateway (provider-specific API calls)
