package chaincode

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func validMaintenanceRequestJSON() string {
	return `{
		"requestId": "REQ-001",
		"engineId": "ENGINE-001",
		"reason": "Scheduled inspection",
		"workScope": ["Inspect fan blades", "Inspect oil system"],
		"priority": "NORMAL",
		"supportingEvidenceHashes": []
	}`
}

func maintenanceTestTime() time.Time {
	return time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
}

func maintenanceTestEngine() Engine {
	return Engine{
		DocType:           engineObjectType,
		EngineID:          "ENGINE-001",
		OperatorMSP:       Org1MSP,
		CustodianMSP:      Org1MSP,
		OperationalStatus: "SERVICEABLE",
		MaintenanceStatus: MaintenanceStatusNone,
	}
}

func seedMaintenanceTestEngine(
	t *testing.T,
	stub ledgerStub,
	engine Engine,
) string {
	t.Helper()

	key, err := engineKey(stub, engine.EngineID)
	if err != nil {
		t.Fatal(err)
	}

	if err := putJSONState(stub, key, &engine); err != nil {
		t.Fatal(err)
	}

	return key
}

// Count ledger writes to verify that rejected requests
// do not modify existing state.
type maintenanceWriteTrackingStub struct {
	*testLedgerStub
	writes int
}

func (s *maintenanceWriteTrackingStub) PutState(
	key string,
	value []byte,
) error {
	s.writes++
	return s.testLedgerStub.PutState(key, value)
}

func TestRequestMaintenanceSuccess(t *testing.T) {
	stub := newTestLedgerStub()
	engine := maintenanceTestEngine()
	eKey := seedMaintenanceTestEngine(t, stub, engine)

	txTime := maintenanceTestTime()
	clientID := "airline-client"

	request, err := requestMaintenance(
		stub, txTime, clientID, validMaintenanceRequestJSON(),
	)
	if err != nil {
		t.Fatal(err)
	}

	expected := &MaintenanceRequest{
		DocType:        maintenanceRequestObjectType,
		RequestID:      "REQ-001",
		EngineID:       "ENGINE-001",
		RequestedByMSP: Org1MSP,
		RequestedBy:    clientID,
		AssignedToMSP:  Org2MSP,
		Reason:         "Scheduled inspection",
		WorkScope: []string{
			"Inspect fan blades",
			"Inspect oil system",
		},
		Priority:                 MaintenancePriorityNormal,
		SupportingEvidenceHashes: []string{},
		Status:                   RequestStatusRequested,
		RequestedAt:              txTime.Format(time.RFC3339Nano),
		UpdatedAt:                txTime.Format(time.RFC3339Nano),
		CompletedAt:              "",
	}

	if !reflect.DeepEqual(request, expected) {
		t.Fatalf("unexpected request: %+v", request)
	}

	// Verify persisted maintenance request.
	rKey, err := maintenanceRequestKey(stub, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}

	var storedRequest MaintenanceRequest

	found, err := getJSONState(stub, rKey, &storedRequest)
	if err != nil || !found {
		t.Fatalf("request not persisted: found=%v err=%v", found, err)
	}

	if !reflect.DeepEqual(&storedRequest, expected) {
		t.Fatal("persisted request differs from expected request")
	}

	// Verify secondary index.
	indexKey, err := maintenanceRequestByEngineKey(
		stub, request.EngineID, request.RequestID,
	)
	if err != nil {
		t.Fatal(err)
	}

	var indexedRequestID string

	found, err = getJSONState(stub, indexKey, &indexedRequestID)
	if err != nil || !found {
		t.Fatalf("index not persisted: found=%v err=%v", found, err)
	}

	if indexedRequestID != request.RequestID {
		t.Fatalf("unexpected indexed request ID: %s", indexedRequestID)
	}

	// Verify engine update and preservation of other fields.
	var storedEngine Engine

	found, err = getJSONState(stub, eKey, &storedEngine)
	if err != nil || !found {
		t.Fatalf("engine not found: found=%v err=%v", found, err)
	}

	engine.MaintenanceStatus = MaintenanceStatusRequested
	engine.ActiveMaintenanceRequestID = request.RequestID
	engine.LastMaintenanceRequestID = request.RequestID
	engine.UpdatedAt = txTime.Format(time.RFC3339Nano)
	engine.UpdatedBy = clientID

	if !reflect.DeepEqual(storedEngine, engine) {
		t.Fatalf("unexpected engine update: %+v", storedEngine)
	}
}

