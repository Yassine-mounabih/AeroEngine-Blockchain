package chaincode

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func transferTestTime() time.Time {
	return maintenanceTestTime().Add(10 * time.Minute)
}

func seedTransferToMaintenance(t *testing.T, stub ledgerStub) {
	t.Helper()

	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

	_, err := requestMaintenance(
		stub,
		maintenanceTestTime(),
		"airline-client",
		validMaintenanceRequestJSON(),
	)
	if err != nil {
		t.Fatal(err)
	}
}

func seedTransferToAirline(t *testing.T, stub ledgerStub) {
	t.Helper()

	engine := maintenanceTestEngine()
	engine.CustodianMSP = Org2MSP
	engine.MaintenanceStatus = MaintenanceStatusCompleted
	engine.OperationalStatus = "UNSERVICEABLE"
	engine.LastMaintenanceRequestID = "REQ-001"
	engine.LastMaintenanceRecordID = "REC-001"

	seedMaintenanceTestEngine(t, stub, engine)

	record := MaintenanceRecord{
		DocType:     maintenanceRecordObjectType,
		RecordID:    "REC-001",
		RequestID:   "REQ-001",
		EngineID:    "ENGINE-001",
		ProviderMSP: Org2MSP,
		Outcome:     "UNSERVICEABLE",
	}

	key, err := maintenanceRecordKey(stub, record.RecordID)
	if err != nil {
		t.Fatal(err)
	}

	if err := putJSONState(stub, key, &record); err != nil {
		t.Fatal(err)
	}
}

func TestTransferEngineSuccess(t *testing.T) {
	tests := []struct {
		name         string
		seed         func(*testing.T, ledgerStub)
		callerMSP    string
		targetMSP    string
		clientID     string
		referenceID  string
		targetStatus string
	}{
		{
			name:         "Org1 to Org2",
			seed:         seedTransferToMaintenance,
			callerMSP:    Org1MSP,
			targetMSP:    Org2MSP,
			clientID:     "airline-client",
			referenceID:  "REQ-001",
			targetStatus: MaintenanceStatusAwaitingMaintenanceStart,
		},
		{
			name:         "Org2 to Org1",
			seed:         seedTransferToAirline,
			callerMSP:    Org2MSP,
			targetMSP:    Org1MSP,
			clientID:     "maintenance-client",
			referenceID:  "REC-001",
			targetStatus: MaintenanceStatusCompleted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := newTestLedgerStub()
			tt.seed(t, stub)

			before, err := readEngine(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}

			txID := strings.Repeat("a", 64)
			txTime := transferTestTime()
			timestamp := txTime.Format(time.RFC3339Nano)

			transfer, err := transferEngine(
				stub,
				txTime,
				txID,
				tt.callerMSP,
				tt.clientID,
				" engine-001 ",
				tt.targetMSP,
				strings.ToLower(tt.referenceID),
			)
			if err != nil {
				t.Fatal(err)
			}

			expected := &CustodyTransferRecord{
				DocType:       custodyTransferObjectType,
				TransferID:    txID,
				EngineID:      "ENGINE-001",
				FromMSP:       tt.callerMSP,
				ToMSP:         tt.targetMSP,
				ReferenceID:   tt.referenceID,
				TransferredBy: tt.clientID,
				TransferredAt: timestamp,
				TransactionID: txID,
			}

			if !reflect.DeepEqual(transfer, expected) {
				t.Fatalf("unexpected transfer: %+v", transfer)
			}

			// Verify persisted transfer.
			key, err := custodyTransferKey(stub, txID)
			if err != nil {
				t.Fatal(err)
			}

			var stored CustodyTransferRecord

			found, err := getJSONState(stub, key, &stored)
			if err != nil || !found {
				t.Fatalf("transfer not persisted: %v", err)
			}

			if !reflect.DeepEqual(&stored, expected) {
				t.Fatal("persisted transfer differs from expected transfer")
			}

			// Verify secondary index.
			indexKey, err := custodyTransferByEngineKey(
				stub, "ENGINE-001", txID,
			)
			if err != nil {
				t.Fatal(err)
			}

			var indexedID string

			found, err = getJSONState(stub, indexKey, &indexedID)
			if err != nil || !found || indexedID != txID {
				t.Fatalf("invalid transfer index: %v", err)
			}

			// Verify engine update and preservation of other fields.
			after, err := readEngine(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}

			before.CustodianMSP = tt.targetMSP
			before.MaintenanceStatus = tt.targetStatus
			before.UpdatedAt = timestamp
			before.UpdatedBy = tt.clientID

			if !reflect.DeepEqual(after, before) {
				t.Fatalf("unexpected engine update: %+v", after)
			}
		})
	}
}

func TestTransferEngineRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name        string
		callerMSP   string
		engineID    string
		targetMSP   string
		referenceID string
		prefix      string
	}{
		{
			"unauthorized organization",
			"Org3MSP", "ENGINE-001", Org2MSP, "REQ-001",
			"FORBIDDEN:",
		},
		{
			"empty engine ID",
			Org1MSP, "", Org2MSP, "REQ-001",
			"VALIDATION_ERROR:",
		},
		{
			"invalid engine ID",
			Org1MSP, "invalid id", Org2MSP, "REQ-001",
			"VALIDATION_ERROR:",
		},
		{
			"invalid reference ID",
			Org1MSP, "ENGINE-001", Org2MSP, "",
			"VALIDATION_ERROR:",
		},
		{
			"invalid target organization",
			Org1MSP, "ENGINE-001", "Org3MSP", "REQ-001",
			"VALIDATION_ERROR:",
		},
		{
			"same organization",
			Org1MSP, "ENGINE-001", Org1MSP, "REQ-001",
			"CONFLICT:",
		},
		{
			"missing engine",
			Org1MSP, "ENGINE-999", Org2MSP, "REQ-001",
			"NOT_FOUND:",
		},
		{
			"caller is not custodian",
			Org2MSP, "ENGINE-001", Org1MSP, "REC-001",
			"CONFLICT:",
		},
		{
			"wrong active request reference",
			Org1MSP, "ENGINE-001", Org2MSP, "REQ-999",
			"CONFLICT:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			seedTransferToMaintenance(t, stub)
			stub.writes = 0

			_, err := transferEngine(
				stub,
				transferTestTime(),
				strings.Repeat("a", 64),
				tt.callerMSP,
				"test-client",
				tt.engineID,
				tt.targetMSP,
				tt.referenceID,
			)

			if err == nil || !strings.HasPrefix(err.Error(), tt.prefix) {
				t.Fatalf("expected %s, got %v", tt.prefix, err)
			}

			if stub.writes != 0 {
				t.Fatal("rejected transfer modified ledger state")
			}
		})
	}
}

func TestTransferEngineRejectsInvalidWorkflow(t *testing.T) {
	tests := []struct {
		name        string
		seed        func(*testing.T, ledgerStub)
		callerMSP   string
		targetMSP   string
		referenceID string
		modify      func(*Engine)
		prefix      string
	}{
		{
			"maintenance not requested",
			seedTransferToMaintenance,
			Org1MSP, Org2MSP, "REQ-001",
			func(e *Engine) {
				e.MaintenanceStatus = MaintenanceStatusNone
			},
			"CONFLICT:",
		},
		{
			"no active request",
			seedTransferToMaintenance,
			Org1MSP, Org2MSP, "REQ-001",
			func(e *Engine) {
				e.ActiveMaintenanceRequestID = ""
			},
			"CONFLICT:",
		},
		{
			"missing active request record",
			seedTransferToMaintenance,
			Org1MSP, Org2MSP, "REQ-MISSING",
			func(e *Engine) {
				e.ActiveMaintenanceRequestID = "REQ-MISSING"
			},
			"NOT_FOUND:",
		},
		{
			"maintenance still in progress",
			seedTransferToAirline,
			Org2MSP, Org1MSP, "REC-001",
			func(e *Engine) {
				e.MaintenanceStatus = MaintenanceStatusInProgress
			},
			"CONFLICT:",
		},
		{
			"missing maintenance record",
			seedTransferToAirline,
			Org2MSP, Org1MSP, "REC-MISSING",
			func(e *Engine) {},
			"NOT_FOUND:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			tt.seed(t, stub)

			engine, err := readEngine(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}

			tt.modify(engine)
			seedMaintenanceTestEngine(t, stub, *engine)
			stub.writes = 0

			_, err = transferEngine(
				stub,
				transferTestTime(),
				strings.Repeat("a", 64),
				tt.callerMSP,
				"test-client",
				"ENGINE-001",
				tt.targetMSP,
				tt.referenceID,
			)

			if err == nil || !strings.HasPrefix(err.Error(), tt.prefix) {
				t.Fatalf("expected %s, got %v", tt.prefix, err)
			}

			if stub.writes != 0 {
				t.Fatal("rejected transfer modified ledger state")
			}
		})
	}
}

