package chaincode

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-protos-go-apiv2/ledger/queryresult"
)

func maintenanceHistoryTestRecord(id, engineID, recordedAt string) MaintenanceRecord {
	return MaintenanceRecord{
		DocType:                    maintenanceRecordObjectType,
		RecordID:                   id,
		RequestID:                  "REQ-" + id,
		EngineID:                   engineID,
		ProviderMSP:                Org2MSP,
		TechnicianReference:        "TECH-042",
		WorkOrderReference:         "WO-" + id,
		MaintenanceType:            "SCHEDULED_INSPECTION",
		Findings:                   "Filter contamination",
		ActionsPerformed:           "Filter replaced",
		PartsReplaced:              []PartReplacement{},
		FlightMinutesAtMaintenance: 12000,
		FlightCyclesAtMaintenance:  4500,
		Outcome:                    MaintenanceOutcomeServiceable,
		WorkCompletedAt:            recordedAt,
		EvidenceHashes:             []string{},
		RegulatoryReferences:       []string{},
		RecordedAt:                 recordedAt,
		RecordedBy:                 "maintenance-client",
		TransactionID:              "TX-" + id,
	}
}

func seedMaintenanceHistoryTestRecord(
	t *testing.T,
	stub ledgerStub,
	record MaintenanceRecord,
) (string, string) {
	t.Helper()
	key, err := maintenanceRecordKey(stub, record.RecordID)
	if err != nil {
		t.Fatal(err)
	}
	if err := putJSONState(stub, key, &record); err != nil {
		t.Fatal(err)
	}
	indexKey, err := maintenanceRecordByEngineKey(
		stub, record.EngineID, record.RecordID,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := putJSONState(stub, indexKey, record.RecordID); err != nil {
		t.Fatal(err)
	}
	return key, indexKey
}

func newMaintenanceHistoryTestStub(t *testing.T) *queryTestLedgerStub {
	t.Helper()
	stub := &queryTestLedgerStub{testLedgerStub: newTestLedgerStub()}
	seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())
	return stub
}

func TestGetMaintenanceHistoryOrdersAndIsolatesRecords(t *testing.T) {
	stub := newMaintenanceHistoryTestStub(t)
	otherEngine := maintenanceTestEngine()
	otherEngine.EngineID = "ENGINE-002"
	seedMaintenanceTestEngine(t, stub, otherEngine)

	records := []MaintenanceRecord{
		maintenanceHistoryTestRecord("REC-A", "ENGINE-001", "2026-11-27T10:00:01Z"),
		maintenanceHistoryTestRecord("REC-C", "ENGINE-001", "2026-11-27T10:00:00.1Z"),
		// Same instant as REC-C, with another offset and fractional precision.
		maintenanceHistoryTestRecord("REC-B", "ENGINE-001", "2026-11-27T11:00:00.100+01:00"),
		maintenanceHistoryTestRecord("REC-D", "ENGINE-001", "2026-11-27T10:00:00Z"),
		maintenanceHistoryTestRecord("REC-OTHER", "ENGINE-002", "2026-11-26T10:00:00Z"),
	}
	for _, record := range records {
		seedMaintenanceHistoryTestRecord(t, stub, record)
	}
	before := make(map[string][]byte, len(stub.state))
	for key, value := range stub.state {
		before[key] = append([]byte(nil), value...)
	}

	result, err := getMaintenanceHistory(stub, " engine-001 ")
	if err != nil {
		t.Fatal(err)
	}
	expected := []*MaintenanceRecord{
		&records[3], &records[2], &records[1], &records[0],
	}
	if !reflect.DeepEqual(result, expected) {
		var ids []string
		for _, record := range result {
			if record != nil {
				ids = append(ids, record.RecordID)
			}
		}
		t.Fatalf("incorrect history records or order: IDs=%v; want REC-D, REC-B, REC-C, REC-A", ids)
	}
	if !reflect.DeepEqual(stub.state, before) {
		t.Fatal("history query modified ledger state")
	}
}

