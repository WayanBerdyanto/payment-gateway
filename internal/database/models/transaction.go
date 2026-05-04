// Package models mendefinisikan GORM model (tabel database) untuk payment gateway.
//
// Learning Notes:
//   - GORM menggunakan struct tag `gorm:""` untuk konfigurasi kolom
//   - gorm.Model menyediakan field standar: ID, CreatedAt, UpdatedAt, DeletedAt
//   - DeletedAt adalah soft delete — record tidak dihapus dari DB, hanya di-mark
//   - Gunakan `json:"-"` untuk menyembunyikan field sensitif dari JSON response
package models

import (
	"time"

	"gorm.io/gorm"
)

// Transaction merepresentasikan satu transaksi payment yang tersimpan di database.
//
// TODO: Sesuaikan field ini dengan kebutuhan bisnis kamu.
// Field yang ada saat ini hanya sebagai kerangka dasar.
type Transaction struct {
	gorm.Model // Menyertakan: ID (uint), CreatedAt, UpdatedAt, DeletedAt (soft delete)

	// Identifiers
	OrderID   string `gorm:"type:varchar(100);uniqueIndex;not null" json:"order_id"`
	PaymentID string `gorm:"type:varchar(255);index"               json:"payment_id"`

	// Provider info
	Provider      string `gorm:"type:varchar(50);not null;index" json:"provider"`
	PaymentMethod string `gorm:"type:varchar(50)"                json:"payment_method"`

	// Payment details
	Amount   int64  `gorm:"not null"            json:"amount"`
	Currency string `gorm:"type:char(3);not null" json:"currency"` // ISO 4217: IDR, USD, etc.

	// Status
	Status string `gorm:"type:varchar(50);not null;index" json:"status"`

	// Provider-specific data (disimpan sebagai JSON string)
	ProviderData string `gorm:"type:text" json:"-"` // Raw response dari provider

	// Timestamps
	PaidAt    *time.Time `gorm:"index"   json:"paid_at,omitempty"`
	ExpiredAt *time.Time `gorm:"index"   json:"expired_at,omitempty"`

	// TODO: Tambahkan relasi ke model lain jika diperlukan, contoh:
	// Customer   Customer `gorm:"foreignKey:CustomerID"`
	// CustomerID uint
}

// TableName overrides nama tabel default GORM.
// Default GORM adalah "transactions" (plural dari struct name).
func (Transaction) TableName() string {
	return "transactions"
}

// --- Contoh model tambahan (uncomment saat diperlukan) ---

// AuditLog merekam semua perubahan status payment untuk keperluan audit.
// type AuditLog struct {
// 	gorm.Model
// 	TransactionID uint   `gorm:"not null;index"`
// 	Action        string `gorm:"type:varchar(100);not null"`
// 	OldStatus     string `gorm:"type:varchar(50)"`
// 	NewStatus     string `gorm:"type:varchar(50)"`
// 	Metadata      string `gorm:"type:text"` // JSON
// }
