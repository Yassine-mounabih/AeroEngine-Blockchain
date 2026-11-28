package chaincode

import (
	"reflect"
	"strings"
	"testing"
)

type testLedgerStub struct {
	state map[string][]byte
}

func newTestLedgerStub() *testLedgerStub {
	return &testLedgerStub{
		state: make(map[string][]byte),
	}
}

func (s *testLedgerStub) CreateCompositeKey(objectType string, attributes []string) (string, error) {
	parts := append([]string{objectType}, attributes...)
	return strings.Join(parts, "\x00"), nil
}

func (s *testLedgerStub) SplitCompositeKey(key string) (string, []string, error) {
	parts := strings.Split(key, "\x00")
	return parts[0], parts[1:], nil
}

func (s *testLedgerStub) PutState(key string, value []byte) error {
	s.state[key] = append([]byte(nil), value...)
	return nil
}

func (s *testLedgerStub) GetState(key string) ([]byte, error) {
	value, exists := s.state[key]
	if !exists {
		return nil, nil
	}
	return append([]byte(nil), value...), nil
}

func TestEngineCompositeKey(t *testing.T) {
	stub := newTestLedgerStub()

	key, err := engineKey(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	objectType, attributes, err := stub.SplitCompositeKey(key)
	if err != nil {
		t.Fatal(err)
	}

	if objectType != engineObjectType {
		t.Errorf("expected %q, got %q", engineObjectType, objectType)
	}

	if !reflect.DeepEqual(attributes, []string{"ENGINE-001"}) {
		t.Errorf("unexpected attributes: %v", attributes)
	}
}

func TestMaintenanceRecordByEngineKey(t *testing.T) {
	stub := newTestLedgerStub()

	key, err := maintenanceRecordByEngineKey(stub, "ENGINE-001", "RECORD-001")
	if err != nil {
		t.Fatal(err)
	}

	objectType, attributes, err := stub.SplitCompositeKey(key)
	if err != nil {
		t.Fatal(err)
	}

	if objectType != maintenanceRecordByEngineObjectType {
		t.Errorf("unexpected object type: %s", objectType)
	}

	expected := []string{"ENGINE-001", "RECORD-001"}
	if !reflect.DeepEqual(attributes, expected) {
		t.Errorf("expected %v, got %v", expected, attributes)
	}
}

func TestJSONStateRoundTrip(t *testing.T) {
	stub := newTestLedgerStub()

	key, err := engineKey(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	expected := Engine{
		DocType:           "ENGINE",
		EngineID:          "ENGINE-001",
		Manufacturer:      "CFM International",
		Model:             "LEAP-1A",
		SerialNumber:      "SN-001",
		OperationalStatus: OperationalStatusServiceable,
		MaintenanceStatus: MaintenanceStatusNone,
	}

	if err := putJSONState(stub, key, &expected); err != nil {
		t.Fatal(err)
	}

	var actual Engine

	found, err := getJSONState(stub, key, &actual)
	if err != nil {
		t.Fatal(err)
	}

	if !found {
		t.Fatal("expected engine to be found")
	}

	if !reflect.DeepEqual(expected, actual) {
		t.Errorf("expected %+v, got %+v", expected, actual)
	}
}

func TestGetJSONStateMissingKey(t *testing.T) {
	stub := newTestLedgerStub()
	key, err := engineKey(stub, "MISSING-ENGINE")
	if err != nil {
		t.Fatal(err)
	}

	var engine Engine
	found, err := getJSONState(stub, key, &engine)

	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Error("expected found=false")
	}
}

func TestGetJSONStateInvalidJSON(t *testing.T) {
	stub := newTestLedgerStub()
	key, err := engineKey(stub, "ENGINE-001")
	if err != nil {
		t.Fatal(err)
	}

	stub.state[key] = []byte("{invalid JSON")

	var engine Engine
	found, err := getJSONState(stub, key, &engine)

	if err == nil {
		t.Fatal("expected JSON decoding error")
	}
	if found {
		t.Error("expected found=false")
	}
}

func TestCreateLedgerKeyRejectsEmptyObjectType(t *testing.T) {
	stub := newTestLedgerStub()

	_, err := createLedgerKey(stub, "")
	if err == nil {
		t.Fatal("expected empty object type to be rejected")
	}
}
