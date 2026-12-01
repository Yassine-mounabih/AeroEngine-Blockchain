package chaincode

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-protos-go-apiv2/ledger/queryresult"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type engineHistoryTestIterator struct {
	results []*queryresult.KeyModification
	index   int
	nextErr error
	failAt  int
	closed  bool
}

func (i *engineHistoryTestIterator) HasNext() bool {
	return i.index < len(i.results)
}

func (i *engineHistoryTestIterator) Next() (*queryresult.KeyModification, error) {
	if i.nextErr != nil && i.index == i.failAt {
		return nil, i.nextErr
	}
	if !i.HasNext() {
		return nil, errors.New("no more history entries")
	}
	result := i.results[i.index]
	i.index++
	return result, nil
}

func (i *engineHistoryTestIterator) Close() error {
	i.closed = true
	return nil
}

type engineHistoryTestStub struct {
	*testLedgerStub
	results      []*queryresult.KeyModification
	queryErr     error
	nextErr      error
	failAt       int
	nilIterator  bool
	iterator     *engineHistoryTestIterator
	historyKey   string
	historyCalls int
	stateReads   int
	writes       int
}

func (s *engineHistoryTestStub) GetHistoryForKey(
	key string,
) (shim.HistoryQueryIteratorInterface, error) {
	s.historyKey = key
	s.historyCalls++
	if s.queryErr != nil {
		return nil, s.queryErr
	}
	if s.nilIterator {
		return nil, nil
	}
	s.iterator = &engineHistoryTestIterator{
		results: s.results,
		nextErr: s.nextErr,
		failAt:  s.failAt,
	}
	return s.iterator, nil
}

func (s *engineHistoryTestStub) GetState(key string) ([]byte, error) {
	s.stateReads++
	return s.testLedgerStub.GetState(key)
}

func (s *engineHistoryTestStub) PutState(key string, value []byte) error {
	s.writes++
	return s.testLedgerStub.PutState(key, value)
}

func newEngineHistoryTestStub() *engineHistoryTestStub {
	return &engineHistoryTestStub{testLedgerStub: newTestLedgerStub()}
}

func engineHistoryTestSnapshot(t *testing.T, minutes int64) []byte {
	t.Helper()
	// Include fields beyond those used for identity validation. Returning only
	// selected fields or rebuilding the snapshot would lose historical data.
	value := map[string]interface{}{
		"docType":              engineObjectType,
		"engineId":             "ENGINE-001",
		"manufacturer":         "CFM International",
		"model":                "LEAP-1A",
		"serialNumber":         "SN-001",
		"totalFlightMinutes":   minutes,
		"totalFlightCycles":    int64(4500),
		"operationalStatus":    OperationalStatusUnserviceable,
		"maintenanceStatus":    MaintenanceStatusInProgress,
		"historicalExtraField": map[string]interface{}{"source": "original snapshot"},
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func engineHistoryTestModification(
	t *testing.T,
	txID string,
	when time.Time,
	minutes int64,
) *queryresult.KeyModification {
	t.Helper()
	return &queryresult.KeyModification{
		TxId:      txID,
		Value:     engineHistoryTestSnapshot(t, minutes),
		Timestamp: timestamppb.New(when),
	}
}

func TestGetEngineHistoryPreservesSnapshotsAndLedgerOrder(t *testing.T) {
	stub := newEngineHistoryTestStub()
	// The iterator is already in ledger order. Deliberately use proposal
	// timestamps that do not follow that order, so timestamp sorting fails.
	stub.results = []*queryresult.KeyModification{
		engineHistoryTestModification(
			t, "TX-NEWEST",
			time.Date(2026, 11, 27, 11, 2, 3, 123456789, time.FixedZone("UTC+1", 3600)),
			12300,
		),
		engineHistoryTestModification(
			t, "TX-MIDDLE",
			time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC),
			12200,
		),
		engineHistoryTestModification(
			t, "TX-OLDEST",
			time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC),
			12000,
		),
	}
	expected := make([]*EngineHistoryEntry, len(stub.results))
	for i, entry := range stub.results {
		expected[i] = &EngineHistoryEntry{
			TxID:      entry.TxId,
			Timestamp: entry.Timestamp.AsTime().UTC().Format(time.RFC3339Nano),
			IsDelete:  false,
			Value:     append(json.RawMessage(nil), entry.Value...),
		}
	}
	// Check the UTC conversion independently of the conversion used above.
	expected[0].Timestamp = "2026-11-27T10:02:03.123456789Z"

	result, err := getEngineHistory(stub, " engine-001 ")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result, expected) {
		t.Fatalf("history changed snapshots, metadata or iterator order:\ngot  %+v\nwant %+v", result, expected)
	}
	key, err := engineKey(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}
	if stub.historyKey != key || stub.historyCalls != 1 {
		t.Fatalf("incorrect history lookup: key=%q calls=%d", stub.historyKey, stub.historyCalls)
	}
	if stub.stateReads != 0 {
		t.Fatal("non-empty history must not depend on the current engine state")
	}
	if stub.writes != 0 || len(stub.state) != 0 {
		t.Fatal("history query modified ledger state")
	}
	if stub.iterator == nil || !stub.iterator.closed {
		t.Fatal("history iterator was not closed")
	}

	// Iterator-owned buffers must not alias the returned raw snapshots.
	stub.results[0].Value[0] = '['
	if !reflect.DeepEqual(result[0].Value, expected[0].Value) {
		t.Fatal("returned snapshot aliases the iterator's value buffer")
	}
}

