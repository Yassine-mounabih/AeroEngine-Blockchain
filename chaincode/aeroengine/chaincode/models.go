package chaincode

import "encoding/json"

// ============================================================
// ENGINE
// ============================================================

type Engine struct {
	DocType      string `json:"docType"`
	EngineID     string `json:"engineId"`
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	SerialNumber string `json:"serialNumber"`

	AircraftMSN          string `json:"aircraftMsn"`
	AircraftRegistration string `json:"aircraftRegistration"`
	ManufactureDate      string `json:"manufactureDate"`

	TotalFlightMinutes int64 `json:"totalFlightMinutes"`
	TotalFlightCycles  int64 `json:"totalFlightCycles"`

	OperatorMSP  string `json:"operatorMsp"`
	CustodianMSP string `json:"custodianMsp"`

	OperationalStatus string `json:"operationalStatus"`
	MaintenanceStatus string `json:"maintenanceStatus"`

	ActiveMaintenanceRequestID string `json:"activeMaintenanceRequestId"`
	LastMaintenanceRequestID   string `json:"lastMaintenanceRequestId"`
	LastMaintenanceRecordID    string `json:"lastMaintenanceRecordId"`

	Location           string `json:"location"`
	StatusReason       string `json:"statusReason"`
	StatusEvidenceHash string `json:"statusEvidenceHash"`

	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
	CreatedBy string `json:"createdBy"`
	UpdatedBy string `json:"updatedBy"`
}

// ============================================================
// MAINTENANCE REQUEST
// ============================================================

type MaintenanceRequest struct {
	DocType   string `json:"docType"`
	RequestID string `json:"requestId"`
	EngineID  string `json:"engineId"`

	RequestedByMSP string `json:"requestedByMsp"`
	RequestedBy    string `json:"requestedBy"`
	AssignedToMSP  string `json:"assignedToMsp"`

	Reason    string   `json:"reason"`
	WorkScope []string `json:"workScope"`
	Priority  string   `json:"priority"`

	SupportingEvidenceHashes []string `json:"supportingEvidenceHashes"`

	Status string `json:"status"`

	RequestedAt string `json:"requestedAt"`
	UpdatedAt   string `json:"updatedAt"`
	CompletedAt string `json:"completedAt"`
}

// ============================================================
// PART REPLACEMENT
// ============================================================

type PartReplacement struct {
	PartNumber            string `json:"partNumber"`
	RemovedSerialNumber   string `json:"removedSerialNumber"`
	InstalledSerialNumber string `json:"installedSerialNumber"`
}

// ============================================================
// MAINTENANCE RECORD
// ============================================================

type MaintenanceRecord struct {
	DocType   string `json:"docType"`
	RecordID  string `json:"recordId"`
	RequestID string `json:"requestId"`
	EngineID  string `json:"engineId"`

	ProviderMSP         string `json:"providerMsp"`
	TechnicianReference string `json:"technicianReference"`

	WorkOrderReference string `json:"workOrderReference"`
	MaintenanceType    string `json:"maintenanceType"`

	Findings         string `json:"findings"`
	ActionsPerformed string `json:"actionsPerformed"`

	PartsReplaced []PartReplacement `json:"partsReplaced"`

	FlightMinutesAtMaintenance int64 `json:"flightMinutesAtMaintenance"`
	FlightCyclesAtMaintenance  int64 `json:"flightCyclesAtMaintenance"`

	Outcome         string `json:"outcome"`
	WorkCompletedAt string `json:"workCompletedAt"`

	EvidenceHashes       []string `json:"evidenceHashes"`
	RegulatoryReferences []string `json:"regulatoryReferences"`

	RecordedAt    string `json:"recordedAt"`
	RecordedBy    string `json:"recordedBy"`
	TransactionID string `json:"transactionId"`
}

// ============================================================
// CUSTODY TRANSFER
// ============================================================

type CustodyTransferRecord struct {
	DocType    string `json:"docType"`
	TransferID string `json:"transferId"`
	EngineID   string `json:"engineId"`

	FromMSP string `json:"fromMsp"`
	ToMSP   string `json:"toMsp"`

	ReferenceID string `json:"referenceId"`

	TransferredBy string `json:"transferredBy"`
	TransferredAt string `json:"transferredAt"`
	TransactionID string `json:"transactionId"`
}

