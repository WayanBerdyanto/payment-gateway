// Package gormrepo berisi implementasi konkret dari repository interface
// menggunakan GORM — database-agnostic (MySQL, PostgreSQL, SQLite, dll).
//
// Learning Notes:
//   - Struct ini mengimplementasikan interface repository.TransactionRepository
//   - GORM *gorm.DB disuntikkan melalui constructor (bukan global variable)
//   - Driver database dikonfigurasi di internal/database/database.go
//   - Setiap method membaca ctx untuk mendukung timeout/cancellation
package gormrepo

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/wayanberdyanto/payment-gateway/internal/database/models"
	"github.com/wayanberdyanto/payment-gateway/internal/model"
)

// TransactionRepository adalah implementasi repository.TransactionRepository
// menggunakan GORM. Bekerja dengan MySQL, PostgreSQL, atau database lain yang didukung GORM.
type TransactionRepository struct {
	db *gorm.DB
}

// NewTransactionRepository membuat instance repository dengan dependency injection.
func NewTransactionRepository(db *gorm.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

// Create menyimpan transaksi baru ke database.
func (r *TransactionRepository) Create(ctx context.Context, tx *models.Transaction) error {
	// TODO: Tambahkan validasi atau business logic sebelum menyimpan jika diperlukan
	if err := r.db.WithContext(ctx).Create(tx).Error; err != nil {
		return fmt.Errorf("create transaction: %w", err)
	}
	return nil
}

// FindByOrderID mencari transaksi berdasarkan order ID.
func (r *TransactionRepository) FindByOrderID(ctx context.Context, orderID string) (*models.Transaction, error) {
	var tx models.Transaction
	err := r.db.WithContext(ctx).Where("order_id = ?", orderID).First(&tx).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, model.ErrPaymentNotFound
		}
		return nil, fmt.Errorf("find transaction by order_id %q: %w", orderID, err)
	}
	return &tx, nil
}

// FindByPaymentID mencari transaksi berdasarkan payment ID dari provider.
func (r *TransactionRepository) FindByPaymentID(ctx context.Context, paymentID string) (*models.Transaction, error) {
	var tx models.Transaction
	err := r.db.WithContext(ctx).Where("payment_id = ?", paymentID).First(&tx).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, model.ErrPaymentNotFound
		}
		return nil, fmt.Errorf("find transaction by payment_id %q: %w", paymentID, err)
	}
	return &tx, nil
}

// UpdateStatus memperbarui kolom status pada transaksi.
func (r *TransactionRepository) UpdateStatus(ctx context.Context, orderID string, status string) error {
	// TODO: Pertimbangkan validasi state machine di sini
	//       Contoh: status "paid" tidak boleh kembali ke "pending"
	result := r.db.WithContext(ctx).
		Model(&models.Transaction{}).
		Where("order_id = ?", orderID).
		Update("status", status)

	if result.Error != nil {
		return fmt.Errorf("update status for order_id %q: %w", orderID, result.Error)
	}
	if result.RowsAffected == 0 {
		return model.ErrPaymentNotFound
	}
	return nil
}

// List mengambil daftar transaksi dengan pagination.
// Mengembalikan slice transaksi, total count, dan error.
func (r *TransactionRepository) List(ctx context.Context, limit, offset int) ([]*models.Transaction, int64, error) {
	var (
		transactions []*models.Transaction
		total        int64
	)

	// Hitung total terlebih dahulu untuk kebutuhan pagination
	if err := r.db.WithContext(ctx).Model(&models.Transaction{}).Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count transactions: %w", err)
	}

	// TODO: Tambahkan filter (WHERE clauses), sorting, dan search jika diperlukan
	err := r.db.WithContext(ctx).
		Limit(limit).
		Offset(offset).
		Order("created_at DESC").
		Find(&transactions).Error
	if err != nil {
		return nil, 0, fmt.Errorf("list transactions: %w", err)
	}

	return transactions, total, nil
}

// Delete melakukan soft delete pada transaksi (GORM mengisi kolom deleted_at).
func (r *TransactionRepository) Delete(ctx context.Context, orderID string) error {
	result := r.db.WithContext(ctx).
		Where("order_id = ?", orderID).
		Delete(&models.Transaction{})

	if result.Error != nil {
		return fmt.Errorf("delete transaction %q: %w", orderID, result.Error)
	}
	if result.RowsAffected == 0 {
		return model.ErrPaymentNotFound
	}
	return nil
}
