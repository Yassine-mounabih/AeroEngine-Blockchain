package chaincode

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

func (s *SmartContract) RecordMaintenance(
	ctx contractapi.TransactionContextInterface,
	inputJSON string,
) (*MaintenanceRecord, error) {
	clientID, err := requireMSP(ctx, Org2MSP)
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

	txTime := time.Unix(
		txTimestamp.Seconds,
		int64(txTimestamp.Nanos),
	).UTC()

	return recordMaintenance(
		stub, txTime, stub.GetTxID(), clientID, inputJSON,
	)
}

func recordMaintenance(
	stub ledgerStub,
	txTime time.Time,
	txID, clientID, inputJSON string,
) (*MaintenanceRecord, error) {
	if txTime.IsZero() {
		return nil, fmt.Errorf("transaction timestamp is missing")
	}
	if strings.TrimSpace(txID) == "" {
		return nil, fmt.Errorf("transaction ID is missing")
	}
	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("caller identity is empty")
	}

	var input RecordMaintenanceInput

	decoder := json.NewDecoder(strings.NewReader(inputJSON))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&input); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: invalid input JSON: %w", err)
	}

	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf(
			"VALIDATION_ERROR: expected exactly one JSON object",
		)
	}

	// int64 zero values are valid, but both numeric fields
	// must explicitly appear in the JSON payload.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(inputJSON), &raw); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	for _, field := range []string{
		"flightMinutesAtMaintenance",
		"flightCyclesAtMaintenance",
	} {
		value, exists := raw[field]
		if !exists || strings.TrimSpace(string(value)) == "null" {
			return nil, fmt.Errorf(
				"VALIDATION_ERROR: %s is required", field,
			)
		}
	}

	normalizeRecordMaintenanceInput(&input)

	if err := validateRecordMaintenanceInput(input, txTime); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	// Verify engine existence and state.
	engine, err := readEngine(stub, input.EngineID)
	if err != nil {
		return nil, err
	}

	if engine.CustodianMSP != Org2MSP {
		return nil, fmt.Errorf(
			"CONFLICT: Org2 must hold custody of engine %s",
			input.EngineID,
		)
	}

	if engine.OperationalStatus == OperationalStatusRetired {
		return nil, fmt.Errorf(
			"CONFLICT: engine %s is retired",
			input.EngineID,
		)
	}

	if engine.MaintenanceStatus != MaintenanceStatusInProgress {
		return nil, fmt.Errorf(
			"CONFLICT: engine must be IN_PROGRESS to record maintenance",
		)
	}

	if engine.ActiveMaintenanceRequestID != input.RequestID {
		return nil, fmt.Errorf(
			"CONFLICT: requestId must match the active maintenance request",
		)
	}

	// Verify the active maintenance request.
	requestKey, err := maintenanceRequestKey(stub, input.RequestID)
	if err != nil {
		return nil, err
	}

	var request MaintenanceRequest

	found, err := getJSONState(stub, requestKey, &request)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf(
			"NOT_FOUND: maintenance request %s does not exist",
			input.RequestID,
		)
	}

	if request.DocType != maintenanceRequestObjectType ||
		request.RequestID != input.RequestID {
		return nil, fmt.Errorf(
			"inconsistent maintenance request record: %s",
			input.RequestID,
		)
	}

	if request.EngineID != input.EngineID {
		return nil, fmt.Errorf(
			"CONFLICT: maintenance request belongs to another engine",
		)
	}

	if request.AssignedToMSP != Org2MSP {
		return nil, fmt.Errorf(
			"CONFLICT: maintenance request is not assigned to Org2",
		)
	}

	if request.Status != RequestStatusInProgress ||
		request.CompletedAt != "" {
		return nil, fmt.Errorf(
			"CONFLICT: maintenance request must be IN_PROGRESS",
		)
	}

	// Flight metrics cannot decrease.
	if input.FlightMinutesAtMaintenance < engine.TotalFlightMinutes {
		return nil, fmt.Errorf(
			"CONFLICT: flight minutes cannot decrease",
		)
	}

	if input.FlightCyclesAtMaintenance < engine.TotalFlightCycles {
		return nil, fmt.Errorf(
			"CONFLICT: flight cycles cannot decrease",
		)
	}

	// Prevent duplicate maintenance record IDs.
	recordKey, err := maintenanceRecordKey(stub, input.RecordID)
	if err != nil {
		return nil, err
	}

	existing, err := stub.GetState(recordKey)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, fmt.Errorf(
			"CONFLICT: maintenance record %s already exists",
			input.RecordID,
		)
	}

	indexKey, err := maintenanceRecordByEngineKey(
		stub, input.EngineID, input.RecordID,
	)
	if err != nil {
		return nil, err
	}

	engineStateKey, err := engineKey(stub, input.EngineID)
	if err != nil {
		return nil, err
	}

	timestamp := txTime.UTC().Format(time.RFC3339Nano)

	record := &MaintenanceRecord{
		DocType:                    maintenanceRecordObjectType,
		RecordID:                   input.RecordID,
		RequestID:                  input.RequestID,
		EngineID:                   input.EngineID,
		ProviderMSP:                Org2MSP,
		TechnicianReference:        input.TechnicianReference,
		WorkOrderReference:         input.WorkOrderReference,
		MaintenanceType:            input.MaintenanceType,
		Findings:                   input.Findings,
		ActionsPerformed:           input.ActionsPerformed,
		PartsReplaced:              input.PartsReplaced,
		FlightMinutesAtMaintenance: input.FlightMinutesAtMaintenance,
		FlightCyclesAtMaintenance:  input.FlightCyclesAtMaintenance,
		Outcome:                    input.Outcome,
		WorkCompletedAt:            input.WorkCompletedAt,
		EvidenceHashes:             input.EvidenceHashes,
		RegulatoryReferences:       input.RegulatoryReferences,
		RecordedAt:                 timestamp,
		RecordedBy:                 clientID,
		TransactionID:              txID,
	}

	// Complete the maintenance request.
	request.Status = RequestStatusCompleted
	request.UpdatedAt = timestamp
	request.CompletedAt = timestamp

	// Update the engine.
	engine.MaintenanceStatus = MaintenanceStatusCompleted
	engine.OperationalStatus = input.Outcome
	engine.TotalFlightMinutes = input.FlightMinutesAtMaintenance
	engine.TotalFlightCycles = input.FlightCyclesAtMaintenance
	engine.ActiveMaintenanceRequestID = ""
	engine.LastMaintenanceRecordID = input.RecordID
	engine.UpdatedAt = timestamp
	engine.UpdatedBy = clientID

	// All writes are part of the same Fabric transaction.
	if err := putJSONState(stub, recordKey, record); err != nil {
		return nil, err
	}
	if err := putJSONState(stub, indexKey, record.RecordID); err != nil {
		return nil, err
	}
	if err := putJSONState(stub, requestKey, &request); err != nil {
		return nil, err
	}
	if err := putJSONState(stub, engineStateKey, engine); err != nil {
		return nil, err
	}

	return record, nil
}