func TestGetMaintenanceHistoryAfterRecordMaintenance(t *testing.T) {
	baseStub := newRecordMaintenanceTestStub(t)
	created, err := recordMaintenance(
		baseStub,
		recordMaintenanceTestTime(),
		strings.Repeat("c", 64),
		"maintenance-client",
		recordMaintenanceTestJSON(t, validRecordMaintenanceTestInput()),
	)
	if err != nil {
		t.Fatal(err)
	}

	stub := &queryTestLedgerStub{testLedgerStub: baseStub.testLedgerStub}
	result, err := getMaintenanceHistory(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}
	// The existing fixture seeds an older REC-PREVIOUS record and index.
	if len(result) != 2 {
		t.Fatalf("expected previous and newly created records, got %d", len(result))
	}
	if result[0].RecordID != "REC-PREVIOUS" {
		t.Fatalf("expected REC-PREVIOUS first, got %s", result[0].RecordID)
	}
	if !reflect.DeepEqual(result[1], created) {
		t.Fatalf("queried record differs from completed maintenance: %+v", result[1])
	}
}

func TestGetMaintenanceHistoryEmpty(t *testing.T) {
	result, err := getMaintenanceHistory(newMaintenanceHistoryTestStub(t), "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || len(result) != 0 {
		t.Fatalf("expected empty non-nil history, got %+v", result)
	}
	data, err := json.Marshal(result)
	if err != nil || string(data) != "[]" {
		t.Fatalf("expected JSON [], got %s; err=%v", data, err)
	}
}

func TestGetMaintenanceHistoryRejectsInvalidOrMissingEngine(t *testing.T) {
	for _, test := range []struct {
		name     string
		engineID string
		prefix   string
	}{
		{"empty ID", "", "VALIDATION_ERROR:"},
		{"whitespace ID", "   ", "VALIDATION_ERROR:"},
		{"invalid ID", "bad id", "VALIDATION_ERROR:"},
		{"missing engine", "ENGINE-999", "NOT_FOUND:"},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := &queryTestLedgerStub{testLedgerStub: newTestLedgerStub()}
			result, err := getMaintenanceHistory(stub, test.engineID)
			if err == nil || !strings.HasPrefix(err.Error(), test.prefix) {
				t.Fatalf("expected %s, got %v", test.prefix, err)
			}
			if result != nil {
				t.Fatal("failed query returned a history collection")
			}
		})
	}
}

func TestGetMaintenanceHistoryPropagatesQueryError(t *testing.T) {
	stub := newMaintenanceHistoryTestStub(t)
	queryErr := errors.New("simulated history query failure")
	stub.queryErr = queryErr
	_, err := getMaintenanceHistory(stub, "ENGINE-001")
	if !errors.Is(err, queryErr) {
		t.Fatalf("expected wrapped query error, got %v", err)
	}
}

