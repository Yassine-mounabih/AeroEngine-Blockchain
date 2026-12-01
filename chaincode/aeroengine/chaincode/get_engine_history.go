package chaincode

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/hyperledger/fabric-chaincode-go/v2/shim"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

type historyLedgerStub interface {
	ledgerStub
	GetHistoryForKey(string) (shim.HistoryQueryIteratorInterface, error)
}

// GetEngineHistory returns the engine's full historical snapshots.
// Both Org1 and Org2 may query this read-only transaction.
func (s *SmartContract) GetEngineHistory(
	ctx contractapi.TransactionContextInterface,
	engineID string,
) ([]*EngineHistoryEntry, error) {
	if _, _, err := requireOrganization(ctx); err != nil {
		return nil, err
	}

	return getEngineHistory(ctx.GetStub(), engineID)
}

func getEngineHistory(
	stub historyLedgerStub,
	engineID string,
) ([]*EngineHistoryEntry, error) {
	engineID = strings.ToUpper(strings.TrimSpace(engineID))
	if err := validateIdentifier(engineID, "engineId"); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	key, err := engineKey(stub, engineID)
	if err != nil {
		return nil, fmt.Errorf("failed to create engine history key: %w", err)
	}

	// Query history before current state: deleting an engine must not hide
	// its historical snapshots or deletion entry.
	iterator, err := stub.GetHistoryForKey(key)
	if err != nil {
		return nil, fmt.Errorf("failed to query engine history: %w", err)
	}
	if iterator == nil {
		return nil, fmt.Errorf("engine history query returned no iterator")
	}
	defer iterator.Close()

	history := make([]*EngineHistoryEntry, 0)
	for iterator.HasNext() {
		modification, err := iterator.Next()
		if err != nil {
			return nil, fmt.Errorf("failed to read engine history: %w", err)
		}
		if modification == nil {
			return nil, fmt.Errorf("engine history returned an empty entry")
		}
		if strings.TrimSpace(modification.TxId) == "" {
			return nil, fmt.Errorf("engine history entry has no transaction ID")
		}
		if err := modification.Timestamp.CheckValid(); err != nil {
			return nil, fmt.Errorf(
				"invalid timestamp for engine history transaction %s: %w",
				modification.TxId,
				err,
			)
		}

		value := json.RawMessage("null")
		if !modification.IsDelete {
			var engine Engine
			if err := json.Unmarshal(modification.Value, &engine); err != nil {
				return nil, fmt.Errorf(
					"invalid engine history JSON in transaction %s: %w",
					modification.TxId,
					err,
				)
			}
			if engine.DocType != engineObjectType || engine.EngineID != engineID {
				return nil, fmt.Errorf(
					"inconsistent engine history record in transaction %s",
					modification.TxId,
				)
			}
			// Keep every historical JSON field and own the bytes independently
			// of the iterator's buffers.
			value = append(json.RawMessage(nil), modification.Value...)
		}

		history = append(history, &EngineHistoryEntry{
			TxID:      modification.TxId,
			Timestamp: modification.Timestamp.AsTime().UTC().Format(time.RFC3339Nano),
			IsDelete:  modification.IsDelete,
			Value:     value,
		})
	}

	// Fabric v2+ supplies newest-first transaction order. Preserve that order;
	// sorting client-provided proposal timestamps could rearrange history.
	if len(history) == 0 {
		// Distinguish a missing engine from an existing engine for which no
		// history is available. Nonempty deletion history remains accessible.
		if _, err := readEngine(stub, engineID); err != nil {
			return nil, err
		}
	}

	return history, nil
}
