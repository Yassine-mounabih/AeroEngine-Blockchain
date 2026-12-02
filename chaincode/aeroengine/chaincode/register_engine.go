package chaincode

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// RegisterEngine registers a new aircraft engine.
// Only an authenticated Org1 client can execute this transaction.
func (s *SmartContract) RegisterEngine(
	ctx contractapi.TransactionContextInterface,
	inputJSON string,
) (*Engine, error) {

	clientID, err := requireMSP(ctx, Org1MSP)
	if err != nil {
		return nil, err
	}

	txTimestamp, err := ctx.GetStub().GetTxTimestamp()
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

	return registerEngine(ctx.GetStub(), transactionTime, clientID, inputJSON)
}

// registerEngine contains the registration logic independently of
// the Fabric transaction context, allowing it to be unit tested.
func registerEngine(
	stub ledgerStub,
	transactionTime time.Time,
	clientID string,
	inputJSON string,
) (*Engine, error) {

	if transactionTime.IsZero() {
		return nil, fmt.Errorf("transaction timestamp cannot be zero")
	}

	if strings.TrimSpace(clientID) == "" {
		return nil, fmt.Errorf("client identity cannot be empty")
	}

	var input RegisterEngineInput

	decoder := json.NewDecoder(strings.NewReader(inputJSON))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&input); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: invalid engine registration input: %w", err)
	}

	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("VALIDATION_ERROR: registration input must contain exactly one JSON object")
		}
		return nil, fmt.Errorf("VALIDATION_ERROR: invalid trailing JSON data: %w", err)
	}

	// Zero is valid, but both counters must be present and non-null.
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(inputJSON), &raw); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}
	for _, field := range []string{"totalFlightMinutes", "totalFlightCycles"} {
		value, exists := raw[field]
		if !exists || strings.TrimSpace(string(value)) == "null" {
			return nil, fmt.Errorf("VALIDATION_ERROR: %s is required", field)
		}
	}

	// Normalize user-provided strings.
	input.EngineID = strings.ToUpper(strings.TrimSpace(input.EngineID))
	input.Manufacturer = strings.TrimSpace(input.Manufacturer)
	input.Model = strings.TrimSpace(input.Model)
	input.SerialNumber = strings.ToUpper(strings.TrimSpace(input.SerialNumber))
	input.AircraftMSN = strings.TrimSpace(input.AircraftMSN)
	input.AircraftRegistration = strings.ToUpper(strings.TrimSpace(input.AircraftRegistration))
	input.ManufactureDate = strings.TrimSpace(input.ManufactureDate)
	input.OperationalStatus = strings.ToUpper(strings.TrimSpace(input.OperationalStatus))
	input.Location = strings.TrimSpace(input.Location)
	input.StatusReason = strings.TrimSpace(input.StatusReason)
	input.StatusEvidenceHash = strings.ToLower(strings.TrimSpace(input.StatusEvidenceHash))

	if err := validateRegisterEngineInput(input, transactionTime); err != nil {
		return nil, fmt.Errorf("VALIDATION_ERROR: %w", err)
	}

	// Generate ledger keys.
	engineLedgerKey, err := engineKey(stub, input.EngineID)
	if err != nil {
		return nil, fmt.Errorf("failed to create engine key: %w", err)
	}

	serialLedgerKey, err := engineSerialIndexKey(stub, input.SerialNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to create serial number key: %w", err)
	}

	// Enforce unique engine IDs.
	existingEngine, err := stub.GetState(engineLedgerKey)
	if err != nil {
		return nil, fmt.Errorf("failed to check engine ID: %w", err)
	}
	if existingEngine != nil {
		return nil, fmt.Errorf("CONFLICT: engine %s already exists", input.EngineID)
	}

	// Enforce unique serial numbers.
	existingSerial, err := stub.GetState(serialLedgerKey)
	if err != nil {
		return nil, fmt.Errorf("failed to check serial number: %w", err)
	}
	if existingSerial != nil {
		return nil, fmt.Errorf("CONFLICT: serial number %s is already registered", input.SerialNumber)
	}

	createdAt := transactionTime.UTC().Format(time.RFC3339Nano)

	engine := &Engine{
		DocType:                    "ENGINE",
		EngineID:                   input.EngineID,
		Manufacturer:               input.Manufacturer,
		Model:                      input.Model,
		SerialNumber:               input.SerialNumber,
		AircraftMSN:                input.AircraftMSN,
		AircraftRegistration:       input.AircraftRegistration,
		ManufactureDate:            input.ManufactureDate,
		TotalFlightMinutes:         input.TotalFlightMinutes,
		TotalFlightCycles:          input.TotalFlightCycles,
		OperatorMSP:                Org1MSP,
		CustodianMSP:               Org1MSP,
		OperationalStatus:          input.OperationalStatus,
		MaintenanceStatus:          MaintenanceStatusNone,
		ActiveMaintenanceRequestID: "",
		LastMaintenanceRequestID:   "",
		LastMaintenanceRecordID:    "",
		Location:                   input.Location,
		StatusReason:               input.StatusReason,
		StatusEvidenceHash:         input.StatusEvidenceHash,
		CreatedAt:                  createdAt,
		UpdatedAt:                  createdAt,
		CreatedBy:                  clientID,
		UpdatedBy:                  clientID,
	}

	// Write the primary engine record.
	if err := putJSONState(stub, engineLedgerKey, engine); err != nil {
		return nil, fmt.Errorf("failed to register engine: %w", err)
	}

	// Write the unique serial number index.
	if err := putJSONState(stub, serialLedgerKey, engine.EngineID); err != nil {
		return nil, fmt.Errorf("failed to create serial number index: %w", err)
	}

	return engine, nil
}

