package chaincode

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func seedMaintenanceQueryRequest(
	t *testing.T,
	stub ledgerStub,
	request MaintenanceRequest,
) {
	t.Helper()

	key, err := maintenanceRequestKey(stub, request.RequestID)
	if err != nil {
		t.Fatal(err)
	}

	if err := putJSONState(stub, key, &request); err != nil {
		t.Fatal(err)
	}

	indexKey, err := maintenanceRequestByEngineKey(
		stub, request.EngineID, request.RequestID,
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := putJSONState(stub, indexKey, request.RequestID); err != nil {
		t.Fatal(err)
	}
}

func TestGetMaintenanceRequestsSuccess(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
	}

	engine := maintenanceTestEngine()
	seedMaintenanceTestEngine(t, stub, engine)

	otherEngine := maintenanceTestEngine()
	otherEngine.EngineID = "ENGINE-002"
	seedMaintenanceTestEngine(t, stub, otherEngine)

	// Request IDs deliberately differ from chronological order.
	requests := []MaintenanceRequest{
		{
			DocType:     maintenanceRequestObjectType,
			RequestID:   "REQ-001",
			EngineID:    "ENGINE-001",
			Status:      RequestStatusRequested,
			RequestedAt: "2026-11-27T10:00:01Z",
		},
		{
			DocType:     maintenanceRequestObjectType,
			RequestID:   "REQ-003",
			EngineID:    "ENGINE-001",
			Status:      RequestStatusCompleted,
			RequestedAt: "2026-11-27T10:00:00.1Z",
		},
		{
			DocType:     maintenanceRequestObjectType,
			RequestID:   "REQ-002",
			EngineID:    "ENGINE-001",
			Status:      RequestStatusCompleted,
			RequestedAt: "2026-11-27T10:00:00.1Z",
		},
		{
			DocType:     maintenanceRequestObjectType,
			RequestID:   "REQ-004",
			EngineID:    "ENGINE-001",
			Status:      RequestStatusCompleted,
			RequestedAt: "2026-11-27T10:00:00Z",
		},
		{
			DocType:     maintenanceRequestObjectType,
			RequestID:   "REQ-005",
			EngineID:    "ENGINE-002",
			Status:      RequestStatusRequested,
			RequestedAt: "2026-11-27T10:00:00Z",
		},
	}

	for _, request := range requests {
		seedMaintenanceQueryRequest(t, stub, request)
	}

	result, err := getMaintenanceRequests(stub, " engine-001 ")
	if err != nil {
		t.Fatal(err)
	}

	expectedIDs := []string{
		"REQ-004",
		"REQ-002",
		"REQ-003",
		"REQ-001",
	}

	actualIDs := make([]string, 0, len(result))

	for _, request := range result {
		if request.EngineID != "ENGINE-001" {
			t.Fatal("query returned a request for another engine")
		}

		actualIDs = append(actualIDs, request.RequestID)
	}

	if !reflect.DeepEqual(actualIDs, expectedIDs) {
		t.Fatalf(
			"unexpected order: got %v, expected %v",
			actualIDs, expectedIDs,
		)
	}
}

func TestGetMaintenanceRequestsAfterCreation(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
	}

	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

	created, err := requestMaintenance(
		stub,
		maintenanceTestTime(),
		"airline-client",
		validMaintenanceRequestJSON(),
	)
	if err != nil {
		t.Fatal(err)
	}

	result, err := getMaintenanceRequests(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	if len(result) != 1 {
		t.Fatalf("expected one request, got %d", len(result))
	}

	if !reflect.DeepEqual(result[0], created) {
		t.Fatal("queried request differs from created request")
	}
}

func TestGetMaintenanceRequestsEmpty(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
	}

	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

	result, err := getMaintenanceRequests(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	if result == nil || len(result) != 0 {
		t.Fatal("expected an empty non-nil slice")
	}
}

func TestGetMaintenanceRequestsMissingEngine(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
	}

	_, err := getMaintenanceRequests(stub, "ENGINE-999")

	if err == nil || !strings.HasPrefix(err.Error(), "NOT_FOUND:") {
		t.Fatalf("expected NOT_FOUND error, got %v", err)
	}
}