func TestRequestMaintenanceRejectsInvalidEngineState(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*Engine)
	}{
		{
			name: "Org2 custody",
			modify: func(e *Engine) {
				e.CustodianMSP = Org2MSP
			},
		},
		{
			name: "retired engine",
			modify: func(e *Engine) {
				e.OperationalStatus = OperationalStatusRetired
			},
		},
		{
			name: "active maintenance request",
			modify: func(e *Engine) {
				e.ActiveMaintenanceRequestID = "REQ-EXISTING"
				e.MaintenanceStatus = MaintenanceStatusRequested
			},
		},
		{
			name: "invalid workflow status",
			modify: func(e *Engine) {
				e.MaintenanceStatus = MaintenanceStatusInProgress
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			engine := maintenanceTestEngine()
			tt.modify(&engine)
			seedMaintenanceTestEngine(t, stub, engine)
			stub.writes = 0

			_, err := requestMaintenance(
				stub,
				maintenanceTestTime(),
				"airline-client",
				validMaintenanceRequestJSON(),
			)

			if err == nil || !strings.HasPrefix(err.Error(), "CONFLICT:") {
				t.Fatalf("expected CONFLICT error, got %v", err)
			}

			if stub.writes != 0 {
				t.Fatal("rejected request modified ledger state")
			}
		})
	}
}

func TestRequestMaintenanceRejectsMissingEngine(t *testing.T) {
	stub := &maintenanceWriteTrackingStub{
		testLedgerStub: newTestLedgerStub(),
	}

	_, err := requestMaintenance(
		stub,
		maintenanceTestTime(),
		"airline-client",
		validMaintenanceRequestJSON(),
	)

	if err == nil || !strings.HasPrefix(err.Error(), "NOT_FOUND:") {
		t.Fatalf("expected NOT_FOUND error, got %v", err)
	}

	if stub.writes != 0 {
		t.Fatal("rejected request modified ledger state")
	}
}

func TestRequestMaintenanceRejectsDuplicateRequestID(t *testing.T) {
	stub := &maintenanceWriteTrackingStub{
		testLedgerStub: newTestLedgerStub(),
	}

	engine := maintenanceTestEngine()
	seedMaintenanceTestEngine(t, stub, engine)

	_, err := requestMaintenance(
		stub,
		maintenanceTestTime(),
		"airline-client",
		validMaintenanceRequestJSON(),
	)
	if err != nil {
		t.Fatal(err)
	}

	// Use another engine to isolate request ID uniqueness
	// from the active-request restriction.
	engine.EngineID = "ENGINE-002"
	seedMaintenanceTestEngine(t, stub, engine)

	input := strings.ReplaceAll(
		validMaintenanceRequestJSON(),
		"ENGINE-001",
		"ENGINE-002",
	)

	stub.writes = 0

	_, err = requestMaintenance(
		stub, maintenanceTestTime(), "airline-client", input,
	)

	if err == nil || !strings.HasPrefix(err.Error(), "CONFLICT:") {
		t.Fatalf("expected CONFLICT error, got %v", err)
	}

	if stub.writes != 0 {
		t.Fatal("duplicate request modified ledger state")
	}
}

