package chaincode

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// GetMaintenanceHistory returns completed maintenance records for one engine.
// Both Org1 and Org2 may query the history.
func (s *SmartContract) GetMaintenanceHistory(
	ctx contractapi.TransactionContextInterface,
	engineID string,
) ([]*MaintenanceRecord, error) {
	if _, _, err := requireOrganization(ctx); err != nil {
		return nil, err
	}

	return getMaintenanceHistory(ctx.GetStub(), engineID)
}

func getMaintenanceHistory(
	stub queryLedgerStub,
	engineID string,
) ([]*MaintenanceRecord, error) {
	engineID = strings.ToUpper(strings.TrimSpace(engineID))
	if err := validateIdentifier(engineID, "engineId"); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	if _, err := readEngine(stub, engineID); err != nil {
		return nil, err
	}

	iterator, err := stub.GetStateByPartialCompositeKey(
		maintenanceRecordByEngineObjectType,
		[]string{engineID},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query maintenance history: %w", err)
	}
	if iterator == nil {
		return nil, fmt.Errorf("maintenance history query returned no iterator")
	}
	defer iterator.Close()

	// Keep each parsed timestamp alongside its record. RFC3339 strings with
	// differing offsets or fractional precision cannot be sorted as plain text.
	type timedRecord struct {
		record     *MaintenanceRecord
		recordedAt time.Time
	}
	entries := make([]timedRecord, 0)

	for iterator.HasNext() {
		entry, err := iterator.Next()
		if err != nil {
			return nil, fmt.Errorf("failed to read maintenance history index: %w", err)
		}
		if entry == nil {
			return nil, fmt.Errorf("maintenance history index returned an empty entry")
		}

		objectType, attributes, err := stub.SplitCompositeKey(entry.Key)
		if err != nil {
			return nil, fmt.Errorf("failed to split maintenance history index key: %w", err)
		}
		if objectType != maintenanceRecordByEngineObjectType ||
			len(attributes) != 2 ||
			attributes[0] != engineID {
			return nil, fmt.Errorf("inconsistent maintenance history index for engine %s", engineID)
		}

		recordID := attributes[1]
		if err := validateIdentifier(recordID, "recordId"); err != nil {
			return nil, fmt.Errorf("invalid indexed maintenance record ID: %w", err)
		}

		var indexedRecordID string
		if err := json.Unmarshal(entry.Value, &indexedRecordID); err != nil {
			return nil, fmt.Errorf("invalid maintenance history index value: %w", err)
		}
		if indexedRecordID != recordID {
			return nil, fmt.Errorf("maintenance history index does not match record %s", recordID)
		}

		key, err := maintenanceRecordKey(stub, recordID)
		if err != nil {
			return nil, fmt.Errorf("failed to create maintenance record key: %w", err)
		}
		record := new(MaintenanceRecord)
		found, err := getJSONState(stub, key, record)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf(
				"maintenance history index references missing record %s",
				recordID,
			)
		}
		if record.DocType != maintenanceRecordObjectType ||
			record.RecordID != recordID ||
			record.EngineID != engineID {
			return nil, fmt.Errorf("inconsistent maintenance record: %s", recordID)
		}

		recordedAt, err := time.Parse(time.RFC3339Nano, record.RecordedAt)
		if err != nil {
			return nil, fmt.Errorf("invalid recordedAt for record %s: %w", recordID, err)
		}
		entries = append(entries, timedRecord{
			record:     record,
			recordedAt: recordedAt,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].recordedAt.Equal(entries[j].recordedAt) {
			return entries[i].record.RecordID < entries[j].record.RecordID
		}
		return entries[i].recordedAt.Before(entries[j].recordedAt)
	})

	// make preserves [] instead of null when the engine has no records.
	records := make([]*MaintenanceRecord, len(entries))
	for i, entry := range entries {
		records[i] = entry.record
	}
	return records, nil
}
