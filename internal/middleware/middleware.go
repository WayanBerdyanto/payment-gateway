// Package middleware provides Gin middleware for the payment gateway server.
//
// Learning Notes:
//   - Middleware di Gin adalah gin.HandlerFunc: func(*gin.Context)
//   - Panggil c.Next() untuk lanjut ke handler berikutnya
//   - Set nilai ke context dengan c.Set(key, value), baca dengan c.Get(key)
package middleware

import (
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/wayanberdyanto/payment-gateway/pkg/response"
)

// Logger adalah custom structured logger middleware.
// Berbeda dari gin.Logger() bawaan, ini menggunakan logger kita sendiri
// dan menampilkan informasi yang lebih relevan.
func Logger(logger *log.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		// Lanjutkan ke handler
		c.Next()

		// Log setelah handler selesai
		latency := time.Since(start)
		statusCode := c.Writer.Status()
		requestID, _ := c.Get("request_id")

		logger.Printf("[%s] %s %s %d %v",
			requestID,
			method,
			path,
			statusCode,
			latency,
		)
	}
}

// Recovery menangkap panic dan mengembalikan HTTP 500 dengan pesan error.
// Ini mencegah server crash akibat panic yang tidak ter-handle.
func Recovery(logger *log.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				logger.Printf("[recovery] panic recovered: %v", r)
				response.InternalServerError(c)
				c.Abort()
			}
		}()
		c.Next()
	}
}

// RequestID menambahkan header X-Request-ID ke setiap request dan response.
// Ini sangat berguna untuk tracing request di log.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Gunakan request ID dari header jika ada (e.g., dari load balancer)
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = generateRequestID()
		}

		c.Set("request_id", requestID)
		c.Header("X-Request-ID", requestID)
		c.Next()
	}
}

// generateRequestID membuat request ID unik berformat hex 8 karakter.
func generateRequestID() string {
	return fmt.Sprintf("%08x", rand.Int31())
}