func TestGetMaintenanceHistoryRejectsCorruptedState(t *testing.T) {
	tests := []struct {
		name           string
		indexValue     []byte
		primaryValue   []byte
		missingPrimary bool
		attributes     []string
		modifyRecord   func(*MaintenanceRecord)
	}{
		{name: "malformed index JSON", indexValue: []byte("{")},
		{name: "mismatched index ID", indexValue: []byte("\"REC-OTHER\"")},
		{name: "wrong index JSON type", indexValue: []byte("123")},
		{name: "null index value", indexValue: []byte("null")},
		{name: "missing primary record", missingPrimary: true},
		{name: "malformed primary JSON", primaryValue: []byte("{")},
		{
			name:       "extra index attribute",
			attributes: []string{"ENGINE-001", "REC-001", "EXTRA"},
		},
		{
			name:       "invalid indexed record ID",
			attributes: []string{"ENGINE-001", "bad id"},
		},
		{
			name: "wrong document type",
			modifyRecord: func(r *MaintenanceRecord) {
				r.DocType = engineObjectType
			},
		},
		{
			name: "wrong record ID",
			modifyRecord: func(r *MaintenanceRecord) {
				r.RecordID = "REC-OTHER"
			},
		},
		{
			name: "wrong engine ID",
			modifyRecord: func(r *MaintenanceRecord) {
				r.EngineID = "ENGINE-002"
			},
		},
		{
			name: "invalid recordedAt",
			modifyRecord: func(r *MaintenanceRecord) {
				r.RecordedAt = "invalid-timestamp"
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := newMaintenanceHistoryTestStub(t)
			record := maintenanceHistoryTestRecord(
				"REC-001", "ENGINE-001", "2026-11-27T10:00:00Z",
			)
			key, indexKey := seedMaintenanceHistoryTestRecord(t, stub, record)

			if test.modifyRecord != nil {
				test.modifyRecord(&record)
				if err := putJSONState(stub, key, &record); err != nil {
					t.Fatal(err)
				}
			}
			if test.primaryValue != nil {
				stub.state[key] = test.primaryValue
			}
			if test.missingPrimary {
				delete(stub.state, key)
			}
			if test.indexValue != nil {
				stub.state[indexKey] = test.indexValue
			}
			if test.attributes != nil {
				delete(stub.state, indexKey)
				badKey, err := stub.CreateCompositeKey(
					maintenanceRecordByEngineObjectType, test.attributes,
				)
				if err != nil {
					t.Fatal(err)
				}
				if err := putJSONState(stub, badKey, "REC-001"); err != nil {
					t.Fatal(err)
				}
			}

			result, err := getMaintenanceHistory(stub, "ENGINE-001")
			if err == nil || result != nil {
				t.Fatalf("expected an internal consistency error, got result=%+v err=%v", result, err)
			}
			for _, prefix := range []string{
				"VALIDATION_ERROR:", "FORBIDDEN:", "NOT_FOUND:", "CONFLICT:",
			} {
				if strings.HasPrefix(err.Error(), prefix) {
					t.Fatalf("stored corruption was incorrectly classified as %s: %v", prefix, err)
				}
			}
		})
	}
}

// Extend the existing iterator only to inject errors and observe closure.
type maintenanceHistoryTestIterator struct {
	*mockStateQueryIterator
	nextErr error
	closed  bool
}

func (i *maintenanceHistoryTestIterator) Next() (*queryresult.KV, error) {
	if i.nextErr != nil {
		return nil, i.nextErr
	}
	return i.mockStateQueryIterator.Next()
}

func (i *maintenanceHistoryTestIterator) Close() error {
	i.closed = true
	return nil
}

type maintenanceHistoryIteratorStub struct {
	*testLedgerStub
	iterator shim.StateQueryIteratorInterface
}

func (s *maintenanceHistoryIteratorStub) GetStateByPartialCompositeKey(
	objectType string,
	attributes []string,
) (shim.StateQueryIteratorInterface, error) {
	return s.iterator, nil
}

func TestGetMaintenanceHistoryHandlesIteratorLifecycle(t *testing.T) {
	nextErr := errors.New("simulated iterator failure")
	for _, test := range []struct {
		name        string
		results     []*queryresult.KV
		nextErr     error
		nilIterator bool
		wantError   bool
	}{
		{name: "empty iterator closes"},
		{
			name:      "Next error closes",
			results:   []*queryresult.KV{nil},
			nextErr:   nextErr,
			wantError: true,
		},
		{
			name:      "nil entry closes",
			results:   []*queryresult.KV{nil},
			wantError: true,
		},
		{name: "nil iterator", nilIterator: true, wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			iterator := &maintenanceHistoryTestIterator{
				mockStateQueryIterator: &mockStateQueryIterator{results: test.results},
				nextErr:                test.nextErr,
			}
			stub := &maintenanceHistoryIteratorStub{
				testLedgerStub: newTestLedgerStub(),
				iterator:       iterator,
			}
			if test.nilIterator {
				stub.iterator = nil
			}
			seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())

			result, err := getMaintenanceHistory(stub, "ENGINE-001")
			if (err != nil) != test.wantError {
				t.Fatalf("wantError=%v, got %v", test.wantError, err)
			}
			if test.nextErr != nil && !errors.Is(err, test.nextErr) {
				t.Fatalf("expected wrapped iterator error, got %v", err)
			}
			if test.wantError && result != nil {
				t.Fatal("failed query returned a partial collection")
			}
			if !test.nilIterator && !iterator.closed {
				t.Fatal("query did not close its iterator")
			}
		})
	}
}