func TestTransferEngineRejectsInvalidRequest(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*MaintenanceRequest)
	}{
		{
			"wrong engine",
			func(r *MaintenanceRequest) {
				r.EngineID = "ENGINE-002"
			},
		},
		{
			"wrong provider",
			func(r *MaintenanceRequest) {
				r.AssignedToMSP = Org1MSP
			},
		},
		{
			"wrong request status",
			func(r *MaintenanceRequest) {
				r.Status = RequestStatusCompleted
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &maintenanceWriteTrackingStub{
				testLedgerStub: newTestLedgerStub(),
			}

			seedTransferToMaintenance(t, stub)

			key, err := maintenanceRequestKey(stub, "REQ-001")
			if err != nil {
				t.Fatal(err)
			}

			var request MaintenanceRequest

			found, err := getJSONState(stub, key, &request)
			if err != nil || !found {
				t.Fatal("maintenance request not found")
			}

			tt.modify(&request)

			if err := putJSONState(stub, key, &request); err != nil {
				t.Fatal(err)
			}

			stub.writes = 0

			_, err = transferEngine(
				stub,
				transferTestTime(),
				strings.Repeat("a", 64),
				Org1MSP,
				"airline-client",
				"ENGINE-001",
				Org2MSP,
				"REQ-001",
			)

			if err == nil || !strings.HasPrefix(err.Error(), "CONFLICT:") {
				t.Fatalf("expected CONFLICT, got %v", err)
			}

			if stub.writes != 0 {
				t.Fatal("rejected transfer modified ledger state")
			}
		})
	}
}

func TestTransferEngineRejectsRecordForAnotherEngine(t *testing.T) {
	stub := &maintenanceWriteTrackingStub{
		testLedgerStub: newTestLedgerStub(),
	}

	seedTransferToAirline(t, stub)

	key, err := maintenanceRecordKey(stub, "REC-001")
	if err != nil {
		t.Fatal(err)
	}

	var record MaintenanceRecord

	found, err := getJSONState(stub, key, &record)
	if err != nil || !found {
		t.Fatal("maintenance record not found")
	}

	record.EngineID = "ENGINE-002"

	if err := putJSONState(stub, key, &record); err != nil {
		t.Fatal(err)
	}

	stub.writes = 0

	_, err = transferEngine(
		stub,
		transferTestTime(),
		strings.Repeat("a", 64),
		Org2MSP,
		"maintenance-client",
		"ENGINE-001",
		Org1MSP,
		"REC-001",
	)

	if err == nil || !strings.HasPrefix(err.Error(), "CONFLICT:") {
		t.Fatalf("expected CONFLICT, got %v", err)
	}

	if stub.writes != 0 {
		t.Fatal("rejected transfer modified ledger state")
	}
}

func TestTransferEngineRejectsDuplicateTransferID(t *testing.T) {
	stub := &maintenanceWriteTrackingStub{
		testLedgerStub: newTestLedgerStub(),
	}

	seedTransferToMaintenance(t, stub)

	txID := strings.Repeat("a", 64)

	key, err := custodyTransferKey(stub, txID)
	if err != nil {
		t.Fatal(err)
	}

	existing := CustodyTransferRecord{
		DocType:       custodyTransferObjectType,
		TransferID:    txID,
		TransactionID: txID,
	}

	if err := putJSONState(stub, key, &existing); err != nil {
		t.Fatal(err)
	}

	stub.writes = 0

	_, err = transferEngine(
		stub,
		transferTestTime(),
		txID,
		Org1MSP,
		"airline-client",
		"ENGINE-001",
		Org2MSP,
		"REQ-001",
	)

	if err == nil || !strings.HasPrefix(err.Error(), "CONFLICT:") {
		t.Fatalf("expected CONFLICT, got %v", err)
	}

	if stub.writes != 0 {
		t.Fatal("duplicate transfer modified ledger state")
	}
}