func TestRequestMaintenanceRejectsInvalidInput(t *testing.T) {
	valid := validMaintenanceRequestJSON()

	tests := []struct {
		name  string
		input string
	}{
		{"malformed JSON", "{"},
		{"trailing JSON", valid + `{}`},
		{"null input", "null"},
		{
			"missing request ID",
			strings.Replace(valid, `"REQ-001"`, `""`, 1),
		},
		{
			"invalid engine ID",
			strings.Replace(valid, `"ENGINE-001"`, `"invalid id"`, 1),
		},
		{
			"empty reason",
			strings.Replace(valid, `"Scheduled inspection"`, `" "`, 1),
		},
		{
			"empty work scope",
			strings.Replace(
				valid,
				`["Inspect fan blades", "Inspect oil system"]`,
				`[]`, 1,
			),
		},
		{
			"empty work item",
			strings.Replace(valid, `"Inspect fan blades"`, `" "`, 1),
		},
		{
			"invalid priority",
			strings.Replace(valid, `"NORMAL"`, `"URGENT"`, 1),
		},
		{
			"lowercase priority",
			strings.Replace(valid, `"NORMAL"`, `"normal"`, 1),
		},
		{
			"invalid evidence hash",
			strings.Replace(valid, `[]`, `["invalid-hash"]`, 1),
		},
		{
			"empty evidence hash",
			strings.Replace(valid, `[]`, `[""]`, 1),
		},
		{
			"caller supplied organization",
			strings.Replace(
				valid, "{", `{"assignedToMsp":"Org1MSP",`, 1,
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())
			stub.writes = 0

			_, err := requestMaintenance(
				stub,
				maintenanceTestTime(),
				"airline-client",
				tt.input,
			)

			if err == nil ||
				!strings.HasPrefix(err.Error(), "VALIDATION_ERROR:") {
				t.Fatalf("expected VALIDATION_ERROR, got %v", err)
			}

			if stub.writes != 0 {
				t.Fatal("invalid input modified ledger state")
			}
		})
	}
}

func TestRequestMaintenanceAfterCompletedMaintenance(t *testing.T) {
	stub := newTestLedgerStub()

	engine := maintenanceTestEngine()
	engine.MaintenanceStatus = MaintenanceStatusCompleted
	engine.LastMaintenanceRequestID = "REQ-OLD"
	engine.LastMaintenanceRecordID = "REC-OLD"

	eKey := seedMaintenanceTestEngine(t, stub, engine)

	request, err := requestMaintenance(
		stub,
		maintenanceTestTime(),
		"airline-client",
		validMaintenanceRequestJSON(),
	)
	if err != nil {
		t.Fatal(err)
	}

	var updated Engine

	found, err := getJSONState(stub, eKey, &updated)
	if err != nil || !found {
		t.Fatalf("failed to retrieve engine: %v", err)
	}

	if updated.MaintenanceStatus != MaintenanceStatusRequested {
		t.Fatal("engine maintenance status was not updated")
	}

	if updated.ActiveMaintenanceRequestID != request.RequestID ||
		updated.LastMaintenanceRequestID != request.RequestID {
		t.Fatal("engine request references were not updated")
	}

	if updated.LastMaintenanceRecordID != "REC-OLD" {
		t.Fatal("previous maintenance record reference was lost")
	}
}

func TestRequestMaintenanceNormalizesInput(t *testing.T) {
	stub := newTestLedgerStub()
	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

	hash := strings.Repeat("A", 64)

	input := `{
		"requestId": " req-001 ",
		"engineId": " engine-001 ",
		"reason": " Scheduled inspection ",
		"workScope": [" Inspect fan blades "],
		"priority": "HIGH",
		"supportingEvidenceHashes": ["` + hash + `"]
	}`

	request, err := requestMaintenance(
		stub, maintenanceTestTime(), "airline-client", input,
	)
	if err != nil {
		t.Fatal(err)
	}

	if request.RequestID != "REQ-001" ||
		request.EngineID != "ENGINE-001" {
		t.Fatal("identifiers were not normalized")
	}

	if request.Reason != "Scheduled inspection" ||
		request.WorkScope[0] != "Inspect fan blades" {
		t.Fatal("text fields were not normalized")
	}

	if request.SupportingEvidenceHashes[0] != strings.ToLower(hash) {
		t.Fatal("evidence hash was not normalized")
	}
}

func TestRequestMaintenanceWithoutEvidence(t *testing.T) {
	stub := newTestLedgerStub()
	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

	input := `{
		"requestId": "REQ-001",
		"engineId": "ENGINE-001",
		"reason": "Scheduled inspection",
		"workScope": ["Inspect fan blades"],
		"priority": "AOG"
	}`

	request, err := requestMaintenance(
		stub, maintenanceTestTime(), "airline-client", input,
	)
	if err != nil {
		t.Fatal(err)
	}

	if request.SupportingEvidenceHashes == nil ||
		len(request.SupportingEvidenceHashes) != 0 {
		t.Fatal("missing evidence must produce an empty non-nil slice")
	}
}
