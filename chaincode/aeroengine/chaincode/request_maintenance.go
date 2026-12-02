package chaincode

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

func (s *SmartContract) RequestMaintenance(
	ctx contractapi.TransactionContextInterface,
	inputJSON string,
) (*MaintenanceRequest, error) {
	clientID, err := requireMSP(ctx, Org1MSP)
	if err != nil {
		return nil, err
	}

	stub := ctx.GetStub()

	txTimestamp, err := stub.GetTxTimestamp()
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve transaction timestamp: %w", err)
	}
	if txTimestamp == nil {
		return nil, fmt.Errorf("transaction timestamp is missing")
	}

	transactionTime := time.Unix(
		txTimestamp.Seconds,
		int64(txTimestamp.Nanos),
	).UTC()

	return requestMaintenance(stub, transactionTime, clientID, inputJSON)
}

func requestMaintenance(
	stub ledgerStub,
	transactionTime time.Time,
	clientID string,
	inputJSON string,
) (*MaintenanceRequest, error) {
	if transactionTime.IsZero() {
		return nil, fmt.Errorf("transaction timestamp is missing")
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("caller identity is empty")
	}

	var input RequestMaintenanceInput

	decoder := json.NewDecoder(strings.NewReader(inputJSON))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&input); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: invalid input JSON: %w", err)
	}

	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("VALIDATION_ERROR: expected exactly one JSON object")
	}

	normalizeRequestMaintenanceInput(&input)

	if err := validateRequestMaintenanceInput(input); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	// Retrieve the engine.
	eKey, err := engineKey(stub, input.EngineID)
	if err != nil {
		return nil, err
	}

	var engine Engine

	found, err := getJSONState(stub, eKey, &engine)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf(
			"NOT_FOUND: engine %s does not exist",
			input.EngineID,
		)
	}

	if engine.DocType != engineObjectType || engine.EngineID != input.EngineID {
		return nil, fmt.Errorf("inconsistent engine record: %s", input.EngineID)
	}

	// Enforce custody and workflow preconditions.
	if engine.CustodianMSP != Org1MSP {
		return nil, fmt.Errorf(
			"CONFLICT: engine %s is not in Org1 custody",
			input.EngineID,
		)
	}

	if engine.OperationalStatus == OperationalStatusRetired {
		return nil, fmt.Errorf(
			"CONFLICT: engine %s is retired",
			input.EngineID,
		)
	}

	if engine.ActiveMaintenanceRequestID != "" {
		return nil, fmt.Errorf(
			"CONFLICT: engine %s already has an active maintenance request",
			input.EngineID,
		)
	}

	if engine.MaintenanceStatus != MaintenanceStatusNone &&
		engine.MaintenanceStatus != MaintenanceStatusCompleted {
		return nil, fmt.Errorf(
			"CONFLICT: engine %s cannot request maintenance from status %s",
			input.EngineID,
			engine.MaintenanceStatus,
		)
	}

	// Reject duplicate request IDs.
	rKey, err := maintenanceRequestKey(stub, input.RequestID)
	if err != nil {
		return nil, err
	}

	existing, err := stub.GetState(rKey)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, fmt.Errorf(
			"CONFLICT: maintenance request %s already exists",
			input.RequestID,
		)
	}

	indexKey, err := maintenanceRequestByEngineKey(
		stub, input.EngineID, input.RequestID,
	)
	if err != nil {
		return nil, err
	}

	timestamp := transactionTime.UTC().Format(time.RFC3339Nano)

	request := &MaintenanceRequest{
		DocType:                  maintenanceRequestObjectType,
		RequestID:                input.RequestID,
		EngineID:                 input.EngineID,
		RequestedByMSP:           Org1MSP,
		RequestedBy:              clientID,
		AssignedToMSP:            Org2MSP,
		Reason:                   input.Reason,
		WorkScope:                input.WorkScope,
		Priority:                 input.Priority,
		SupportingEvidenceHashes: input.SupportingEvidenceHashes,
		Status:                   RequestStatusRequested,
		RequestedAt:              timestamp,
		UpdatedAt:                timestamp,
		CompletedAt:              "",
	}

	// Update the engine's maintenance workflow.
	engine.MaintenanceStatus = MaintenanceStatusRequested
	engine.ActiveMaintenanceRequestID = request.RequestID
	engine.LastMaintenanceRequestID = request.RequestID
	engine.UpdatedAt = timestamp
	engine.UpdatedBy = clientID

	// Persist the request, secondary index and updated engine.
	if err := putJSONState(stub, rKey, request); err != nil {
		return nil, err
	}

	if err := putJSONState(stub, indexKey, request.RequestID); err != nil {
		return nil, err
	}

	if err := putJSONState(stub, eKey, &engine); err != nil {
		return nil, err
	}

	return request, nil
}

func normalizeRequestMaintenanceInput(input *RequestMaintenanceInput) {
	input.RequestID = strings.ToUpper(strings.TrimSpace(input.RequestID))
	input.EngineID = strings.ToUpper(strings.TrimSpace(input.EngineID))
	input.Reason = strings.TrimSpace(input.Reason)

	for i := range input.WorkScope {
		input.WorkScope[i] = strings.TrimSpace(input.WorkScope[i])
	}

	if input.SupportingEvidenceHashes == nil {
		input.SupportingEvidenceHashes = []string{}
	}

	for i := range input.SupportingEvidenceHashes {
		input.SupportingEvidenceHashes[i] = strings.ToLower(
			strings.TrimSpace(input.SupportingEvidenceHashes[i]),
		)
	}
}

func validateRequestMaintenanceInput(input RequestMaintenanceInput) error {
	if err := validateIdentifier(input.RequestID, "requestId"); err != nil {
		return err
	}

	if err := validateIdentifier(input.EngineID, "engineId"); err != nil {
		return err
	}

	if err := validateRequiredString(input.Reason, "reason", 1000); err != nil {
		return err
	}

	if len(input.WorkScope) == 0 {
		return fmt.Errorf("workScope must contain at least one item")
	}

	for i, item := range input.WorkScope {
		field := fmt.Sprintf("workScope[%d]", i)

		if err := validateRequiredString(item, field, 1000); err != nil {
			return err
		}
	}

	if err := validateEnum(
		input.Priority,
		"priority",
		MaintenancePriorityNormal,
		MaintenancePriorityHigh,
		MaintenancePriorityAOG,
	); err != nil {
		return err
	}

	for i, hash := range input.SupportingEvidenceHashes {
		field := fmt.Sprintf("supportingEvidenceHashes[%d]", i)

		if hash == "" {
			return fmt.Errorf("%s cannot be empty", field)
		}

		if err := validateSHA256Hash(hash, field); err != nil {
			return err
		}
	}

	return nil
}
