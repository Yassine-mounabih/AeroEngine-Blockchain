package chaincode

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

func (s *SmartContract) GetMaintenanceRequests(
	ctx contractapi.TransactionContextInterface,
	engineID string,
) ([]*MaintenanceRequest, error) {
	if _, _, err := requireOrganization(ctx); err != nil {
		return nil, err
	}

	return getMaintenanceRequests(ctx.GetStub(), engineID)
}

func getMaintenanceRequests(
	stub queryLedgerStub,
	engineID string,
) ([]*MaintenanceRequest, error) {
	engineID = strings.ToUpper(strings.TrimSpace(engineID))

	if err := validateIdentifier(engineID, "engineId"); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	// Validate the engine ID and verify that the engine exists.
	if _, err := readEngine(stub, engineID); err != nil {
		return nil, err
	}

	iterator, err := stub.GetStateByPartialCompositeKey(
		maintenanceRequestByEngineObjectType,
		[]string{engineID},
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query maintenance requests: %w", err)
	}
	defer iterator.Close()

	requests := make([]*MaintenanceRequest, 0)
	requestTimes := make(map[string]time.Time)

	for iterator.HasNext() {
		entry, err := iterator.Next()
		if err != nil {
			return nil, fmt.Errorf("failed to read maintenance request index: %w", err)
		}

		objectType, attributes, err := stub.SplitCompositeKey(entry.Key)
		if err != nil {
			return nil, err
		}

		// Validate the secondary index key.
		if objectType != maintenanceRequestByEngineObjectType ||
			len(attributes) != 2 ||
			attributes[0] != engineID {
			return nil, fmt.Errorf(
				"inconsistent maintenance request index for engine %s",
				engineID,
			)
		}

		requestID := attributes[1]

		if err := validateIdentifier(requestID, "requestId"); err != nil {
			return nil, fmt.Errorf("invalid indexed request ID: %w", err)
		}

		// Verify that the index value matches its key.
		var indexedRequestID string

		if err := json.Unmarshal(entry.Value, &indexedRequestID); err != nil {
			return nil, fmt.Errorf("invalid maintenance request index value: %w", err)
		}

		if indexedRequestID != requestID {
			return nil, fmt.Errorf(
				"maintenance request index mismatch: %s",
				requestID,
			)
		}

		// Resolve the primary maintenance request record.
		key, err := maintenanceRequestKey(stub, requestID)
		if err != nil {
			return nil, err
		}

		request := new(MaintenanceRequest)

		found, err := getJSONState(stub, key, request)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf(
				"maintenance request index references missing request %s",
				requestID,
			)
		}

		if request.DocType != maintenanceRequestObjectType ||
			request.RequestID != requestID ||
			request.EngineID != engineID {
			return nil, fmt.Errorf(
				"inconsistent maintenance request record: %s",
				requestID,
			)
		}

		requestedAt, err := time.Parse(
			time.RFC3339Nano,
			request.RequestedAt,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid requestedAt for request %s: %w",
				requestID,
				err,
			)
		}

		requestTimes[requestID] = requestedAt
		requests = append(requests, request)
	}

	// Oldest to newest, with request ID as a deterministic tie-breaker.
	sort.Slice(requests, func(i, j int) bool {
		left := requestTimes[requests[i].RequestID]
		right := requestTimes[requests[j].RequestID]

		if left.Equal(right) {
			return requests[i].RequestID < requests[j].RequestID
		}

		return left.Before(right)
	})

	return requests, nil
}