func normalizeRecordMaintenanceInput(input *RecordMaintenanceInput) {
	input.RecordID = strings.ToUpper(strings.TrimSpace(input.RecordID))
	input.RequestID = strings.ToUpper(strings.TrimSpace(input.RequestID))
	input.EngineID = strings.ToUpper(strings.TrimSpace(input.EngineID))

	input.TechnicianReference = strings.TrimSpace(input.TechnicianReference)
	input.WorkOrderReference = strings.TrimSpace(input.WorkOrderReference)
	input.MaintenanceType = strings.TrimSpace(input.MaintenanceType)
	input.Findings = strings.TrimSpace(input.Findings)
	input.ActionsPerformed = strings.TrimSpace(input.ActionsPerformed)
	input.Outcome = strings.TrimSpace(input.Outcome)
	input.WorkCompletedAt = strings.TrimSpace(input.WorkCompletedAt)

	if input.PartsReplaced == nil {
		input.PartsReplaced = []PartReplacement{}
	}
	if input.EvidenceHashes == nil {
		input.EvidenceHashes = []string{}
	}
	if input.RegulatoryReferences == nil {
		input.RegulatoryReferences = []string{}
	}

	for i := range input.PartsReplaced {
		part := &input.PartsReplaced[i]
		part.PartNumber = strings.TrimSpace(part.PartNumber)
		part.RemovedSerialNumber = strings.TrimSpace(part.RemovedSerialNumber)
		part.InstalledSerialNumber = strings.TrimSpace(part.InstalledSerialNumber)
	}

	for i := range input.EvidenceHashes {
		input.EvidenceHashes[i] = strings.ToLower(
			strings.TrimSpace(input.EvidenceHashes[i]),
		)
	}

	for i := range input.RegulatoryReferences {
		input.RegulatoryReferences[i] = strings.TrimSpace(
			input.RegulatoryReferences[i],
		)
	}
}

