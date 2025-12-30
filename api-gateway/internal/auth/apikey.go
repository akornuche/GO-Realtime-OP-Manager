package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"

	"github.com/enterprise/api-gateway/internal/domain"
)

var (
	ErrInvalidAPIKey = errors.New("invalid API key")
)

// APIKeyManager handles API key operations
type APIKeyManager struct {
	keys map[string]*domain.User // API key -> User
	mu   sync.RWMutex
}

// NewAPIKeyManager creates a new API key manager
func NewAPIKeyManager() *APIKeyManager {
	return &APIKeyManager{
		keys: make(map[string]*domain.User),
	}
}

// GenerateAPIKey generates a new API key for a user
func (m *APIKeyManager) GenerateAPIKey(user *domain.User) (string, error) {
	// Generate random API key
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	apiKey := "gw_" + hex.EncodeToString(bytes)

	m.mu.Lock()
	defer m.mu.Unlock()

	// Store the API key
	user.APIKey = apiKey
	m.keys[apiKey] = user

	return apiKey, nil
}

// ValidateAPIKey validates an API key and returns the associated user
func (m *APIKeyManager) ValidateAPIKey(apiKey string) (*domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	user, exists := m.keys[apiKey]
	if !exists {
		return nil, ErrInvalidAPIKey
	}

	if !user.IsActive {
		return nil, errors.New("user account is inactive")
	}

	return user, nil
}

// RevokeAPIKey revokes an API key
func (m *APIKeyManager) RevokeAPIKey(apiKey string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.keys[apiKey]; !exists {
		return ErrInvalidAPIKey
	}

	delete(m.keys, apiKey)
	return nil
}

// AddAPIKey manually adds an API key (for testing or migration)
func (m *APIKeyManager) AddAPIKey(apiKey string, user *domain.User) {
	m.mu.Lock()
	defer m.mu.Unlock()

	user.APIKey = apiKey
	m.keys[apiKey] = user
}
