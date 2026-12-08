package chaincode

import (
	"strings"
	"testing"
)

func TestValidateRequiredString(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		max     int
		wantErr bool
	}{
		{"valid", "Engine-001", 20, false},
		{"empty", "", 20, true},
		{"whitespace", "   ", 20, true},
		{"too long", "AircraftEngine", 5, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRequiredString(tt.value, "testField", tt.max)
			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected result: %v", err)
			}
		})
	}
}

func TestValidateIdentifier(t *testing.T) {
	tests := []struct {
		value   string
		wantErr bool
	}{
		{"ENGINE-001", false},
		{"engine_01.test", false},
		{"", true},
		{"engine 001", true},
		{"-engine001", true},
		{strings.Repeat("a", 65), true},
	}

	for _, tt := range tests {
		err := validateIdentifier(tt.value, "EngineID")
		if (err != nil) != tt.wantErr {
			t.Errorf("value %q: unexpected result: %v", tt.value, err)
		}
	}
}

func TestValidateEnum(t *testing.T) {
	if err := validateEnum("SERVICEABLE", "status",
		"SERVICEABLE", "UNSERVICEABLE", "RETIRED"); err != nil {
		t.Errorf("valid enum rejected: %v", err)
	}

	if err := validateEnum("UNKNOWN", "status",
		"SERVICEABLE", "UNSERVICEABLE", "RETIRED"); err == nil {
		t.Error("invalid enum was accepted")
	}
}

func TestValidateNonNegativeInt64(t *testing.T) {
	if err := validateNonNegativeInt64(100, "flightCycles"); err != nil {
		t.Errorf("positive value rejected: %v", err)
	}

	if err := validateNonNegativeInt64(0, "flightCycles"); err != nil {
		t.Errorf("zero value rejected: %v", err)
	}

	if err := validateNonNegativeInt64(-1, "flightCycles"); err == nil {
		t.Error("negative value was accepted")
	}
}

func TestValidateSHA256Hash(t *testing.T) {
	validHash := strings.Repeat("a", 64)

	if err := validateSHA256Hash(validHash, "evidenceHash"); err != nil {
		t.Errorf("valid hash rejected: %v", err)
	}

	if err := validateSHA256Hash("invalid", "evidenceHash"); err == nil {
		t.Error("invalid hash was accepted")
	}

	if err := validateSHA256Hash(strings.Repeat("z", 64), "evidenceHash"); err == nil {
		t.Error("non-hexadecimal hash was accepted")
	}
}

func TestValidateTimestamp(t *testing.T) {
	if err := validateTimestamp("2026-11-27T00:00:00Z", "timestamp"); err != nil {
		t.Errorf("valid timestamp rejected: %v", err)
	}

	if err := validateTimestamp("27/11/2026", "timestamp"); err == nil {
		t.Error("invalid timestamp was accepted")
	}
}