func TestGetMaintenanceRequestsInvalidEngineID(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
	}

	for _, engineID := range []string{"", "invalid id"} {
		_, err := getMaintenanceRequests(stub, engineID)

		if err == nil ||
			!strings.HasPrefix(err.Error(), "VALIDATION_ERROR:") {
			t.Fatalf("expected VALIDATION_ERROR, got %v", err)
		}
	}
}

func TestGetMaintenanceRequestsQueryError(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
		queryErr:       fmt.Errorf("simulated query failure"),
	}

	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

	_, err := getMaintenanceRequests(stub, "ENGINE-001")

	if err == nil || !strings.Contains(err.Error(), "simulated query failure") {
		t.Fatalf("expected query failure, got %v", err)
	}
}

func TestGetMaintenanceRequestsRejectsMissingPrimaryRecord(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
	}

	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

	indexKey, err := maintenanceRequestByEngineKey(
		stub, "ENGINE-001", "REQ-MISSING",
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := putJSONState(stub, indexKey, "REQ-MISSING"); err != nil {
		t.Fatal(err)
	}

	_, err = getMaintenanceRequests(stub, "ENGINE-001")

	if err == nil || !strings.Contains(err.Error(), "missing request") {
		t.Fatalf("expected missing primary record error, got %v", err)
	}
}

func TestGetMaintenanceRequestsRejectsCorruptedIndex(t *testing.T) {
	tests := []struct {
		name  string
		value []byte
	}{
		{"invalid JSON", []byte("{")},
		{"mismatched request ID", []byte(`"REQ-OTHER"`)},
		{"wrong JSON type", []byte(`123`)},
		{"null value", []byte(`null`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &queryTestLedgerStub{
				testLedgerStub: newTestLedgerStub(),
			}

			seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

			indexKey, err := maintenanceRequestByEngineKey(
				stub, "ENGINE-001", "REQ-001",
			)
			if err != nil {
				t.Fatal(err)
			}

			if err := stub.PutState(indexKey, tt.value); err != nil {
				t.Fatal(err)
			}

			_, err = getMaintenanceRequests(stub, "ENGINE-001")

			if err == nil ||
				!strings.Contains(err.Error(), "index") {
				t.Fatalf("expected corrupted index error, got %v", err)
			}
		})
	}
}

func TestGetMaintenanceRequestsRejectsInconsistentRecord(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*MaintenanceRequest)
	}{
		{
			name: "wrong document type",
			modify: func(r *MaintenanceRequest) {
				r.DocType = engineObjectType
			},
		},
		{
			name: "wrong engine ID",
			modify: func(r *MaintenanceRequest) {
				r.EngineID = "ENGINE-002"
			},
		},
		{
			name: "wrong request ID",
			modify: func(r *MaintenanceRequest) {
				r.RequestID = "REQ-OTHER"
			},
		},
		{
			name: "invalid timestamp",
			modify: func(r *MaintenanceRequest) {
				r.RequestedAt = "invalid-timestamp"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &queryTestLedgerStub{
				testLedgerStub: newTestLedgerStub(),
			}

			seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

			request := MaintenanceRequest{
				DocType:     maintenanceRequestObjectType,
				RequestID:   "REQ-001",
				EngineID:    "ENGINE-001",
				Status:      RequestStatusRequested,
				RequestedAt: "2026-11-27T10:00:00Z",
			}

			seedMaintenanceQueryRequest(t, stub, request)

			key, err := maintenanceRequestKey(stub, request.RequestID)
			if err != nil {
				t.Fatal(err)
			}

			// Corrupt the primary record without changing its key.
			tt.modify(&request)

			if err := putJSONState(stub, key, &request); err != nil {
				t.Fatal(err)
			}

			_, err = getMaintenanceRequests(stub, "ENGINE-001")

			if err == nil {
				t.Fatal("expected inconsistent record error")
			}
		})
	}
}
