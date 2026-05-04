// Package repository mendefinisikan interface kontrak untuk akses data.
//
// Clean Architecture Notes:
//   - Interface ini didefinisikan di sini (domain layer), bukan di implementasinya
//   - Service layer bergantung pada interface ini, bukan implementasi konkret
//   - Ini memudahkan testing: kamu bisa mock repository tanpa database sungguhan
//   - Implementasi konkret ada di sub-package postgres/
package repository

import (
	"context"

	"github.com/wayanberdyanto/payment-gateway/internal/database/models"
)

// TransactionRepository mendefinisikan semua operasi database untuk transaksi payment.
//
// Learning Notes:
//   - Setiap method menerima context.Context sebagai parameter pertama
//   - Context digunakan untuk cancellation, timeout, dan request tracing
//   - Kembalikan domain model (bukan GORM model) jika arsitektur kamu ketat
//
// TODO: Tambahkan method sesuai kebutuhan bisnis kamu.
type TransactionRepository interface {
	// Create menyimpan transaksi baru ke database.
	Create(ctx context.Context, tx *models.Transaction) error

	// FindByOrderID mencari transaksi berdasarkan order ID unik.
	// Mengembalikan error jika tidak ditemukan.
	FindByOrderID(ctx context.Context, orderID string) (*models.Transaction, error)

	// FindByPaymentID mencari transaksi berdasarkan payment ID dari provider.
	FindByPaymentID(ctx context.Context, paymentID string) (*models.Transaction, error)

	// UpdateStatus memperbarui status transaksi.
	UpdateStatus(ctx context.Context, orderID string, status string) error

	// List mengambil semua transaksi dengan pagination.
	// TODO: Definisikan ListFilter struct jika butuh filter yang lebih kompleks.
	List(ctx context.Context, limit, offset int) ([]*models.Transaction, int64, error)

	// Delete melakukan soft delete pada transaksi (mengisi DeletedAt, data tetap ada).
	Delete(ctx context.Context, orderID string) error
}