func TestGetEngineHistoryRetainsDeletionEvents(t *testing.T) {
	for _, recreated := range []bool{false, true} {
		name := "deleted engine without current state"
		if recreated {
			name = "deleted then recreated engine"
		}
		t.Run(name, func(t *testing.T) {
			stub := newEngineHistoryTestStub()
			baseTime := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
			deletion := &queryresult.KeyModification{
				TxId:      "TX-DELETE",
				Timestamp: timestamppb.New(baseTime.Add(time.Minute)),
				IsDelete:  true,
				// A deletion must return null regardless of any supplied bytes.
				Value: []byte("ignored deletion payload"),
			}
			stub.results = []*queryresult.KeyModification{
				deletion,
				engineHistoryTestModification(t, "TX-CREATE", baseTime, 100),
			}
			deletionIndex := 0
			if recreated {
				seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())
				stub.writes = 0
				stub.results = append(
					[]*queryresult.KeyModification{
						engineHistoryTestModification(t, "TX-RECREATE", baseTime.Add(2*time.Minute), 200),
					},
					stub.results...,
				)
				deletionIndex = 1
			}

			result, err := getEngineHistory(stub, "ENGINE-001")
			if err != nil {
				t.Fatal(err)
			}
			if len(result) != len(stub.results) {
				t.Fatalf("expected %d entries, got %d", len(stub.results), len(result))
			}
			for i, entry := range result {
				if entry.TxID != stub.results[i].TxId || entry.IsDelete != stub.results[i].IsDelete {
					t.Fatalf("incorrect event at position %d: %+v", i, entry)
				}
			}
			if !reflect.DeepEqual(result[deletionIndex].Value, json.RawMessage("null")) {
				t.Fatalf("deletion value must be JSON null, got %s", result[deletionIndex].Value)
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			var wire []map[string]json.RawMessage
			if err := json.Unmarshal(data, &wire); err != nil {
				t.Fatal(err)
			}
			if string(wire[deletionIndex]["value"]) != "null" {
				t.Fatal("serialized deletion did not contain value:null")
			}
			if stub.stateReads != 0 || stub.writes != 0 {
				t.Fatal("history retrieval depended on or changed current engine state")
			}
			if !stub.iterator.closed {
				t.Fatal("history iterator was not closed")
			}
		})
	}
}

func TestGetEngineHistoryDistinguishesEmptyFromMissingEngine(t *testing.T) {
	for _, exists := range []bool{false, true} {
		name := "missing engine"
		if exists {
			name = "existing engine with empty history"
		}
		t.Run(name, func(t *testing.T) {
			stub := newEngineHistoryTestStub()
			if exists {
				seedMaintenanceTestEngine(t, stub, maintenanceTestEngine())
				stub.writes = 0
			}
			result, err := getEngineHistory(stub, "ENGINE-001")
			if exists {
				if err != nil || result == nil || len(result) != 0 {
					t.Fatalf("expected empty non-nil history: result=%+v err=%v", result, err)
				}
				data, err := json.Marshal(result)
				if err != nil || string(data) != "[]" {
					t.Fatalf("expected JSON [], got %s; err=%v", data, err)
				}
			} else if err == nil || !strings.HasPrefix(err.Error(), "NOT_FOUND:") || result != nil {
				t.Fatalf("expected NOT_FOUND with no result: result=%+v err=%v", result, err)
			}
			if stub.historyCalls != 1 || stub.stateReads != 1 || stub.writes != 0 {
				t.Fatalf("unexpected query behavior: history=%d reads=%d writes=%d",
					stub.historyCalls, stub.stateReads, stub.writes)
			}
			if stub.iterator == nil || !stub.iterator.closed {
				t.Fatal("empty history iterator was not closed")
			}
		})
	}
}

