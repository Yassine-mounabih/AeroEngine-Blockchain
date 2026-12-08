package chaincode

import (
	"encoding/json"
	"fmt"
)

// Only the Fabric stub methods required by our storage helpers.
type ledgerStub interface {
	CreateCompositeKey(string, []string) (string, error)
	SplitCompositeKey(string) (string, []string, error)
	PutState(string, []byte) error
	GetState(string) ([]byte, error)
}

const (
	engineObjectType                     = "ENGINE"
	engineSerialIndexObjectType          = "ENGINE_SERIAL"
	maintenanceRequestObjectType         = "MAINTENANCE_REQUEST"
	maintenanceRequestByEngineObjectType = "MAINTENANCE_REQUEST_BY_ENGINE"
	maintenanceRecordObjectType          = "MAINTENANCE_RECORD"
	maintenanceRecordByEngineObjectType  = "MAINTENANCE_RECORD_BY_ENGINE"
	custodyTransferObjectType            = "CUSTODY_TRANSFER"
	custodyTransferByEngineObjectType    = "CUSTODY_TRANSFER_BY_ENGINE"
)

func createLedgerKey(stub ledgerStub, objectType string, attributes ...string) (string, error) {
	if objectType == "" {
		return "", fmt.Errorf("ledger object type cannot be empty")
	}
	return stub.CreateCompositeKey(objectType, attributes)
}

func engineKey(stub ledgerStub, engineID string) (string, error) {
	return createLedgerKey(stub, engineObjectType, engineID)
}

func engineSerialIndexKey(stub ledgerStub, serialNumber string) (string, error) {
	return createLedgerKey(stub, engineSerialIndexObjectType, serialNumber)
}

func maintenanceRequestKey(stub ledgerStub, requestID string) (string, error) {
	return createLedgerKey(stub, maintenanceRequestObjectType, requestID)
}

func maintenanceRequestByEngineKey(stub ledgerStub, engineID, requestID string) (string, error) {
	return createLedgerKey(stub, maintenanceRequestByEngineObjectType, engineID, requestID)
}

func maintenanceRecordKey(stub ledgerStub, recordID string) (string, error) {
	return createLedgerKey(stub, maintenanceRecordObjectType, recordID)
}

func maintenanceRecordByEngineKey(stub ledgerStub, engineID, recordID string) (string, error) {
	return createLedgerKey(stub, maintenanceRecordByEngineObjectType, engineID, recordID)
}

func custodyTransferKey(stub ledgerStub, transferID string) (string, error) {
	return createLedgerKey(stub, custodyTransferObjectType, transferID)
}

func custodyTransferByEngineKey(stub ledgerStub, engineID, transferID string) (string, error) {
	return createLedgerKey(stub, custodyTransferByEngineObjectType, engineID, transferID)
}

func putJSONState(stub ledgerStub, key string, value interface{}) error {
	if key == "" {
		return fmt.Errorf("ledger key cannot be empty")
	}

	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to serialize ledger value: %w", err)
	}

	if err := stub.PutState(key, data); err != nil {
		return fmt.Errorf("failed to write ledger state: %w", err)
	}

	return nil
}

func getJSONState(stub ledgerStub, key string, result interface{}) (bool, error) {
	if key == "" {
		return false, fmt.Errorf("ledger key cannot be empty")
	}

	data, err := stub.GetState(key)
	if err != nil {
		return false, fmt.Errorf("failed to read ledger state: %w", err)
	}

	if data == nil {
		return false, nil
	}

	if err := json.Unmarshal(data, result); err != nil {
		return false, fmt.Errorf("failed to deserialize ledger state: %w", err)
	}

	return true, nil
}
