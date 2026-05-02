// Package payment provides the Factory Pattern for creating PaymentGateway
// implementations based on provider name.
//
// Learning Notes:
//   - Factory Pattern centralizes the creation of provider instances
//   - New providers can be added by registering them in the factory
//   - The service layer uses the factory to resolve the correct provider
package payment

import (
	"fmt"

	"github.com/wayanberdyanto/payment-gateway/internal/model"
)

// Registry holds all registered PaymentGateway implementations.
// The map key is the provider name (e.g., "xendit", "midtrans", "paypal").
type Registry struct {
	providers map[model.ProviderType]PaymentGateway
}

// NewRegistry creates a new empty provider registry.
func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[model.ProviderType]PaymentGateway),
	}
}

// Register adds a PaymentGateway implementation to the registry.
// Call this during application startup for each provider you want to enable.
func (r *Registry) Register(gateway PaymentGateway) {
	r.providers[gateway.ProviderName()] = gateway
}

// Get returns the PaymentGateway for the given provider name.
// Returns model.ErrUnsupportedProvider if the provider is not registered.
func (r *Registry) Get(provider model.ProviderType) (PaymentGateway, error) {
	gw, ok := r.providers[provider]
	if !ok {
		return nil, fmt.Errorf("provider %q: %w", provider, model.ErrUnsupportedProvider)
	}
	return gw, nil
}

// List returns all registered provider names.
func (r *Registry) List() []model.ProviderType {
	names := make([]model.ProviderType, 0, len(r.providers))
	for name := range r.providers {
		names = append(names, name)
	}
	return names
}
