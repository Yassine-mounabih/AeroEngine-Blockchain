package chaincode

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// queryLedgerStub extends our storage interface with composite-key queries.
type queryLedgerStub interface {
	ledgerStub
	GetStateByPartialCompositeKey(
		objectType string,
		attributes []string,
	) (shim.StateQueryIteratorInterface, error)
}

// ReadEngine retrieves one engine by its ID.
// Both Org1 and Org2 are authorized to read engine records.
func (s *SmartContract) ReadEngine(
	ctx contractapi.TransactionContextInterface,
	engineID string,
) (*Engine, error) {

	_, _, err := requireOrganization(ctx)
	if err != nil {
		return nil, err
	}

	return readEngine(ctx.GetStub(), engineID)
}

func readEngine(stub ledgerStub, engineID string) (*Engine, error) {
	engineID = strings.ToUpper(strings.TrimSpace(engineID))
	if err := validateIdentifier(engineID, "engineId"); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	key, err := engineKey(stub, engineID)
	if err != nil {
		return nil, fmt.Errorf("failed to create engine key: %w", err)
	}

	var engine Engine

	found, err := getJSONState(stub, key, &engine)
	if err != nil {
		return nil, err
	}

	if !found {
		return nil, fmt.Errorf("NOT_FOUND: engine %s does not exist", engineID)
	}

	if engine.DocType != "ENGINE" || engine.EngineID != engineID {
		return nil, fmt.Errorf("stored engine data is inconsistent for %s", engineID)
	}

	return &engine, nil
}

// GetAllEngines retrieves engine records using the ENGINE composite-key prefix.
func (s *SmartContract) GetAllEngines(
	ctx contractapi.TransactionContextInterface,
) ([]*Engine, error) {

	_, _, err := requireOrganization(ctx)
	if err != nil {
		return nil, err
	}

	return getAllEngines(ctx.GetStub())
}

func getAllEngines(stub queryLedgerStub) ([]*Engine, error) {
	iterator, err := stub.GetStateByPartialCompositeKey(
		engineObjectType,
		[]string{},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query engines: %w", err)
	}
	defer iterator.Close()

	engines := make([]*Engine, 0)

	for iterator.HasNext() {
		result, err := iterator.Next()
		if err != nil {
			return nil, fmt.Errorf("failed to read engine query result: %w", err)
		}

		if result == nil {
			return nil, fmt.Errorf("engine query returned an empty result")
		}

		var engine Engine

		if err := json.Unmarshal(result.Value, &engine); err != nil {
			return nil, fmt.Errorf("failed to deserialize engine record: %w", err)
		}

		if engine.DocType != "ENGINE" || engine.EngineID == "" {
			return nil, fmt.Errorf("encountered an invalid engine record")
		}

		expectedKey, err := engineKey(stub, engine.EngineID)
		if err != nil {
			return nil, fmt.Errorf("failed to validate engine key: %w", err)
		}

		if result.Key != expectedKey {
			return nil, fmt.Errorf("engine key does not match stored engine ID %s", engine.EngineID)
		}

		engines = append(engines, &engine)
	}

	return engines, nil
}
