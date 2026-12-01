package idkit

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/marsolab/servekit/errkit"
	"github.com/maxatome/go-testdeep/td"
	"github.com/rs/xid"
)

func TestULID(t *testing.T) {
	t.Run("ULID", func(t *testing.T) {
		got := ULID()
		td.CmpLen(t, got, 26)
	})
}

func TestValidateULID(t *testing.T) {
	t.Run("Valid", func(t *testing.T) {
		id := ULID()
		td.CmpNoError(t, ValidateULID(id))
	})

	t.Run("Error", func(t *testing.T) {
		id := "invalid id"
		err := ValidateULID(id)
		td.Cmp(t, err, td.ErrorIs(errkit.ErrInvalidID))
	})
}

func TestDigiCode(t *testing.T) {
	t.Run("DigiCode", func(t *testing.T) {
		got := DigiCode()
		td.CmpLen(t, got, 6)
		td.Cmp(t, utf8.RuneCountInString(got), 6)

		for _, r := range got {
			td.CmpTrue(t, unicode.IsNumber(r))
		}
	})
}

func TestValidateDigiCode(t *testing.T) {
	t.Run("Valid", func(t *testing.T) {
		code := DigiCode()
		td.CmpNoError(t, ValidateDigiCode(code))
	})

	t.Run("Error len", func(t *testing.T) {
		id := "65789"
		err := ValidateDigiCode(id)
		td.Cmp(t, err, td.ErrorIs(errkit.ErrInvalidID))
	})

	t.Run("Error invalid char", func(t *testing.T) {
		id := "65789C"
		err := ValidateDigiCode(id)
		td.Cmp(t, err, td.ErrorIs(errkit.ErrInvalidID))
	})
}

func TestNewULID(t *testing.T) {
	// NewULID should return a valid ULID string and no error.
	id, err := NewULID()
	td.CmpNoError(t, err)
	td.CmpLen(t, id, 26, "ULID should be 26 characters long.")

	// The returned ULID should pass validation.
	td.CmpNoError(t, ValidateULID(id))
}

func TestNewULID_Uniqueness(t *testing.T) {
	// Two calls to NewULID should produce different identifiers.
	id1, err1 := NewULID()
	td.CmpNoError(t, err1)

	id2, err2 := NewULID()
	td.CmpNoError(t, err2)

	td.CmpNot(t, id1, id2, "Two generated ULIDs should be different.")
}

func TestXID(t *testing.T) {
	// XID should return a non-empty uppercase string.
	got := XID()
	td.CmpNotEmpty(t, got, "XID should not be empty.")

	// XID should be all uppercase.
	td.Cmp(t, got, strings.ToUpper(got))
}

func TestXID_Uniqueness(t *testing.T) {
	// Two calls to XID should produce different identifiers.
	id1 := XID()
	id2 := XID()
	td.CmpNot(t, id1, id2, "Two generated XIDs should be different.")
}

func TestValidateXID(t *testing.T) {
	t.Run("Valid", func(t *testing.T) {
		// A freshly generated XID should pass validation when lowercased.
		id := strings.ToLower(XID())
		err := ValidateXID(id)
		td.CmpNoError(t, err)
	})

	t.Run("Error", func(t *testing.T) {
		// An invalid string should return ErrInvalidID.
		err := ValidateXID("not-a-valid-xid")
		td.CmpError(t, err)
		td.Cmp(t, err, td.ErrorIs(errkit.ErrInvalidID))
	})

	t.Run("EmptyString", func(t *testing.T) {
		// An empty string should return ErrInvalidID.
		err := ValidateXID("")
		td.CmpError(t, err)
		td.Cmp(t, err, td.ErrorIs(errkit.ErrInvalidID))
	})
}

func TestParseXID(t *testing.T) {
	t.Run("Valid", func(t *testing.T) {
		// Generate a valid XID and parse it back using lowercase form.
		raw := strings.ToLower(XID())
		parsed, err := ParseXID(raw)
		td.CmpNoError(t, err)
		td.CmpNot(t, parsed, xid.ID{}, "Parsed XID should not be zero value.")
	})

	t.Run("Error", func(t *testing.T) {
		// Parsing an invalid string should return ErrInvalidID.
		_, err := ParseXID("invalid")
		td.CmpError(t, err)
		td.Cmp(t, err, td.ErrorIs(errkit.ErrInvalidID))
	})

	t.Run("EmptyString", func(t *testing.T) {
		// Parsing an empty string should return ErrInvalidID.
		parsed, err := ParseXID("")
		td.CmpError(t, err)
		td.Cmp(t, err, td.ErrorIs(errkit.ErrInvalidID))
		td.Cmp(t, parsed, xid.ID{}, "Parsed XID from empty string should be zero value.")
	})
}

func BenchmarkDigiCode(b *testing.B) {
	for b.Loop() {
		DigiCode()
	}
}