// ============================================================
// ENGINE HISTORY
// ============================================================

type EngineHistoryEntry struct {
	TxID      string          `json:"txId"`
	Timestamp string          `json:"timestamp"`
	IsDelete  bool            `json:"isDelete"`
	Value     json.RawMessage `json:"value"`
}

// ============================================================
// ENGINE OPERATIONAL STATUSES
// ============================================================

const (
	OperationalStatusServiceable   = "SERVICEABLE"
	OperationalStatusUnserviceable = "UNSERVICEABLE"
	OperationalStatusRetired       = "RETIRED"
)

// ============================================================
// MAINTENANCE WORKFLOW STATUSES
// ============================================================

const (
	MaintenanceStatusNone                     = "NONE"
	MaintenanceStatusRequested                = "REQUESTED"
	MaintenanceStatusAwaitingMaintenanceStart = "AWAITING_MAINTENANCE_START"
	MaintenanceStatusInProgress               = "IN_PROGRESS"
	MaintenanceStatusAwaitingParts            = "AWAITING_PARTS"
	MaintenanceStatusCompleted                = "COMPLETED"
)

// ============================================================
// MAINTENANCE REQUEST STATUSES
// ============================================================

const (
	RequestStatusRequested  = "REQUESTED"
	RequestStatusInProgress = "IN_PROGRESS"
	RequestStatusCompleted  = "COMPLETED"
)

// ============================================================
// MAINTENANCE PRIORITIES
// ============================================================

const (
	MaintenancePriorityNormal = "NORMAL"
	MaintenancePriorityHigh   = "HIGH"
	MaintenancePriorityAOG    = "AOG"
)

// ============================================================
// MAINTENANCE OUTCOMES
// ============================================================

const (
	MaintenanceOutcomeServiceable   = "SERVICEABLE"
	MaintenanceOutcomeUnserviceable = "UNSERVICEABLE"
)

// ============================================================
// ENGINE REGISTRATION INPUT
// ============================================================

// Only fields supplied by the airline during registration.
// System-managed fields are populated by the chaincode.
type RegisterEngineInput struct {
	EngineID             string `json:"engineId"`
	Manufacturer         string `json:"manufacturer"`
	Model                string `json:"model"`
	SerialNumber         string `json:"serialNumber"`
	AircraftMSN          string `json:"aircraftMsn"`
	AircraftRegistration string `json:"aircraftRegistration"`
	ManufactureDate      string `json:"manufactureDate"`
	TotalFlightMinutes   int64  `json:"totalFlightMinutes"`
	TotalFlightCycles    int64  `json:"totalFlightCycles"`
	OperationalStatus    string `json:"operationalStatus"`
	Location             string `json:"location"`
	StatusReason         string `json:"statusReason"`
	StatusEvidenceHash   string `json:"statusEvidenceHash"`
}

// ============================================================
// MAINTENANCE REQUEST INPUT
// ============================================================

type RequestMaintenanceInput struct {
	RequestID                string   `json:"requestId"`
	EngineID                 string   `json:"engineId"`
	Reason                   string   `json:"reason"`
	WorkScope                []string `json:"workScope"`
	Priority                 string   `json:"priority"`
	SupportingEvidenceHashes []string `json:"supportingEvidenceHashes"`
}

// ============================================================
// MAINTENANCE RECORD INPUT
// ============================================================

type RecordMaintenanceInput struct {
	RecordID            string `json:"recordId"`
	RequestID           string `json:"requestId"`
	EngineID            string `json:"engineId"`
	TechnicianReference string `json:"technicianReference"`
	WorkOrderReference  string `json:"workOrderReference"`
	MaintenanceType     string `json:"maintenanceType"`

	Findings         string `json:"findings"`
	ActionsPerformed string `json:"actionsPerformed"`

	PartsReplaced []PartReplacement `json:"partsReplaced"`

	FlightMinutesAtMaintenance int64 `json:"flightMinutesAtMaintenance"`
	FlightCyclesAtMaintenance  int64 `json:"flightCyclesAtMaintenance"`

	Outcome         string `json:"outcome"`
	WorkCompletedAt string `json:"workCompletedAt"`

	EvidenceHashes       []string `json:"evidenceHashes"`
	RegulatoryReferences []string `json:"regulatoryReferences"`
}
