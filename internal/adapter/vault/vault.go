// Package vault keeps one secret in the operating system's credential store: the
// Keychain on macOS, the Secret Service on Linux, the Credential Manager on Windows.
package vault

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// Vault is one named entry in the credential store.
type Vault struct{ Service, Account string }

// Load reads the secret.
func (v Vault) Load() (string, error) {
	s, err := keyring.Get(v.Service, v.Account)
	if err != nil {
		return "", fmt.Errorf("read the credential store: %w", err)
	}
	return s, nil
}

// Save replaces the secret.
func (v Vault) Save(secret string) error {
	if err := keyring.Set(v.Service, v.Account, secret); err != nil {
		return fmt.Errorf("write the credential store: %w", err)
	}
	return nil
}

// Forget removes the secret. Removing nothing is not an error.
func (v Vault) Forget() error {
	if err := keyring.Delete(v.Service, v.Account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("clear the credential store: %w", err)
	}
	return nil
}
