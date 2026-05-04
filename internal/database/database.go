// Package database menyediakan fungsi untuk menginisialisasi koneksi database
// menggunakan GORM dan PostgreSQL driver.
//
// Learning Notes:
//   - GORM adalah ORM (Object Relational Mapper) untuk Go
//   - Connection pool dikonfigurasi untuk performance yang optimal
//   - AutoMigrate digunakan di development untuk menjaga schema tetap up-to-date
package database

import (
	"fmt"
	"log"
	"os"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/wayanberdyanto/payment-gateway/internal/config"
)

// New membuka koneksi ke PostgreSQL menggunakan GORM dan mengonfigurasi
// connection pool berdasarkan DatabaseConfig.
//
// Pemanggil bertanggung jawab memanggil Close() setelah selesai.
func New(cfg config.DatabaseConfig, debug bool) (*gorm.DB, error) {
	// Konfigurasi logger GORM
	logLevel := logger.Silent
	if debug {
		logLevel = logger.Info
	}

	gormLogger := logger.New(
		log.New(os.Stdout, "\r\n", log.LstdFlags),
		logger.Config{
			SlowThreshold:             200 * time.Millisecond, // Query dianggap lambat jika > 200ms
			LogLevel:                  logLevel,
			IgnoreRecordNotFoundError: true, // Jangan log ErrRecordNotFound sebagai error
			Colorful:                  false,
		},
	)

	db, err := gorm.Open(mysql.Open(cfg.DSN()), &gorm.Config{
		Logger: gormLogger,
	})
	if err != nil {
		return nil, fmt.Errorf("open database connection: %w", err)
	}

	// Konfigurasi connection pool
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)

	// Verifikasi koneksi berhasil
	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return db, nil
}

// AutoMigrate menjalankan auto-migration untuk semua model yang terdaftar.
// Gunakan HANYA di development. Di production, gunakan migration tool seperti golang-migrate.
//
// Cara menambah model baru:
//  1. Definisikan struct model di internal/database/models/
//  2. Tambahkan pointer ke model tersebut di parameter AutoMigrate di bawah ini
//
// Contoh: db.AutoMigrate(&models.Transaction{}, &models.YourNewModel{})
func AutoMigrate(db *gorm.DB) error {
	// TODO: Tambahkan model-model kamu di sini saat sudah siap
	// Contoh:
	// return db.AutoMigrate(
	// 	&models.Transaction{},
	// 	&models.AuditLog{},
	// )
	return nil
}

// Close menutup koneksi database dengan aman.
func Close(db *gorm.DB) error {
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get underlying sql.DB: %w", err)
	}
	return sqlDB.Close()
}
