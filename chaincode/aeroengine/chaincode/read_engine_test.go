package chaincode

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-protos-go-apiv2/ledger/queryresult"
)

type queryTestLedgerStub struct {
	*testLedgerStub
	queryErr error
}

type mockStateQueryIterator struct {
	results []*queryresult.KV
	index   int
}

func (i *mockStateQueryIterator) HasNext() bool {
	return i.index < len(i.results)
}

func (i *mockStateQueryIterator) Next() (*queryresult.KV, error) {
	if !i.HasNext() {
		return nil, fmt.Errorf("no more results")
	}

	result := i.results[i.index]
	i.index++

	return result, nil
}

func (i *mockStateQueryIterator) Close() error {
	return nil
}

func (s *queryTestLedgerStub) GetStateByPartialCompositeKey(
	objectType string,
	attributes []string,
) (shim.StateQueryIteratorInterface, error) {

	if s.queryErr != nil {
		return nil, s.queryErr
	}

	parts := append([]string{objectType}, attributes...)
	prefix := strings.Join(parts, "\x00") + "\x00"

	keys := make([]string, 0)

	for key := range s.state {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}

	sort.Strings(keys)

	results := make([]*queryresult.KV, 0, len(keys))

	for _, key := range keys {
		results = append(results, &queryresult.KV{
			Key:   key,
			Value: s.state[key],
		})
	}

	return &mockStateQueryIterator{
		results: results,
	}, nil
}

func TestReadEngineSuccess(t *testing.T) {
	stub := newTestLedgerStub()

	expected := Engine{
		DocType:           "ENGINE",
		EngineID:          "ENGINE-001",
		Manufacturer:      "CFM International",
		Model:             "LEAP-1A",
		SerialNumber:      "SN-001",
		OperationalStatus: OperationalStatusServiceable,
		MaintenanceStatus: MaintenanceStatusNone,
	}

	key, err := engineKey(stub, expected.EngineID)
	if err != nil {
		t.Fatal(err)
	}

	if err := putJSONState(stub, key, &expected); err != nil {
		t.Fatal(err)
	}

	actual, err := readEngine(stub, "ENGINE-001")
	if err != nil {
		t.Fatalf("readEngine failed: %v", err)
	}

	if actual.EngineID != expected.EngineID {
		t.Errorf("expected engine ID %s, got %s", expected.EngineID, actual.EngineID)
	}

	if actual.SerialNumber != expected.SerialNumber {
		t.Errorf("expected serial number %s, got %s", expected.SerialNumber, actual.SerialNumber)
	}
}

func TestReadEngineMissing(t *testing.T) {
	stub := newTestLedgerStub()

	_, err := readEngine(stub, "MISSING-ENGINE")

	if err == nil {
		t.Fatal("expected an error for a missing engine")
	}

	if !strings.HasPrefix(err.Error(), "NOT_FOUND:") {
		t.Fatalf("expected NOT_FOUND error, got: %v", err)
	}
}

func TestReadEngineRejectsInconsistentRecord(t *testing.T) {
	stub := newTestLedgerStub()

	key, err := engineKey(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	inconsistent := Engine{
		DocType:  "MAINTENANCE_RECORD",
		EngineID: "ENGINE-001",
	}

	if err := putJSONState(stub, key, &inconsistent); err != nil {
		t.Fatal(err)
	}

	_, err = readEngine(stub, "ENGINE-001")

	if err == nil {
		t.Fatal("expected inconsistent record to be rejected")
	}
}

func TestGetAllEnginesSuccess(t *testing.T) {
	baseStub := newTestLedgerStub()

	expectedIDs := []string{
		"ENGINE-001",
		"ENGINE-002",
		"ENGINE-003",
	}

	for _, id := range expectedIDs {
		engine := Engine{
			DocType:           "ENGINE",
			EngineID:          id,
			Manufacturer:      "CFM International",
			Model:             "LEAP-1A",
			SerialNumber:      "SN-" + id,
			OperationalStatus: OperationalStatusServiceable,
			MaintenanceStatus: MaintenanceStatusNone,
		}

		key, err := engineKey(baseStub, id)
		if err != nil {
			t.Fatal(err)
		}

		if err := putJSONState(baseStub, key, &engine); err != nil {
			t.Fatal(err)
		}
	}

	// An unrelated object type must not appear in the engine query.
	serialKey, err := engineSerialIndexKey(baseStub, "SN-OTHER")
	if err != nil {
		t.Fatal(err)
	}

	if err := putJSONState(baseStub, serialKey, "ENGINE-OTHER"); err != nil {
		t.Fatal(err)
	}

	stub := &queryTestLedgerStub{
		testLedgerStub: baseStub,
	}

	engines, err := getAllEngines(stub)
	if err != nil {
		t.Fatalf("getAllEngines failed: %v", err)
	}

	if len(engines) != len(expectedIDs) {
		t.Fatalf("expected %d engines, got %d", len(expectedIDs), len(engines))
	}

	for i, expectedID := range expectedIDs {
		if engines[i].EngineID != expectedID {
			t.Errorf("expected engine %s at position %d, got %s",
				expectedID, i, engines[i].EngineID)
		}
	}
}

func TestGetAllEnginesEmpty(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
	}

	engines, err := getAllEngines(stub)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if engines == nil {
		t.Fatal("expected an empty slice, got nil")
	}

	if len(engines) != 0 {
		t.Errorf("expected zero engines, got %d", len(engines))
	}
}

func TestGetAllEnginesRejectsInvalidJSON(t *testing.T) {
	baseStub := newTestLedgerStub()

	key, err := engineKey(baseStub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	baseStub.state[key] = []byte("{invalid JSON")

	stub := &queryTestLedgerStub{
		testLedgerStub: baseStub,
	}

	_, err = getAllEngines(stub)

	if err == nil {
		t.Fatal("expected invalid JSON to be rejected")
	}
}

func TestGetAllEnginesQueryError(t *testing.T) {
	stub := &queryTestLedgerStub{
		testLedgerStub: newTestLedgerStub(),
		queryErr:       fmt.Errorf("simulated query failure"),
	}

	_, err := getAllEngines(stub)

	if err == nil {
		t.Fatal("expected query error to be returned")
	}
}

func TestGetAllEnginesRejectsInvalidRecord(t *testing.T) {
	baseStub := newTestLedgerStub()

	key, err := engineKey(baseStub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	invalid := Engine{
		DocType:  "MAINTENANCE_RECORD",
		EngineID: "ENGINE-001",
	}

	if err := putJSONState(baseStub, key, &invalid); err != nil {
		t.Fatal(err)
	}

	stub := &queryTestLedgerStub{
		testLedgerStub: baseStub,
	}

	_, err = getAllEngines(stub)
	if err == nil {
		t.Fatal("expected invalid engine record to be rejected")
	}
}

func TestReadEngineInvalidIdentifierPrefix(t *testing.T) {
	for _, id := range []string{"", "   ", "INVALID/ID"} {
		_, err := readEngine(newTestLedgerStub(), id)
		if err == nil || !strings.HasPrefix(err.Error(), "VALIDATION_ERROR:") {
			t.Errorf("id %q: expected VALIDATION_ERROR, got %v", id, err)
		}
	}
}
