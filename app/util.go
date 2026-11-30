package main

import (
	"crypto/rand"
	"fmt"
	"os"
)

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("id-%d", os.Getpid())
	}
	return fmt.Sprintf("%x", b[:])
}

// envOr returns the environment value or the default.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
