// Package config handles application configuration loaded from environment variables.
//
// Learning Notes:
//   - Configuration is loaded from environment variables (12-factor app)
//   - Each provider has its own config struct
//   - Uses os.Getenv with sensible defaults
//   - No external config library needed for this scope
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all application configuration.
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Xendit   XenditConfig
	Midtrans MidtransConfig
	PayPal   PayPalConfig
}

// DatabaseConfig contains MySQL connection settings.
type DatabaseConfig struct {
	Host     string
	Port     int
	User     string
	Password string
	Name     string
	Charset  string
	Loc      string // Timezone lokasi, contoh: Asia%2FJakarta
	// Connection pool settings
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// DSN returns the MySQL Data Source Name string untuk GORM.
// Format: user:pass@tcp(host:port)/dbname?charset=utf8mb4&parseTime=True&loc=Local
func (d *DatabaseConfig) DSN() string {
	return fmt.Sprintf(
		"%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=True&loc=%s",
		d.User, d.Password, d.Host, d.Port, d.Name, d.Charset, d.Loc,
	)
}

// ServerConfig contains HTTP server settings.
type ServerConfig struct {
	Host         string
	Port         int
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
	Debug        bool // Enable gin debug mode and verbose HTTP logging
}

// XenditConfig contains Xendit API credentials and settings.
// Get your keys from: https://dashboard.xendit.co/settings/developers#api-keys
type XenditConfig struct {
	APIKey        string // Secret API key for authentication
	CallbackToken string // Token for verifying webhook signatures
	BaseURL       string // API base URL (sandbox or production)
}

// MidtransConfig contains Midtrans API credentials and settings.
// Get your keys from: https://dashboard.midtrans.com/settings/config_info
type MidtransConfig struct {
	ServerKey   string // Server key for backend API calls
	ClientKey   string // Client key for frontend (Snap.js)
	Environment string // "sandbox" or "production"
	BaseURL     string // Auto-resolved from environment
	SnapURL     string // Auto-resolved from environment
}

// PayPalConfig contains PayPal API credentials and settings.
// Get your keys from: https://developer.paypal.com/dashboard/applications
type PayPalConfig struct {
	ClientID     string // OAuth2 client ID
	ClientSecret string // OAuth2 client secret
	Environment  string // "sandbox" or "live"
	BaseURL      string // Auto-resolved from environment
}

// Load reads configuration from environment variables and returns a Config.
// It uses sensible defaults for optional values.
func Load() (*Config, error) {
	port, err := strconv.Atoi(getEnv("SERVER_PORT", "8080"))
	if err != nil {
		return nil, fmt.Errorf("parse SERVER_PORT: %w", err)
	}

	readTimeout, err := time.ParseDuration(getEnv("SERVER_READ_TIMEOUT", "10s"))
	if err != nil {
		return nil, fmt.Errorf("parse SERVER_READ_TIMEOUT: %w", err)
	}

	writeTimeout, err := time.ParseDuration(getEnv("SERVER_WRITE_TIMEOUT", "10s"))
	if err != nil {
		return nil, fmt.Errorf("parse SERVER_WRITE_TIMEOUT: %w", err)
	}

	idleTimeout, err := time.ParseDuration(getEnv("SERVER_IDLE_TIMEOUT", "60s"))
	if err != nil {
		return nil, fmt.Errorf("parse SERVER_IDLE_TIMEOUT: %w", err)
	}

	// Resolve Midtrans URLs based on environment
	midtransEnv := getEnv("MIDTRANS_ENVIRONMENT", "sandbox")
	midtransBaseURL, midtransSnapURL := resolveMidtransURLs(midtransEnv)

	// Resolve PayPal URL based on environment
	paypalEnv := getEnv("PAYPAL_ENVIRONMENT", "sandbox")
	paypalBaseURL := resolvePayPalURL(paypalEnv)

	// Database config
	dbPort, err := strconv.Atoi(getEnv("DB_PORT", "5432"))
	if err != nil {
		return nil, fmt.Errorf("parse DB_PORT: %w", err)
	}
	dbConnLifetime, err := time.ParseDuration(getEnv("DB_CONN_MAX_LIFETIME", "1h"))
	if err != nil {
		return nil, fmt.Errorf("parse DB_CONN_MAX_LIFETIME: %w", err)
	}
	dbMaxOpenConns, err := strconv.Atoi(getEnv("DB_MAX_OPEN_CONNS", "25"))
	if err != nil {
		return nil, fmt.Errorf("parse DB_MAX_OPEN_CONNS: %w", err)
	}
	dbMaxIdleConns, err := strconv.Atoi(getEnv("DB_MAX_IDLE_CONNS", "5"))
	if err != nil {
		return nil, fmt.Errorf("parse DB_MAX_IDLE_CONNS: %w", err)
	}

	cfg := &Config{
		Server: ServerConfig{
			Host:         getEnv("SERVER_HOST", "0.0.0.0"),
			Port:         port,
			ReadTimeout:  readTimeout,
			WriteTimeout: writeTimeout,
			IdleTimeout:  idleTimeout,
			Debug:        getEnv("SERVER_DEBUG", "false") == "true",
		},
		Database: DatabaseConfig{
			Host:            getEnv("DB_HOST", "localhost"),
			Port:            dbPort,
			User:            getEnv("DB_USER", "root"),
			Password:        getEnv("DB_PASSWORD", ""),
			Name:            getEnv("DB_NAME", "payment_gateway"),
			Charset:         getEnv("DB_CHARSET", "utf8mb4"),
			Loc:             getEnv("DB_LOC", "Local"),
			MaxOpenConns:    dbMaxOpenConns,
			MaxIdleConns:    dbMaxIdleConns,
			ConnMaxLifetime: dbConnLifetime,
		},
		Xendit: XenditConfig{
			APIKey:        getEnv("XENDIT_API_KEY", ""),
			CallbackToken: getEnv("XENDIT_CALLBACK_TOKEN", ""),
			BaseURL:       getEnv("XENDIT_BASE_URL", "https://api.xendit.co"),
		},
		Midtrans: MidtransConfig{
			ServerKey:   getEnv("MIDTRANS_SERVER_KEY", ""),
			ClientKey:   getEnv("MIDTRANS_CLIENT_KEY", ""),
			Environment: midtransEnv,
			BaseURL:     midtransBaseURL,
			SnapURL:     midtransSnapURL,
		},
		PayPal: PayPalConfig{
			ClientID:     getEnv("PAYPAL_CLIENT_ID", ""),
			ClientSecret: getEnv("PAYPAL_CLIENT_SECRET", ""),
			Environment:  paypalEnv,
			BaseURL:      paypalBaseURL,
		},
	}

	return cfg, nil
}

// getEnv returns the value of an environment variable or a default value.
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// resolveMidtransURLs returns the Core API and Snap API base URLs
// based on the environment setting.
//
// Learning Notes:
//   - Sandbox: api.sandbox.midtrans.com
//   - Production: api.midtrans.com
func resolveMidtransURLs(env string) (baseURL, snapURL string) {
	if env == "production" {
		return "https://api.midtrans.com", "https://app.midtrans.com"
	}
	return "https://api.sandbox.midtrans.com", "https://app.sandbox.midtrans.com"
}

// resolvePayPalURL returns the PayPal API base URL based on the environment.
//
// Learning Notes:
//   - Sandbox: api-m.sandbox.paypal.com
//   - Production: api-m.paypal.com
func resolvePayPalURL(env string) string {
	if env == "live" {
		return "https://api-m.paypal.com"
	}
	return "https://api-m.sandbox.paypal.com"
}

// Address returns the full server address string (host:port).
func (s *ServerConfig) Address() string {
	return fmt.Sprintf("%s:%d", s.Host, s.Port)
}
