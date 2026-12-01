// Package idkit provides the set of functions to generate
// different kind of identifiers.
package idkit

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/marsolab/servekit/errkit"
	"github.com/oklog/ulid/v2"
	"github.com/rs/xid"
)

const (
	digiCodeLen   = 6
	digiCodeLimit = 1_000_000
)

// NewULID returns ULID identifier as string.
func NewULID() (string, error) {
	id, err := ulid.New(ulid.Timestamp(time.Now()), rand.Reader)
	if err != nil {
		return "", fmt.Errorf("failed to create ulid: %w", err)
	}

	return id.String(), nil
}

// ULID returns ULID identifier as string.
// More about ULID: https://github.com/ulid/spec
// Panics if it fails to generate an ID.
func ULID() string {
	id, err := NewULID()
	if err != nil {
		panic(fmt.Errorf("failed to generate ULID: %w", err))
	}

	return id
}

// ValidateULID validates string representation
// of ULID identifier.
func ValidateULID(id string) error {
	_, parseErr := ulid.Parse(id)
	if parseErr != nil {
		return errkit.ErrInvalidID
	}

	return nil
}

// XID returns short unique identifier as string.
func XID() string { return strings.ToUpper(xid.New().String()) }

// ValidateXID validates string representation of XID identifier.
func ValidateXID(id string) error {
	_, parseErr := xid.FromString(id)
	if parseErr != nil {
		return errkit.ErrInvalidID
	}

	return nil
}

// ParseXID returns XID identifier as object.
func ParseXID(id string) (xid.ID, error) {
	xID, err := xid.FromString(id)
	if err != nil {
		return xid.ID{}, errkit.ErrInvalidID
	}

	return xID, nil
}

// DigiCode returns 6-digit code as a string.
func DigiCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(digiCodeLimit))
	if err != nil {
		panic(fmt.Errorf("failed to generate random code: %w", err))
	}

	return fmt.Sprintf("%0*d", digiCodeLen, n.Int64())
}

// ValidateDigiCode validates code from DigiCode.
func ValidateDigiCode(code string) error {
	if len(code) != digiCodeLen || utf8.RuneCountInString(code) != digiCodeLen {
		return errkit.ErrInvalidID
	}

	for _, r := range code {
		if !unicode.IsNumber(r) {
			return errkit.ErrInvalidID
		}
	}

	return nil
}
