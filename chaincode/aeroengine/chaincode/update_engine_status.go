package chaincode

import (
	"fmt"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

func (s *SmartContract) UpdateEngineStatus(
	ctx contractapi.TransactionContextInterface,
	engineID, newStatus, reason, evidenceHash string,
) (*Engine, error) {
	callerMSP, clientID, err := requireOrganization(ctx)
	if err != nil {
		return nil, err
	}

	stub := ctx.GetStub()

	txTimestamp, err := stub.GetTxTimestamp()
	if err != nil {
		return nil, fmt.Errorf(
			"failed to retrieve transaction timestamp: %w", err,
		)
	}
	if txTimestamp == nil {
		return nil, fmt.Errorf("transaction timestamp is missing")
	}

	transactionTime := time.Unix(
		txTimestamp.Seconds,
		int64(txTimestamp.Nanos),
	).UTC()

	return updateEngineStatus(
		stub,
		transactionTime,
		callerMSP,
		clientID,
		engineID,
		newStatus,
		reason,
		evidenceHash,
	)
}

func updateEngineStatus(
	stub ledgerStub,
	transactionTime time.Time,
	callerMSP, clientID string,
	engineID, newStatus, reason, evidenceHash string,
) (*Engine, error) {
	if transactionTime.IsZero() {
		return nil, fmt.Errorf("transaction timestamp is missing")
	}

	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("caller identity is empty")
	}

	if callerMSP != Org1MSP && callerMSP != Org2MSP {
		return nil, fmt.Errorf(
			"FORBIDDEN: organization %s is not authorized",
			callerMSP,
		)
	}

	engineID = strings.ToUpper(strings.TrimSpace(engineID))
	reason = strings.TrimSpace(reason)
	evidenceHash = strings.ToLower(strings.TrimSpace(evidenceHash))

	if err := validateIdentifier(engineID, "engineId"); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	if err := validateEnum(
		newStatus,
		"newStatus",
		"UNSERVICEABLE",
		OperationalStatusRetired,
		MaintenanceStatusInProgress,
		MaintenanceStatusAwaitingParts,
	); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	if err := validateRequiredString(reason, "reason", 1000); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	if evidenceHash != "" {
		if err := validateSHA256Hash(
			evidenceHash, "evidenceHash",
		); err != nil {
			return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
		}
	}

	engine, err := readEngine(stub, engineID)
	if err != nil {
		return nil, err
	}

	if engine.OperationalStatus == OperationalStatusRetired {
		return nil, fmt.Errorf(
			"CONFLICT: engine %s is retired",
			engineID,
		)
	}

	timestamp := transactionTime.UTC().Format(time.RFC3339Nano)

	var requestToUpdate *MaintenanceRequest
	var requestKey string

	switch newStatus {
	case "UNSERVICEABLE":
		if engine.CustodianMSP != callerMSP {
			return nil, fmt.Errorf(
				"CONFLICT: organization %s is not the current custodian",
				callerMSP,
			)
		}

		if engine.OperationalStatus != OperationalStatusServiceable {
			return nil, fmt.Errorf(
				"CONFLICT: engine must be SERVICEABLE before changing to UNSERVICEABLE",
			)
		}

		engine.OperationalStatus = "UNSERVICEABLE"

	case OperationalStatusRetired:
		if callerMSP != Org1MSP {
			return nil, fmt.Errorf(
				"FORBIDDEN: only Org1 can retire an engine",
			)
		}

		if engine.CustodianMSP != Org1MSP {
			return nil, fmt.Errorf(
				"CONFLICT: Org1 must hold custody to retire an engine",
			)
		}

		if engine.ActiveMaintenanceRequestID != "" {
			return nil, fmt.Errorf(
				"CONFLICT: engine has an active maintenance request",
			)
		}

		engine.OperationalStatus = OperationalStatusRetired

	case MaintenanceStatusInProgress:
		if callerMSP != Org2MSP {
			return nil, fmt.Errorf(
				"FORBIDDEN: only Org2 can start or resume maintenance",
			)
		}

		if engine.CustodianMSP != Org2MSP {
			return nil, fmt.Errorf(
				"CONFLICT: Org2 must hold custody to perform maintenance",
			)
		}

		if engine.MaintenanceStatus != MaintenanceStatusAwaitingMaintenanceStart &&
			engine.MaintenanceStatus != MaintenanceStatusAwaitingParts {
			return nil, fmt.Errorf(
				"CONFLICT: cannot enter IN_PROGRESS from maintenance status %s",
				engine.MaintenanceStatus,
			)
		}

		request, key, err := loadActiveRequestForStatus(stub, engine)
		if err != nil {
			return nil, err
		}

		switch engine.MaintenanceStatus {
		case MaintenanceStatusAwaitingMaintenanceStart:
			if request.Status != RequestStatusRequested {
				return nil, fmt.Errorf(
					"CONFLICT: maintenance request must be REQUESTED to start work",
				)
			}

		case MaintenanceStatusAwaitingParts:
			if request.Status != RequestStatusInProgress {
				return nil, fmt.Errorf(
					"CONFLICT: maintenance request must be IN_PROGRESS to resume work",
				)
			}
		}

		request.Status = RequestStatusInProgress
		request.UpdatedAt = timestamp

		requestToUpdate = request
		requestKey = key

		engine.MaintenanceStatus = MaintenanceStatusInProgress

	case MaintenanceStatusAwaitingParts:
		if callerMSP != Org2MSP {
			return nil, fmt.Errorf(
				"FORBIDDEN: only Org2 can pause maintenance for parts",
			)
		}

		if engine.CustodianMSP != Org2MSP {
			return nil, fmt.Errorf(
				"CONFLICT: Org2 must hold custody to update maintenance",
			)
		}

		if engine.MaintenanceStatus != MaintenanceStatusInProgress {
			return nil, fmt.Errorf(
				"CONFLICT: engine must be IN_PROGRESS before awaiting parts",
			)
		}

		request, _, err := loadActiveRequestForStatus(stub, engine)
		if err != nil {
			return nil, err
		}

		if request.Status != RequestStatusInProgress {
			return nil, fmt.Errorf(
				"CONFLICT: active maintenance request is not IN_PROGRESS",
			)
		}

		engine.MaintenanceStatus = MaintenanceStatusAwaitingParts
	}

	// Required metadata for every successful status update.
	engine.StatusReason = reason
	engine.StatusEvidenceHash = evidenceHash
	engine.UpdatedAt = timestamp
	engine.UpdatedBy = clientID

	engineStateKey, err := engineKey(stub, engineID)
	if err != nil {
		return nil, err
	}

	// Starting/resuming maintenance also updates the request.
	if requestToUpdate != nil {
		if err := putJSONState(
			stub, requestKey, requestToUpdate,
		); err != nil {
			return nil, err
		}
	}

	if err := putJSONState(stub, engineStateKey, engine); err != nil {
		return nil, err
	}

	return engine, nil
}