func validateRecordMaintenanceInput(
	input RecordMaintenanceInput,
	txTime time.Time,
) error {
	for _, field := range []struct {
		name  string
		value string
	}{
		{"recordId", input.RecordID},
		{"requestId", input.RequestID},
		{"engineId", input.EngineID},
	} {
		if err := validateIdentifier(field.value, field.name); err != nil {
			return err
		}
	}

	for _, field := range []struct {
		name  string
		value string
	}{
		{"technicianReference", input.TechnicianReference},
		{"workOrderReference", input.WorkOrderReference},
		{"maintenanceType", input.MaintenanceType},
		{"findings", input.Findings},
		{"actionsPerformed", input.ActionsPerformed},
	} {
		if err := validateRequiredString(
			field.value, field.name, 1000,
		); err != nil {
			return err
		}
	}

	if input.FlightMinutesAtMaintenance < 0 ||
		input.FlightCyclesAtMaintenance < 0 {
		return fmt.Errorf("flight metrics cannot be negative")
	}

	if err := validateEnum(
		input.Outcome,
		"outcome",
		OperationalStatusServiceable,
		"UNSERVICEABLE",
	); err != nil {
		return err
	}

	completedTime, err := time.Parse(
		time.RFC3339Nano, input.WorkCompletedAt,
	)
	if err != nil {
		return fmt.Errorf("workCompletedAt must be a valid RFC3339 timestamp")
	}
	if completedTime.After(txTime) {
		return fmt.Errorf(
			"workCompletedAt cannot be later than the transaction timestamp",
		)
	}

	for i, part := range input.PartsReplaced {
		if err := validateRequiredString(
			part.PartNumber,
			fmt.Sprintf("partsReplaced[%d].partNumber", i),
			1000,
		); err != nil {
			return err
		}

		for _, field := range []struct {
			name  string
			value string
		}{
			{"removedSerialNumber", part.RemovedSerialNumber},
			{"installedSerialNumber", part.InstalledSerialNumber},
		} {
			if field.value == "" {
				continue
			}
			if err := validateRequiredString(
				field.value,
				fmt.Sprintf("partsReplaced[%d].%s", i, field.name),
				1000,
			); err != nil {
				return err
			}
		}
	}

	for i, hash := range input.EvidenceHashes {
		if hash == "" {
			return fmt.Errorf("evidenceHashes[%d] cannot be empty", i)
		}
		if err := validateSHA256Hash(
			hash,
			fmt.Sprintf("evidenceHashes[%d]", i),
		); err != nil {
			return err
		}
	}

	for i, reference := range input.RegulatoryReferences {
		if err := validateRequiredString(
			reference,
			fmt.Sprintf("regulatoryReferences[%d]", i),
			1000,
		); err != nil {
			return err
		}
	}

	return nil
}