// validateRegisterEngineInput validates all user-controlled registration fields.
func validateRegisterEngineInput(
	input RegisterEngineInput,
	transactionTime time.Time,
) error {

	if err := validateIdentifier(input.EngineID, "engineId"); err != nil {
		return err
	}

	if err := validateRequiredString(input.Manufacturer, "manufacturer", 128); err != nil {
		return err
	}

	if err := validateRequiredString(input.Model, "model", 128); err != nil {
		return err
	}

	if err := validateIdentifier(input.SerialNumber, "serialNumber"); err != nil {
		return err
	}

	if input.AircraftMSN != "" {
		if err := validateRequiredString(input.AircraftMSN, "aircraftMsn", 64); err != nil {
			return err
		}
	}

	if input.AircraftRegistration != "" {
		if err := validateRequiredString(input.AircraftRegistration, "aircraftRegistration", 32); err != nil {
			return err
		}
	}

	// Aircraft MSN and registration must be provided together.
	if (input.AircraftMSN == "") != (input.AircraftRegistration == "") {
		return fmt.Errorf("aircraftMsn and aircraftRegistration must be provided together")
	}

	if err := validateRequiredString(input.ManufactureDate, "manufactureDate", 10); err != nil {
		return err
	}

	manufactureDate, err := time.Parse("2006-01-02", input.ManufactureDate)
	if err != nil {
		return fmt.Errorf("manufactureDate must use YYYY-MM-DD format")
	}

	utcTime := transactionTime.UTC()
	today := time.Date(
		utcTime.Year(),
		utcTime.Month(),
		utcTime.Day(),
		0, 0, 0, 0,
		time.UTC,
	)

	if manufactureDate.After(today) {
		return fmt.Errorf("manufactureDate cannot be in the future")
	}

	if err := validateNonNegativeInt64(input.TotalFlightMinutes, "totalFlightMinutes"); err != nil {
		return err
	}

	if err := validateNonNegativeInt64(input.TotalFlightCycles, "totalFlightCycles"); err != nil {
		return err
	}

	if err := validateEnum(
		input.OperationalStatus,
		"operationalStatus",
		OperationalStatusServiceable,
		OperationalStatusUnserviceable,
	); err != nil {
		return err
	}

	if err := validateRequiredString(input.Location, "location", 256); input.Location != "" && err != nil {
		return err
	}

	if err := validateRequiredString(input.StatusReason, "statusReason", 1000); input.StatusReason != "" && err != nil {
		return err
	}

	if input.OperationalStatus == OperationalStatusUnserviceable && input.StatusReason == "" {
		return fmt.Errorf("statusReason is required for an unserviceable engine")
	}

	if input.StatusEvidenceHash != "" {
		if err := validateSHA256Hash(input.StatusEvidenceHash, "statusEvidenceHash"); err != nil {
			return err
		}
	}

	return nil
}
