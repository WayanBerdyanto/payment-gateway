package handler

import (
	"github.com/wayanberdyanto/payment-gateway/internal/model"
	"github.com/wayanberdyanto/payment-gateway/pkg/response"
)

// File ini hanya digunakan untuk dokumentasi Swagger.
// Kita menggunakan tipe data konkret tanpa map/interface{} kompleks agar Swaggo bisa men-generate dokumentasi dengan benar.

type paymentResponseSwag struct {
	response.SuccessResponse[model.PaymentResponse]
}

type paymentStatusSwag struct {
	response.SuccessResponse[model.PaymentStatus]
}

type webhookEventSwag struct {
	response.SuccessResponse[model.WebhookEvent]
}

type providerListSwag struct {
	response.ListResponse[model.ProviderType]
}

// SuccessMessageSwag digunakan untuk response sukses yang hanya berisi pesan atau data sederhana.
type SuccessMessageSwag struct {
	Success bool   `json:"success" example:"true"`
	Message string `json:"message" example:"success"`
	Data    any    `json:"data"`
}

type errorResponseSwag struct {
	response.ErrorResponse
}