func TestGetEngineHistoryValidatesIDBeforeQuery(t *testing.T) {
	for _, engineID := range []string{"", "   ", "bad id", "-ENGINE", strings.Repeat("A", 65)} {
		t.Run(engineID, func(t *testing.T) {
			stub := newEngineHistoryTestStub()
			result, err := getEngineHistory(stub, engineID)
			if err == nil || !strings.HasPrefix(err.Error(), "VALIDATION_ERROR:") || result != nil {
				t.Fatalf("expected VALIDATION_ERROR: result=%+v err=%v", result, err)
			}
			if stub.historyCalls != 0 || stub.stateReads != 0 || stub.writes != 0 {
				t.Fatal("invalid engine ID reached the ledger")
			}
		})
	}
}

func TestGetEngineHistoryPropagatesQueryAndIteratorFailures(t *testing.T) {
	queryErr := errors.New("simulated history query failure")
	nextErr := errors.New("simulated history iterator failure")
	for _, test := range []struct {
		name        string
		queryErr    error
		nextErr     error
		failAt      int
		nilIterator bool
		nilEntry    bool
	}{
		{name: "query error", queryErr: queryErr},
		{name: "nil iterator", nilIterator: true},
		{name: "nil entry", nilEntry: true},
		{name: "Next error", nextErr: nextErr},
		{name: "Next error after first result", nextErr: nextErr, failAt: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			stub := newEngineHistoryTestStub()
			stub.queryErr = test.queryErr
			stub.nextErr = test.nextErr
			stub.failAt = test.failAt
			stub.nilIterator = test.nilIterator
			when := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
			stub.results = []*queryresult.KeyModification{
				engineHistoryTestModification(t, "TX-2", when, 200),
				engineHistoryTestModification(t, "TX-1", when.Add(-time.Minute), 100),
			}
			if test.nilEntry {
				stub.results[0] = nil
			}

			result, err := getEngineHistory(stub, "ENGINE-001")
			if err == nil || result != nil {
				t.Fatalf("expected failure without partial history: result=%+v err=%v", result, err)
			}
			expectedCause := test.queryErr
			if test.nextErr != nil {
				expectedCause = test.nextErr
			}
			if expectedCause != nil && !errors.Is(err, expectedCause) {
				t.Fatalf("expected wrapped cause %v, got %v", expectedCause, err)
			}
			if stub.iterator != nil && !stub.iterator.closed {
				t.Fatal("failed query did not close its iterator")
			}
			if stub.stateReads != 0 || stub.writes != 0 {
				t.Fatal("failed history query accessed or changed current engine state")
			}
		})
	}
}

func TestGetEngineHistoryRejectsCorruptedEntries(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*queryresult.KeyModification)
	}{
		{"blank transaction ID", func(e *queryresult.KeyModification) { e.TxId = "   " }},
		{"nil timestamp", func(e *queryresult.KeyModification) { e.Timestamp = nil }},
		{"timestamp out of range", func(e *queryresult.KeyModification) {
			e.Timestamp = &timestamppb.Timestamp{Seconds: 253402300800}
		}},
		{"negative nanoseconds", func(e *queryresult.KeyModification) { e.Timestamp.Nanos = -1 }},
		{"overflowing nanoseconds", func(e *queryresult.KeyModification) { e.Timestamp.Nanos = 1000000000 }},
		{"malformed JSON", func(e *queryresult.KeyModification) { e.Value = []byte("{") }},
		{"empty snapshot", func(e *queryresult.KeyModification) { e.Value = nil }},
		{"null snapshot", func(e *queryresult.KeyModification) { e.Value = []byte("null") }},
		{"array snapshot", func(e *queryresult.KeyModification) { e.Value = []byte("[]") }},
		{"wrong document type", func(e *queryresult.KeyModification) {
			e.Value = []byte("{\"docType\":\"MAINTENANCE_RECORD\",\"engineId\":\"ENGINE-001\"}")
		}},
		{"wrong engine ID", func(e *queryresult.KeyModification) {
			e.Value = []byte("{\"docType\":\"ENGINE\",\"engineId\":\"ENGINE-OTHER\"}")
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			stub := newEngineHistoryTestStub()
			entry := engineHistoryTestModification(
				t, "TX-1", time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC), 100,
			)
			test.modify(entry)
			stub.results = []*queryresult.KeyModification{entry}
			result, err := getEngineHistory(stub, "ENGINE-001")
			if err == nil || result != nil {
				t.Fatalf("expected internal corruption error: result=%+v err=%v", result, err)
			}
			for _, prefix := range []string{
				"VALIDATION_ERROR:", "FORBIDDEN:", "NOT_FOUND:", "CONFLICT:",
			} {
				if strings.HasPrefix(err.Error(), prefix) {
					t.Fatalf("corrupt history was classified as a caller error: %v", err)
				}
			}
			if stub.iterator == nil || !stub.iterator.closed {
				t.Fatal("iterator was not closed after corrupt history")
			}
			if stub.stateReads != 0 || stub.writes != 0 {
				t.Fatal("corrupt history caused access to or writes of current state")
			}
		})
	}
}
