package chaincode

import (
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var identifierPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// validateRequiredString checks that a value is present and within a length limit.
func validateRequiredString(value, field string, maxLength int) error {
	value = strings.TrimSpace(value)

	if value == "" {
		return fmt.Errorf("%s is required", field)
	}

	if utf8.RuneCountInString(value) > maxLength {
		return fmt.Errorf("%s exceeds the maximum length of %d characters", field, maxLength)
	}

	return nil
}

// validateIdentifier restricts identifiers to safe, predictable characters.
func validateIdentifier(value, field string) error {
	if !identifierPattern.MatchString(value) {
		return fmt.Errorf(
			"%s must contain 1-64 characters: letters, numbers, dots, underscores or hyphens",
			field,
		)
	}

	return nil
}

// validateEnum checks whether a value belongs to an allowed set.
func validateEnum(value, field string, allowed ...string) error {
	for _, option := range allowed {
		if value == option {
			return nil
		}
	}

	return fmt.Errorf("%s has invalid value %q", field, value)
}

// validateNonNegativeInt64 rejects negative numeric values.
func validateNonNegativeInt64(value int64, field string) error {
	if value < 0 {
		return fmt.Errorf("%s cannot be negative", field)
	}

	return nil
}

// validateSHA256Hash expects a 64-character hexadecimal SHA-256 digest.
func validateSHA256Hash(value, field string) error {
	if len(value) != 64 {
		return fmt.Errorf("%s must be a 64-character SHA-256 hash", field)
	}

	if _, err := hex.DecodeString(value); err != nil {
		return fmt.Errorf("%s must be a valid hexadecimal SHA-256 hash", field)
	}

	return nil
}

// validateTimestamp expects an RFC3339 timestamp.
func validateTimestamp(value, field string) error {
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		return fmt.Errorf("%s must be a valid RFC3339 timestamp: %w", field, err)
	}

	return nil
}
