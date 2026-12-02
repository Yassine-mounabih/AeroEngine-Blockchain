package chaincode

import (
	"fmt"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

func (s *SmartContract) TransferEngine(
	ctx contractapi.TransactionContextInterface,
	engineID, targetMSP, referenceID string,
) (*CustodyTransferRecord, error) {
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

	return transferEngine(
		stub,
		transactionTime,
		stub.GetTxID(),
		callerMSP,
		clientID,
		engineID,
		targetMSP,
		referenceID,
	)
}

func transferEngine(
	stub ledgerStub,
	transactionTime time.Time,
	transactionID string,
	callerMSP string,
	clientID string,
	engineID string,
	targetMSP string,
	referenceID string,
) (*CustodyTransferRecord, error) {
	if transactionTime.IsZero() {
		return nil, fmt.Errorf("transaction timestamp is missing")
	}

	if strings.TrimSpace(transactionID) == "" {
		return nil, fmt.Errorf("transaction ID is missing")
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
	referenceID = strings.ToUpper(strings.TrimSpace(referenceID))

	if err := validateIdentifier(engineID, "engineId"); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	if err := validateIdentifier(referenceID, "referenceId"); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	if err := validateEnum(
		targetMSP,
		"targetMsp",
		Org1MSP,
		Org2MSP,
	); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	if callerMSP == targetMSP {
		return nil, fmt.Errorf(
			"CONFLICT: cannot transfer custody to the same organization",
		)
	}

	engine, err := readEngine(stub, engineID)
	if err != nil {
		return nil, err
	}

	if engine.CustodianMSP != callerMSP {
		return nil, fmt.Errorf(
			"CONFLICT: organization %s is not the current custodian of engine %s",
			callerMSP,
			engineID,
		)
	}

	fromMSP := engine.CustodianMSP

	switch {
	case callerMSP == Org1MSP && targetMSP == Org2MSP:
		if err := validateTransferToMaintenance(
			stub, engine, referenceID,
		); err != nil {
			return nil, err
		}

		engine.MaintenanceStatus = MaintenanceStatusAwaitingMaintenanceStart

	case callerMSP == Org2MSP && targetMSP == Org1MSP:
		if err := validateTransferToAirline(
			stub, engine, referenceID,
		); err != nil {
			return nil, err
		}

	default:
		return nil, fmt.Errorf("FORBIDDEN: invalid transfer direction")
	}

	// Derive all ledger keys before writing.
	eKey, err := engineKey(stub, engineID)
	if err != nil {
		return nil, err
	}

	tKey, err := custodyTransferKey(stub, transactionID)
	if err != nil {
		return nil, err
	}

	indexKey, err := custodyTransferByEngineKey(
		stub, engineID, transactionID,
	)
	if err != nil {
		return nil, err
	}

	// Prevent overwriting an existing transfer record.
	existing, err := stub.GetState(tKey)
	if err != nil {
		return nil, err
	}

	if existing != nil {
		return nil, fmt.Errorf(
			"CONFLICT: custody transfer %s already exists",
			transactionID,
		)
	}

	timestamp := transactionTime.UTC().Format(time.RFC3339Nano)

	transfer := &CustodyTransferRecord{
		DocType:       custodyTransferObjectType,
		TransferID:    transactionID,
		EngineID:      engineID,
		FromMSP:       fromMSP,
		ToMSP:         targetMSP,
		ReferenceID:   referenceID,
		TransferredBy: clientID,
		TransferredAt: timestamp,
		TransactionID: transactionID,
	}

	engine.CustodianMSP = targetMSP
	engine.UpdatedAt = timestamp
	engine.UpdatedBy = clientID

	if err := putJSONState(stub, tKey, transfer); err != nil {
		return nil, err
	}

	if err := putJSONState(stub, indexKey, transfer.TransferID); err != nil {
		return nil, err
	}

	if err := putJSONState(stub, eKey, engine); err != nil {
		return nil, err
	}

	return transfer, nil
}

func validateTransferToMaintenance(
	stub ledgerStub,
	engine *Engine,
	referenceID string,
) error {
	if engine.MaintenanceStatus != MaintenanceStatusRequested {
		return fmt.Errorf(
			"CONFLICT: engine %s must have maintenance status REQUESTED",
			engine.EngineID,
		)
	}

	if engine.ActiveMaintenanceRequestID == "" {
		return fmt.Errorf(
			"CONFLICT: engine %s has no active maintenance request",
			engine.EngineID,
		)
	}

	if engine.ActiveMaintenanceRequestID != referenceID {
		return fmt.Errorf(
			"CONFLICT: reference ID must match the active maintenance request",
		)
	}

	key, err := maintenanceRequestKey(stub, referenceID)
	if err != nil {
		return err
	}

	var request MaintenanceRequest

	found, err := getJSONState(stub, key, &request)
	if err != nil {
		return err
	}

	if !found {
		return fmt.Errorf(
			"NOT_FOUND: maintenance request %s does not exist",
			referenceID,
		)
	}

	if request.DocType != maintenanceRequestObjectType ||
		request.RequestID != referenceID {
		return fmt.Errorf(
			"inconsistent maintenance request record: %s",
			referenceID,
		)
	}

	if request.EngineID != engine.EngineID {
		return fmt.Errorf(
			"CONFLICT: maintenance request belongs to another engine",
		)
	}

	if request.AssignedToMSP != Org2MSP {
		return fmt.Errorf(
			"CONFLICT: maintenance request is not assigned to Org2",
		)
	}

	if request.Status != RequestStatusRequested {
		return fmt.Errorf(
			"CONFLICT: maintenance request must have status REQUESTED",
		)
	}

	return nil
}

func validateTransferToAirline(
	stub ledgerStub,
	engine *Engine,
	referenceID string,
) error {
	if engine.MaintenanceStatus != MaintenanceStatusCompleted {
		return fmt.Errorf(
			"CONFLICT: engine %s must have maintenance status COMPLETED",
			engine.EngineID,
		)
	}

	key, err := maintenanceRecordKey(stub, referenceID)
	if err != nil {
		return err
	}

	var record MaintenanceRecord

	found, err := getJSONState(stub, key, &record)
	if err != nil {
		return err
	}

	if !found {
		return fmt.Errorf(
			"NOT_FOUND: maintenance record %s does not exist",
			referenceID,
		)
	}

	if record.DocType != maintenanceRecordObjectType ||
		record.RecordID != referenceID {
		return fmt.Errorf(
			"inconsistent maintenance record: %s",
			referenceID,
		)
	}

	if record.EngineID != engine.EngineID {
		return fmt.Errorf(
			"CONFLICT: maintenance record belongs to another engine",
		)
	}

	return nil
}
