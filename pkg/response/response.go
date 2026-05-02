// Package response menyediakan format response HTTP yang terstruktur dan konsisten
// untuk seluruh aplikasi payment gateway.
//
// Format Response:
//
//	Success: {"success": true, "data": {...}, "message": "..."}
//	Error:   {"success": false, "error": {"code": 400, "message": "..."}}
//
// Learning Notes:
//   - Semua response menggunakan format yang sama agar mudah di-parse oleh client
//   - Helper functions menerima *gin.Context untuk langsung mengirim response
//   - Generics (Go 1.18+) digunakan agar data payload bisa bertipe apa saja
package response

import (
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
)

// SuccessResponse adalah format standar untuk response sukses.
type SuccessResponse[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Data    T      `json:"data"`
}

// ErrorDetail berisi detail error yang dikembalikan ke client.
type ErrorDetail struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse adalah format standar untuk response error.
type ErrorResponse struct {
	Success bool        `json:"success"`
	Error   ErrorDetail `json:"error"`
}

// Meta berisi informasi tambahan seperti pagination (opsional, untuk masa depan).
type Meta struct {
	Total int `json:"total,omitempty"`
	Page  int `json:"page,omitempty"`
	Limit int `json:"limit,omitempty"`
}

// ListResponse digunakan untuk response berupa list/array dengan meta.
type ListResponse[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Data    []T    `json:"data"`
	Meta    Meta   `json:"meta,omitempty"`
}

// --- Success Helpers ---

// OK mengirim response 200 OK dengan data payload.
func OK[T any](c *gin.Context, data T, message ...string) {
	msg := "success"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	c.JSON(http.StatusOK, SuccessResponse[T]{
		Success: true,
		Message: msg,
		Data:    data,
	})
}

// Created mengirim response 201 Created dengan data payload.
func Created[T any](c *gin.Context, data T, message ...string) {
	msg := "created successfully"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	c.JSON(http.StatusCreated, SuccessResponse[T]{
		Success: true,
		Message: msg,
		Data:    data,
	})
}

// List mengirim response 200 OK untuk data berbentuk list.
func List[T any](c *gin.Context, data []T, meta Meta, message ...string) {
	msg := "success"
	if len(message) > 0 && message[0] != "" {
		msg = message[0]
	}
	c.JSON(http.StatusOK, ListResponse[T]{
		Success: true,
		Message: msg,
		Data:    data,
		Meta:    meta,
	})
}

// NoContent mengirim response 204 No Content (tanpa body).
func NoContent(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

// --- Error Helpers ---

// BadRequest mengirim response 400 Bad Request.
func BadRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, ErrorResponse{
		Success: false,
		Error:   ErrorDetail{Code: http.StatusBadRequest, Message: message},
	})
}

// Unauthorized mengirim response 401 Unauthorized.
func Unauthorized(c *gin.Context, message string) {
	c.JSON(http.StatusUnauthorized, ErrorResponse{
		Success: false,
		Error:   ErrorDetail{Code: http.StatusUnauthorized, Message: message},
	})
}

// NotFound mengirim response 404 Not Found.
func NotFound(c *gin.Context, message string) {
	c.JSON(http.StatusNotFound, ErrorResponse{
		Success: false,
		Error:   ErrorDetail{Code: http.StatusNotFound, Message: message},
	})
}

// Conflict mengirim response 409 Conflict.
func Conflict(c *gin.Context, message string) {
	c.JSON(http.StatusConflict, ErrorResponse{
		Success: false,
		Error:   ErrorDetail{Code: http.StatusConflict, Message: message},
	})
}

// Gone mengirim response 410 Gone (resource sudah tidak tersedia).
func Gone(c *gin.Context, message string) {
	c.JSON(http.StatusGone, ErrorResponse{
		Success: false,
		Error:   ErrorDetail{Code: http.StatusGone, Message: message},
	})
}

// TooManyRequests mengirim response 429 Too Many Requests.
func TooManyRequests(c *gin.Context, message string) {
	c.JSON(http.StatusTooManyRequests, ErrorResponse{
		Success: false,
		Error:   ErrorDetail{Code: http.StatusTooManyRequests, Message: message},
	})
}

// InternalServerError mengirim response 500 Internal Server Error.
// Pesan detail tidak ditampilkan ke client untuk alasan keamanan.
func InternalServerError(c *gin.Context) {
	c.JSON(http.StatusInternalServerError, ErrorResponse{
		Success: false,
		Error:   ErrorDetail{Code: http.StatusInternalServerError, Message: "internal server error"},
	})
}

// --- Domain Error Handler ---

// HandleDomainError memetakan domain errors ke response HTTP yang sesuai.
// Menggunakan errors.Is() untuk memeriksa error chain secara idiomatic.
//
// Ini adalah fungsi utama yang dipakai oleh semua handler — cukup panggil
// response.HandleDomainError(c, err, logger) dan error akan otomatis
// dipetakan ke HTTP status yang tepat.
func HandleDomainError(c *gin.Context, err error, logger *log.Logger) {
	switch {
	case errors.Is(err, model.ErrPaymentNotFound):
		NotFound(c, err.Error())
	case errors.Is(err, model.ErrInvalidRequest):
		BadRequest(c, err.Error())
	case errors.Is(err, model.ErrUnsupportedProvider):
		BadRequest(c, err.Error())
	case errors.Is(err, model.ErrUnsupportedPaymentMethod):
		BadRequest(c, err.Error())
	case errors.Is(err, model.ErrInvalidWebhookSignature):
		Unauthorized(c, err.Error())
	case errors.Is(err, model.ErrAuthenticationFailed):
		Unauthorized(c, err.Error())
	case errors.Is(err, model.ErrRateLimited):
		TooManyRequests(c, err.Error())
	case errors.Is(err, model.ErrPaymentAlreadyPaid):
		Conflict(c, err.Error())
	case errors.Is(err, model.ErrPaymentExpired):
		Gone(c, err.Error())
	default:
		if logger != nil {
			logger.Printf("[response] unexpected error: %v", err)
		}
		InternalServerError(c)
	}
}
