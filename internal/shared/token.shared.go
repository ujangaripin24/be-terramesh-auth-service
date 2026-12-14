package shared

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

const activationTokenBytes = 32 // 32 bytes = 64 hex characters

func GenerateActivationToken() (string, error) {
	bytes := make([]byte, activationTokenBytes)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("gagal membuat token acak: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}

func IsValidActivationTokenFormat(token string) bool {
	if len(token) != activationTokenBytes*2 {
		return false
	}
	_, err := hex.DecodeString(token)
	return err == nil
}
