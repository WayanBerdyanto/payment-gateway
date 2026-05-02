# Payment Gateway Documentation

Project ini adalah implementasi sistem Payment Gateway modular menggunakan **Go** dan **Gin Framework**. Didesain dengan prinsip **Clean Architecture** dan **Strategy Pattern** untuk memudahkan penambahan provider payment baru tanpa mengubah logic bisnis inti.

## 🏗️ Arsitektur Sistem

Proyek ini mengikuti struktur Clean Architecture yang dibagi menjadi beberapa layer:

### 1. Delivery Layer (`internal/handler`)
Bertugas menangani HTTP concern menggunakan **Gin Framework**.
- Parsing request body (JSON binding).
- Validasi input di level HTTP.
- Memanggil Service layer.
- Mengirim response menggunakan standar `pkg/response`.

### 2. Business Logic Layer (`internal/service`)
Berisi aturan bisnis inti (orchestration).
- Validasi domain.
- Menghubungi provider yang tepat melalui Registry.
- Layer ini tidak tahu tentang HTTP (independent of framework).

### 3. Repository/Gateway Layer (`internal/payment`)
Implementasi spesifik untuk masing-masing provider (Xendit, Midtrans, PayPal).
- Menggunakan **Strategy Pattern**.
- Berkomunikasi dengan API pihak ketiga menggunakan `pkg/httpclient`.
- Mapping response provider ke domain model internal.

### 4. Package Reusable (`pkg/`)
- `pkg/response`: Standarisasi format response JSON (Generic).
- `pkg/httpclient`: HTTP client dengan fitur retry logic dan logging.

---

## 🛠️ Standar Response (`pkg/response`)

Semua endpoint mengembalikan format JSON yang konsisten.

### Success Response
```json
{
  "success": true,
  "message": "payment created successfully",
  "data": {
    "payment_id": "pay-123",
    "status": "pending"
  }
}
```

### Error Response
```json
{
  "success": false,
  "error": {
    "code": 404,
    "message": "payment not found"
  }
}
```

**Cara Penggunaan di Handler:**
```go
// Response sukses
response.OK(c, data)
response.Created(c, data, "Berhasil dibuat")

// Response error otomatis dari domain error
response.HandleDomainError(c, err, logger)
```

---

## 🔌 Payment Providers (Strategy Pattern)

Sistem ini mendukung multiple provider. Setiap provider mengimplementasikan interface `PaymentGateway`:

- **Xendit**: Implementasi Payment Request (E-Wallet, VA).
- **Midtrans**: Implementasi Snap API (Redirect).
- **PayPal**: Implementasi Orders v2 API (OAuth2).

**Menambah Provider Baru:**
1. Buat folder baru di `internal/payment/nama_provider`.
2. Implementasikan interface `PaymentGateway`.
3. Daftarkan di `cmd/server/main.go` pada bagian Registry.

---

## 🛡️ Middleware

Kami menggunakan middleware Gin kustom untuk meningkatkan observability:
- **Logger**: Structured logging per request.
- **Recovery**: Menangkap panic agar server tidak crash.
- **RequestID**: Menambahkan `X-Request-ID` di header untuk tracing log.

---

## 🧪 Testing

Proyek ini sangat menekankan pada testability.

### Menjalankan Test
```bash
# Menjalankan semua test
make test

# Atau manual
go test -v -race ./...
```

### Coverage
Handler ditest menggunakan `httptest` dan mock service untuk memastikan mapping HTTP status code dan format response sudah benar tanpa memerlukan API provider asli.

---

## 🚀 Cara Menjalankan

1. Salin file environment:
   ```bash
   cp .env.example .env
   ```
2. Isi kredensial API (Xendit, Midtrans, atau PayPal).
3. Jalankan server:
   ```bash
   make run
   ```
4. Server akan berjalan di `http://localhost:8080`.
