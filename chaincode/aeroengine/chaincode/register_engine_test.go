package chaincode

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var registrationTestTime = time.Date(
	2026, 11, 27, 12, 0, 0, 0, time.UTC,
)

func validRegistrationJSON() string {
	return `{
		"engineId": "ENGINE-001",
		"manufacturer": "CFM International",
		"model": "LEAP-1A",
		"serialNumber": "SN-001",
		"aircraftMsn": "MSN12345",
		"aircraftRegistration": "CN-ABC",
		"manufactureDate": "2024-05-15",
		"totalFlightMinutes": 12000,
		"totalFlightCycles": 4500,
		"operationalStatus": "SERVICEABLE",
		"location": "Casablanca",
		"statusReason": "",
		"statusEvidenceHash": ""
	}`
}

func TestRegisterEngineSuccess(t *testing.T) {
	stub := newTestLedgerStub()

	engine, err := registerEngine(
		stub,
		registrationTestTime,
		"org1-client",
		validRegistrationJSON(),
	)

	if err != nil {
		t.Fatalf("registration failed: %v", err)
	}

	if engine.EngineID != "ENGINE-001" {
		t.Errorf("unexpected engine ID: %s", engine.EngineID)
	}

	if engine.OperatorMSP != Org1MSP || engine.CustodianMSP != Org1MSP {
		t.Error("incorrect organization assignment")
	}

	if engine.MaintenanceStatus != MaintenanceStatusNone {
		t.Error("incorrect initial maintenance status")
	}

	if engine.CreatedBy != "org1-client" || engine.UpdatedBy != "org1-client" {
		t.Error("incorrect creator identity")
	}

	expectedTimestamp := registrationTestTime.Format(time.RFC3339Nano)
	if engine.CreatedAt != expectedTimestamp || engine.UpdatedAt != expectedTimestamp {
		t.Error("transaction timestamps were not assigned correctly")
	}

	if len(stub.state) != 2 {
		t.Errorf("expected engine and serial index, got %d ledger entries", len(stub.state))
	}
}

func TestRegisterEngineRejectsDuplicateEngineID(t *testing.T) {
	stub := newTestLedgerStub()

	_, err := registerEngine(stub, registrationTestTime, "org1-client", validRegistrationJSON())
	if err != nil {
		t.Fatal(err)
	}

	_, err = registerEngine(stub, registrationTestTime, "org1-client", validRegistrationJSON())
	if err == nil {
		t.Fatal("duplicate engine ID was accepted")
	}
}

func TestRegisterEngineRejectsDuplicateSerialNumber(t *testing.T) {
	stub := newTestLedgerStub()

	_, err := registerEngine(stub, registrationTestTime, "org1-client", validRegistrationJSON())
	if err != nil {
		t.Fatal(err)
	}

	second := strings.Replace(
		validRegistrationJSON(),
		"ENGINE-001",
		"ENGINE-002",
		1,
	)

	_, err = registerEngine(stub, registrationTestTime, "org1-client", second)
	if err == nil {
		t.Fatal("duplicate serial number was accepted")
	}
}

func TestRegisterEngineRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		modify func(string) string
	}{
		{
			name: "negative flight minutes",
			modify: func(input string) string {
				return strings.Replace(input, `"totalFlightMinutes": 12000`, `"totalFlightMinutes": -1`, 1)
			},
		},
		{
			name: "future manufacture date",
			modify: func(input string) string {
				return strings.Replace(input, "2024-05-15", "2027-05-15", 1)
			},
		},
		{
			name: "retired initial status",
			modify: func(input string) string {
				return strings.Replace(input, "SERVICEABLE", "RETIRED", 1)
			},
		},
		{
			name: "missing unserviceable reason",
			modify: func(input string) string {
				return strings.Replace(input, `"operationalStatus": "SERVICEABLE"`, `"operationalStatus": "UNSERVICEABLE"`, 1)
			},
		},
		{
			name: "only aircraft MSN provided",
			modify: func(input string) string {
				return strings.Replace(input, `"aircraftRegistration": "CN-ABC"`, `"aircraftRegistration": ""`, 1)
			},
		},
		{
			name: "unknown system field",
			modify: func(input string) string {
				return strings.Replace(input, `"engineId": "ENGINE-001"`, `"engineId": "ENGINE-001", "operatorMsp": "AttackerMSP"`, 1)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := newTestLedgerStub()

			_, err := registerEngine(
				stub,
				registrationTestTime,
				"org1-client",
				test.modify(validRegistrationJSON()),
			)

			if err == nil {
				t.Fatal("invalid registration was accepted")
			}

			if len(stub.state) != 0 {
				t.Fatal("ledger was modified after invalid registration")
			}
		})
	}
}

func TestRegisterEngineNormalizesIdentifiers(t *testing.T) {
	stub := newTestLedgerStub()

	input := strings.Replace(
		validRegistrationJSON(),
		"ENGINE-001",
		" engine-001 ",
		1,
	)

	engine, err := registerEngine(stub, registrationTestTime, "org1-client", input)
	if err != nil {
		t.Fatal(err)
	}

	if engine.EngineID != "ENGINE-001" {
		t.Errorf("expected normalized engine ID, got %q", engine.EngineID)
	}
}

func TestRegisterEngineRequiredFlightCounters(t *testing.T) {
	for _, field := range []string{"totalFlightMinutes", "totalFlightCycles"} {
		for _, mode := range []string{"missing", "null"} {
			t.Run(field+"/"+mode, func(t *testing.T) {
				var input map[string]interface{}
				if err := json.Unmarshal([]byte(validRegistrationJSON()), &input); err != nil {
					t.Fatal(err)
				}
				if mode == "missing" {
					delete(input, field)
				} else {
					input[field] = nil
				}
				encoded, err := json.Marshal(input)
				if err != nil {
					t.Fatal(err)
				}
				stub := newTestLedgerStub()
				_, err = registerEngine(stub, registrationTestTime, "org1-client", string(encoded))
				if err == nil || !strings.HasPrefix(err.Error(), "VALIDATION_ERROR:") || !strings.Contains(err.Error(), field) {
					t.Fatalf("expected required-field validation for %s, got %v", field, err)
				}
				if len(stub.state) != 0 {
					t.Fatal("invalid input changed ledger")
				}
			})
		}
	}
	var input map[string]interface{}
	if err := json.Unmarshal([]byte(validRegistrationJSON()), &input); err != nil {
		t.Fatal(err)
	}
	input["totalFlightMinutes"], input["totalFlightCycles"] = 0, 0
	encoded, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	engine, err := registerEngine(newTestLedgerStub(), registrationTestTime, "org1-client", string(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if engine.TotalFlightMinutes != 0 || engine.TotalFlightCycles != 0 {
		t.Fatal("zero counters not preserved")
	}
}