func loadActiveRequestForStatus(
	stub ledgerStub,
	engine *Engine,
) (*MaintenanceRequest, string, error) {
	requestID := engine.ActiveMaintenanceRequestID

	if requestID == "" {
		return nil, "", fmt.Errorf(
			"CONFLICT: engine %s has no active maintenance request",
			engine.EngineID,
		)
	}

	key, err := maintenanceRequestKey(stub, requestID)
	if err != nil {
		return nil, "", err
	}

	var request MaintenanceRequest

	found, err := getJSONState(stub, key, &request)
	if err != nil {
		return nil, "", err
	}

	if !found {
		return nil, "", fmt.Errorf(
			"NOT_FOUND: maintenance request %s does not exist",
			requestID,
		)
	}

	if request.DocType != maintenanceRequestObjectType ||
		request.RequestID != requestID {
		return nil, "", fmt.Errorf(
			"inconsistent maintenance request record: %s",
			requestID,
		)
	}

	if request.EngineID != engine.EngineID {
		return nil, "", fmt.Errorf(
			"CONFLICT: active maintenance request belongs to another engine",
		)
	}

	if request.AssignedToMSP != Org2MSP {
		return nil, "", fmt.Errorf(
			"CONFLICT: active maintenance request is not assigned to Org2",
		)
	}

	if request.Status == RequestStatusCompleted ||
		request.CompletedAt != "" {
		return nil, "", fmt.Errorf(
			"CONFLICT: active maintenance request is already completed",
		)
	}

	return &request, key, nil
}
