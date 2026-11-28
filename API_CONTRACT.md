# AeroEngine-Blockchain — API Contract

**Version:** 1.0
**Prepared:** 2026-11-27
**Review status:** Approved by both project members on 2026-11-27.
**Scope:** Shared contract for Go chaincode, Node.js/Express backend and Streamlit frontend.

> API Contract 1.0 records the decisions approved by both project members. The original nine operations and signatures are preserved, and `GetMaintenanceRequests` is approved as the tenth operation. All ten operations are in scope; implementation and deployment progress are tracked separately.

## 1. Project configuration

| Setting | Agreed value |
|---|---|
| Project | `AeroEngine-Blockchain` |
| Channel | `mychannel` |
| Chaincode | `aeroengine` |
| Org1 MSP | `Org1MSP` — airline company |
| Org2 MSP | `Org2MSP` — maintenance company |
| Chaincode | Go |
| Backend | Node.js / Express, port `3000` |
| Frontend | Python / Streamlit, port `8502` |
| Gateway SDK | `@hyperledger/fabric-gateway` |
| gRPC | `@grpc/grpc-js` |

The Streamlit frontend calls the Node.js backend. It must not connect directly to Fabric or possess Fabric private keys.

The intended endorsement policy for state-changing chaincode transactions is:

```text
AND('Org1MSP.peer','Org2MSP.peer')
```

This policy is independent of chaincode authorization. The submitting client's MSP is checked by chaincode; the endorsement policy separately requires both peer organizations to endorse state-changing transactions.

## 2. Decision review from the teammate

The teammate's application-side review and the blockchain developer's approval are both complete. The following decisions are adopted as the shared implementation contract.

| # | Teammate proposal | Review against current Go work | Approved disposition |
|---:|---|---|---|
| 1 | Keep four-argument `UpdateEngineStatus`; infer category from enum | Preserves the already-agreed signature. Operational and maintenance enums are distinct. | Approved |
| 2 | Org1 supplies `requestId`; Org2 supplies `recordId` | Matches the input design in Draft 0.1. Neither is currently implemented as a transaction. | Approved |
| 3 | Generate `transferId` from Fabric transaction ID | Compatible with `GetTxID()` and guarantees transaction-scoped uniqueness. | Approved |
| 4 | Evidence hashes optional for academic demo | Compatible with `RegisterEngine`, which already allows an empty `statusEvidenceHash` and validates it if supplied. | Approved |
| 5 | Operational status permission follows current custodian | Coherent with physical custody and current `CustodianMSP` field. Retirement remains Org1-only. | Approved; implement rules in Section 7 |
| 6 | Maintenance completion only from `IN_PROGRESS` | Matches the existing state-flow design. `AWAITING_PARTS` must return to `IN_PROGRESS` first. | Approved |
| 7 | Verify history database on both peers | Required for `GetHistoryForKey` to work on both organizations' peers. | Approved |
| 8 | Error prefixes: `VALIDATION_ERROR`, `FORBIDDEN`, `NOT_FOUND`, `CONFLICT` | Current Go helpers return ordinary unprefixed errors. Implementation work is required. | Approved |
| 9 | Approve `{data: ...}` / `{error: ...}` REST envelope and HTTP status mapping | Compatible with the backend skeleton; not implemented yet. | Approved |
| 10 | JWT authentication and bcrypt password hashing; map accounts to non-admin Fabric identities | Backend currently has no authentication implementation. Identity granularity must be clarified for individual traceability. | Approved; see Section 11 |
| 11 | Defer pagination for initial demonstration | Acceptable for a small academic dataset, subject to peer `totalQueryLimit`. | Approved for demo |
| 12 | Validate `workCompletedAt`; generate `recordedAt` from Fabric transaction timestamp | Matches the existing distinction between claimed work completion and ledger recording time. | Approved |
| 13 | Add `GetMaintenanceRequests` and `GET /engines/:id/maintenance/requests` | Fills a real gap: Org2 needs to read requested scope/reason/priority before starting work. Adds one operation and one route. | Approved by both members; included in the ten-operation baseline |

### 2.1 Review of current implementation and implementation gaps

The following Go work has been shared and verified locally through terminal output:

- `Engine`, `MaintenanceRequest`, `PartReplacement`, `MaintenanceRecord`, `CustodyTransferRecord`, `EngineHistoryEntry`.
- `RegisterEngineInput`.
- `Org1MSP`, `Org2MSP`, `requireMSP`, `requireOrganization`.
- Shared validators.
- Composite-key and JSON storage helpers.
- `SmartContract`.
- `RegisterEngine`, `ReadEngine`, `GetAllEngines`.
- Unit tests for validators, storage, registration and read helpers.

These contract methods already have the agreed signatures:

```go
RegisterEngine(ctx contractapi.TransactionContextInterface, inputJSON string) (*Engine, error)
ReadEngine(ctx contractapi.TransactionContextInterface, engineID string) (*Engine, error)
GetAllEngines(ctx contractapi.TransactionContextInterface) ([]*Engine, error)
```

Their signatures must not be changed.

The current local implementation has **not** yet implemented:

- `RequestMaintenance`
- `RecordMaintenance`
- `UpdateEngineStatus`
- `TransferEngine`
- `GetEngineHistory`
- `GetMaintenanceHistory`
- chaincode entry point and live deployment

`RequestMaintenanceInput` is present in `chaincode/aeroengine/chaincode/models.go`; `gofmt` and `go test -count=1 ./...` completed successfully after its addition. `RecordMaintenanceInput` has not yet been added.

The current helpers return ordinary errors. The four stable chaincode error prefixes in Section 9 still need implementation.

## 3. Chaincode transaction contract

### 3.1 Approved baseline: ten methods

All methods are methods of `SmartContract` and use `contractapi.TransactionContextInterface` as their first argument.

| # | Exact method signature | Arguments after `ctx` | Gateway method | Client authorization |
|---:|---|---|---|---|
| 1 | `RegisterEngine(ctx contractapi.TransactionContextInterface, inputJSON string) (*Engine, error)` | One serialized `RegisterEngineInput` JSON string | `submitTransaction` | Org1 |
| 2 | `ReadEngine(ctx contractapi.TransactionContextInterface, engineID string) (*Engine, error)` | One string | `evaluateTransaction` | Org1, Org2 |
| 3 | `GetAllEngines(ctx contractapi.TransactionContextInterface) ([]*Engine, error)` | None | `evaluateTransaction` | Org1, Org2 |
| 4 | `RequestMaintenance(ctx contractapi.TransactionContextInterface, inputJSON string) (*MaintenanceRequest, error)` | One serialized `RequestMaintenanceInput` JSON string | `submitTransaction` | Org1 |
| 5 | `RecordMaintenance(ctx contractapi.TransactionContextInterface, inputJSON string) (*MaintenanceRecord, error)` | One serialized `RecordMaintenanceInput` JSON string | `submitTransaction` | Org2 |
| 6 | `UpdateEngineStatus(ctx contractapi.TransactionContextInterface, engineID, newStatus, reason, evidenceHash string) (*Engine, error)` | Four strings, exact order shown | `submitTransaction` | Conditional on status and current custodian |
| 7 | `TransferEngine(ctx contractapi.TransactionContextInterface, engineID, targetMSP, referenceID string) (*CustodyTransferRecord, error)` | Three strings, exact order shown | `submitTransaction` | Conditional on transfer direction |
| 8 | `GetEngineHistory(ctx contractapi.TransactionContextInterface, engineID string) ([]*EngineHistoryEntry, error)` | One string | `evaluateTransaction` | Org1, Org2 |
| 9 | `GetMaintenanceHistory(ctx contractapi.TransactionContextInterface, engineID string) ([]*MaintenanceRecord, error)` | One string | `evaluateTransaction` | Org1, Org2 |
| 10 | `GetMaintenanceRequests(ctx contractapi.TransactionContextInterface, engineID string) ([]*MaintenanceRequest, error)` | One string | `evaluateTransaction` | Org1, Org2 |

Across the approved ten methods, there are **five queries and five state-changing operations**.

### 3.2 Tenth method — approved

```go
GetMaintenanceRequests(
    ctx contractapi.TransactionContextInterface,
    engineID string,
) ([]*MaintenanceRequest, error)
```

Approved REST mapping:

| REST route | Chaincode method | Gateway method | Client authorization |
|---|---|---|---|
| `GET /engines/:id/maintenance/requests` | `GetMaintenanceRequests(ctx, engineID)` | `evaluateTransaction` | Org1, Org2 |

Purpose: return maintenance requests associated with one engine, including the active request and past requests. This lets the maintenance company read the airline's requested scope, reason and priority before work begins.

The implementation uses the `MAINTENANCE_REQUEST_BY_ENGINE` composite-key index, resolves each request ID to its primary `MAINTENANCE_REQUEST` record, and sorts the results oldest-to-newest by `requestedAt`, with `requestId` as a deterministic tie-breaker.

Both members have explicitly approved this extension. The approved total is **10 operations: five queries and five writes**. The original nine signatures remain unchanged.

### 3.3 JSON argument serialization

Complex input objects are passed as **one serialized JSON string**:

- `RegisterEngine(ctx, inputJSON)`
- `RequestMaintenance(ctx, inputJSON)`
- `RecordMaintenance(ctx, inputJSON)`

Scalar arguments are passed individually in their exact declared order. `GetAllEngines` takes no argument after `ctx`.

The backend uses `JSON.stringify(input)` for the three complex arguments. For routes containing `:id`, the route ID is authoritative; the backend inserts it into the chaincode input object and rejects or overwrites any conflicting body-supplied ID.

### 3.4 Submit versus evaluate

Across all ten approved methods:

- `submitTransaction`: `RegisterEngine`, `RequestMaintenance`, `RecordMaintenance`, `UpdateEngineStatus`, `TransferEngine` (five writes).
- `evaluateTransaction`: `ReadEngine`, `GetAllEngines`, `GetEngineHistory`, `GetMaintenanceHistory`, `GetMaintenanceRequests` (five queries).


The backend must wait for the state-changing transaction's commit result before returning a success response.

## 4. Persisted entity JSON schemas

The names and types in this section follow the Go struct JSON tags. Unless a Go field is explicitly tagged with `omitempty` (none of the current persisted model fields are), all declared fields are included in serialized objects. Optional string fields use `""`; optional slices should be initialized as `[]`, not `null`.

### 4.1 Engine

| JSON field | Type | Required in persisted record | Meaning |
|---|---|---:|---|
| `docType` | string | Yes | Constant `ENGINE` |
| `engineId` | string | Yes | Unique engine ID |
| `manufacturer` | string | Yes | Manufacturer |
| `model` | string | Yes | Engine model |
| `serialNumber` | string | Yes | Unique serial number within channel |
| `aircraftMsn` | string | Yes | Aircraft MSN; empty if not assigned |
| `aircraftRegistration` | string | Yes | Aircraft registration; empty if not assigned |
| `manufactureDate` | string | Yes | `YYYY-MM-DD` |
| `totalFlightMinutes` | integer | Yes | Non-negative, monotonic |
| `totalFlightCycles` | integer | Yes | Non-negative, monotonic |
| `operatorMsp` | string | Yes | Chaincode sets `Org1MSP` |
| `custodianMsp` | string | Yes | Current physical custodian MSP |
| `operationalStatus` | string | Yes | `SERVICEABLE`, `UNSERVICEABLE`, `RETIRED` |
| `maintenanceStatus` | string | Yes | `NONE`, `REQUESTED`, `AWAITING_MAINTENANCE_START`, `IN_PROGRESS`, `AWAITING_PARTS`, `COMPLETED` |
| `activeMaintenanceRequestId` | string | Yes | Empty when no active request |
| `lastMaintenanceRequestId` | string | Yes | Empty before first request |
| `lastMaintenanceRecordId` | string | Yes | Empty before first maintenance record |
| `location` | string | Yes | Recorded location; may be empty |
| `statusReason` | string | Yes | Latest status-change reason; may be empty |
| `statusEvidenceHash` | string | Yes | SHA-256 hash; may be empty |
| `createdAt` | string | Yes | Fabric transaction timestamp, RFC3339 UTC |
| `updatedAt` | string | Yes | Fabric transaction timestamp, RFC3339 UTC |
| `createdBy` | string | Yes | Fabric client identity ID |
| `updatedBy` | string | Yes | Fabric client identity ID |

### 4.2 MaintenanceRequest

| JSON field | Type | Required in persisted record | Meaning |
|---|---|---:|---|
| `docType` | string | Yes | Constant `MAINTENANCE_REQUEST` |
| `requestId` | string | Yes | Unique ID supplied by Org1 |
| `engineId` | string | Yes | Target engine |
| `requestedByMsp` | string | Yes | Derived from caller MSP |
| `requestedBy` | string | Yes | Authenticated Fabric client identity ID |
| `assignedToMsp` | string | Yes | Chaincode sets `Org2MSP` |
| `reason` | string | Yes | Reason for maintenance |
| `workScope` | string array | Yes | Requested work items |
| `priority` | string | Yes | `NORMAL`, `HIGH`, or `AOG` |
| `supportingEvidenceHashes` | string array | Yes | SHA-256 hashes; may be empty |
| `status` | string | Yes | `REQUESTED`, `IN_PROGRESS`, `COMPLETED` |
| `requestedAt` | string | Yes | Fabric transaction timestamp |
| `updatedAt` | string | Yes | Latest Fabric transaction timestamp |
| `completedAt` | string | Yes | Empty until completed |

### 4.3 PartReplacement

| JSON field | Type | Required when item exists | Meaning |
|---|---|---:|---|
| `partNumber` | string | Yes | Part number |
| `removedSerialNumber` | string | Yes | Removed part serial; empty if not applicable |
| `installedSerialNumber` | string | Yes | Installed part serial; empty if not applicable |

### 4.4 MaintenanceRecord

| JSON field | Type | Required in persisted record | Meaning |
|---|---|---:|---|
| `docType` | string | Yes | Constant `MAINTENANCE_RECORD` |
| `recordId` | string | Yes | Unique ID supplied by Org2 |
| `requestId` | string | Yes | Related maintenance request |
| `engineId` | string | Yes | Target engine |
| `providerMsp` | string | Yes | Chaincode sets `Org2MSP` |
| `technicianReference` | string | Yes | Maintenance provider's technician reference |
| `workOrderReference` | string | Yes | Work-order reference |
| `maintenanceType` | string | Yes | Work category |
| `findings` | string | Yes | Findings |
| `actionsPerformed` | string | Yes | Work performed |
| `partsReplaced` | `PartReplacement[]` | Yes | May be empty |
| `flightMinutesAtMaintenance` | integer | Yes | Non-negative and not less than engine's prior total |
| `flightCyclesAtMaintenance` | integer | Yes | Non-negative and not less than engine's prior total |
| `outcome` | string | Yes | `SERVICEABLE` or `UNSERVICEABLE` |
| `workCompletedAt` | string | Yes | Claimed completion time, RFC3339 |
| `evidenceHashes` | string array | Yes | SHA-256 hashes; may be empty |
| `regulatoryReferences` | string array | Yes | References; may be empty |
| `recordedAt` | string | Yes | Fabric transaction timestamp |
| `recordedBy` | string | Yes | Fabric client identity ID |
| `transactionId` | string | Yes | Fabric transaction ID |

### 4.5 CustodyTransferRecord

| JSON field | Type | Required | Meaning |
|---|---|---:|---|
| `docType` | string | Yes | Constant `CUSTODY_TRANSFER` |
| `transferId` | string | Yes | Exactly the Fabric transaction ID |
| `engineId` | string | Yes | Target engine |
| `fromMsp` | string | Yes | Previous custodian |
| `toMsp` | string | Yes | New custodian |
| `referenceId` | string | Yes | Request ID or completed record ID |
| `transferredBy` | string | Yes | Fabric client identity ID |
| `transferredAt` | string | Yes | Fabric transaction timestamp |
| `transactionId` | string | Yes | Fabric transaction ID; same value as `transferId` |

### 4.6 EngineHistoryEntry

| JSON field | Type | Required | Meaning |
|---|---|---:|---|
| `txId` | string | Yes | Fabric transaction ID |
| `timestamp` | string | Yes | History timestamp, RFC3339 UTC |
| `isDelete` | boolean | Yes | Whether this entry is a deletion |
| `value` | object or `null` | Yes | Full historical Engine JSON, or `null` for deletion |

## 5. Transaction input schemas

Client inputs must not supply chaincode-managed MSPs, caller identity IDs, workflow status, Fabric timestamps or transaction IDs. The chaincode derives these values from the authenticated Fabric transaction context.

### 5.1 RegisterEngineInput — `POST /engines`

```json
{
  "engineId": "ENGINE-001",
  "manufacturer": "CFM International",
  "model": "LEAP-1A",
  "serialNumber": "SN-001",
  "aircraftMsn": "MSN12345",
  "aircraftRegistration": "CN-ABC",
  "manufactureDate": "2024-05-15",
  "totalFlightMinutes": 12000,
  "totalFlightCycles": 4500,
  "operationalStatus": "SERVICEABLE",
  "location": "Casablanca",
  "statusReason": "",
  "statusEvidenceHash": ""
}
```

Required: `engineId`, `manufacturer`, `model`, `serialNumber`, `manufactureDate`, `totalFlightMinutes`, `totalFlightCycles`, `operationalStatus`.

Optional: `aircraftMsn`, `aircraftRegistration` (must be supplied together), `location`, `statusReason`, `statusEvidenceHash`.

Rules: initial status cannot be `RETIRED`; flight metrics cannot be negative; manufacture date must be `YYYY-MM-DD` and not in the future; a reason is required for initial `UNSERVICEABLE`; an evidence hash is optional but must be 64 hexadecimal SHA-256 characters when supplied.

### 5.2 RequestMaintenanceInput — `POST /engines/:id/maintenance/request`

```json
{
  "requestId": "REQ-2026-001",
  "engineId": "ENGINE-001",
  "reason": "Scheduled inspection and oil system check",
  "workScope": ["Inspect oil system", "Inspect fan blades"],
  "priority": "NORMAL",
  "supportingEvidenceHashes": []
}
```

Required: `requestId`, `engineId` (backend inserts route ID), `reason`, non-empty `workScope`, `priority`.

Optional: `supportingEvidenceHashes` (empty array allowed).

`priority` must be `NORMAL`, `HIGH` or `AOG`. The chaincode sets requesting MSP and identity, assigns `Org2MSP`, and generates status and timestamps. The user-supplied `requestId` must be unique.

### 5.3 RecordMaintenanceInput — `POST /engines/:id/maintenance`

```json
{
  "recordId": "REC-2026-001",
  "requestId": "REQ-2026-001",
  "engineId": "ENGINE-001",
  "technicianReference": "TECH-042",
  "workOrderReference": "WO-2026-001",
  "maintenanceType": "SCHEDULED_INSPECTION",
  "findings": "Oil filter contamination observed",
  "actionsPerformed": "Filter replaced and system inspected",
  "partsReplaced": [
    {
      "partNumber": "FILTER-001",
      "removedSerialNumber": "OLD-001",
      "installedSerialNumber": "NEW-001"
    }
  ],
  "flightMinutesAtMaintenance": 12000,
  "flightCyclesAtMaintenance": 4500,
  "outcome": "SERVICEABLE",
  "workCompletedAt": "2026-11-27T10:30:00Z",
  "evidenceHashes": [],
  "regulatoryReferences": ["AMM 79-00-00"]
}
```

Required: `recordId`, `requestId`, `engineId` (backend inserts route ID), `technicianReference`, `workOrderReference`, `maintenanceType`, `findings`, `actionsPerformed`, both flight metrics, `outcome`, `workCompletedAt`.

Optional: `partsReplaced`, `evidenceHashes`, `regulatoryReferences` (empty arrays allowed).

Rules: Org2 only; engine must be in Org2 custody; `requestId` must match its active request; maintenance request and engine workflow status must be `IN_PROGRESS`; `recordId` must be unique; flight metrics cannot decrease; outcome must be `SERVICEABLE` or `UNSERVICEABLE`; `workCompletedAt` must be a valid RFC3339 timestamp and cannot be later than the Fabric transaction timestamp. The chaincode generates `recordedAt`, `recordedBy`, `providerMsp` and `transactionId`.

### 5.4 UpdateEngineStatus — `PATCH /engines/:id/status`

```json
{
  "newStatus": "UNSERVICEABLE",
  "reason": "Oil pressure outside approved operating range",
  "evidenceHash": ""
}
```

Required: `newStatus`, `reason`.

Optional: `evidenceHash` (when supplied, must be a valid SHA-256 hash).

The backend passes four individual strings after `ctx`: path `engineId`, body `newStatus`, body `reason`, body `evidenceHash`.

**Category inference (no signature change):**

- Operational enum values: `UNSERVICEABLE`, `RETIRED`.
- Maintenance workflow enum values accepted by this method: `IN_PROGRESS`, `AWAITING_PARTS`.
- `SERVICEABLE` can only be set by a completed `RecordMaintenance` with outcome `SERVICEABLE`.
- `REQUESTED` is set by `RequestMaintenance`.
- `AWAITING_MAINTENANCE_START` is set by Org1-to-Org2 `TransferEngine`.
- `COMPLETED` is set by `RecordMaintenance`.

The function must reject any unknown or disallowed status value. The four-argument signature is retained exactly.

### 5.5 TransferEngine — `POST /engines/:id/transfer`

```json
{
  "targetMsp": "Org2MSP",
  "referenceId": "REQ-2026-001"
}
```

Required: `targetMsp`, `referenceId`.

The backend passes three individual strings after `ctx`: path `engineId`, `targetMsp`, `referenceId`. `transferId` is not accepted from the client; chaincode sets it to the transaction ID returned by `ctx.GetStub().GetTxID()`.

## 6. REST endpoints, examples and response envelope

### 6.1 Common response envelope

Success for a single object:

```json
{ "data": { } }
```

Success for a collection:

```json
{ "data": [] }
```

Error:

```json
{
  "error": {
    "code": "CONFLICT",
    "message": "engine ENGINE-001 already has an active maintenance request"
  }
}
```

The backend decodes the Fabric Gateway response bytes as UTF-8 JSON and wraps the parsed object or array in `data`.

### 6.2 `POST /engines` — RegisterEngine

Caller: Org1. Gateway: `submitTransaction('RegisterEngine', JSON.stringify(input))`. Success: HTTP `201`.

Request: Section 5.1.

Response example:

```json
{
  "data": {
    "docType": "ENGINE",
    "engineId": "ENGINE-001",
    "manufacturer": "CFM International",
    "model": "LEAP-1A",
    "serialNumber": "SN-001",
    "aircraftMsn": "MSN12345",
    "aircraftRegistration": "CN-ABC",
    "manufactureDate": "2024-05-15",
    "totalFlightMinutes": 12000,
    "totalFlightCycles": 4500,
    "operatorMsp": "Org1MSP",
    "custodianMsp": "Org1MSP",
    "operationalStatus": "SERVICEABLE",
    "maintenanceStatus": "NONE",
    "activeMaintenanceRequestId": "",
    "lastMaintenanceRequestId": "",
    "lastMaintenanceRecordId": "",
    "location": "Casablanca",
    "statusReason": "",
    "statusEvidenceHash": "",
    "createdAt": "2026-11-27T10:00:00Z",
    "updatedAt": "2026-11-27T10:00:00Z",
    "createdBy": "<Fabric client identity ID>",
    "updatedBy": "<Fabric client identity ID>"
  }
}
```

### 6.3 `GET /engines` — GetAllEngines

Caller: Org1 or Org2. Gateway: `evaluateTransaction('GetAllEngines')`. Success: HTTP `200`.

Request: no body.

Response example:

```json
{
  "data": [
    {
      "docType": "ENGINE",
      "engineId": "ENGINE-001",
      "manufacturer": "CFM International",
      "model": "LEAP-1A",
      "serialNumber": "SN-001",
      "aircraftMsn": "MSN12345",
      "aircraftRegistration": "CN-ABC",
      "manufactureDate": "2024-05-15",
      "totalFlightMinutes": 12000,
      "totalFlightCycles": 4500,
      "operatorMsp": "Org1MSP",
      "custodianMsp": "Org1MSP",
      "operationalStatus": "SERVICEABLE",
      "maintenanceStatus": "NONE",
      "activeMaintenanceRequestId": "",
      "lastMaintenanceRequestId": "",
      "lastMaintenanceRecordId": "",
      "location": "Casablanca",
      "statusReason": "",
      "statusEvidenceHash": "",
      "createdAt": "2026-11-27T10:00:00Z",
      "updatedAt": "2026-11-27T10:00:00Z",
      "createdBy": "<Fabric client identity ID>",
      "updatedBy": "<Fabric client identity ID>"
    }
  ]
}
```

An empty ledger returns `{"data":[]}`, not `null`.

### 6.4 `GET /engines/:id` — ReadEngine

Caller: Org1 or Org2. Gateway: `evaluateTransaction('ReadEngine', engineId)`. Success: HTTP `200`.

Request: no body; example path `/engines/ENGINE-001`.

Response: one full `Engine` object as shown in Section 6.2, inside `data`.

### 6.5 `POST /engines/:id/maintenance/request` — RequestMaintenance

Caller: Org1. Gateway: `submitTransaction('RequestMaintenance', JSON.stringify(input))`. Success: HTTP `201`.

Request: Section 5.2; backend inserts the route's `id` as `engineId`.

Response example:

```json
{
  "data": {
    "docType": "MAINTENANCE_REQUEST",
    "requestId": "REQ-2026-001",
    "engineId": "ENGINE-001",
    "requestedByMsp": "Org1MSP",
    "requestedBy": "<Fabric client identity ID>",
    "assignedToMsp": "Org2MSP",
    "reason": "Scheduled inspection and oil system check",
    "workScope": ["Inspect oil system", "Inspect fan blades"],
    "priority": "NORMAL",
    "supportingEvidenceHashes": [],
    "status": "REQUESTED",
    "requestedAt": "2026-11-27T10:10:00Z",
    "updatedAt": "2026-11-27T10:10:00Z",
    "completedAt": ""
  }
}
```

### 6.6 `POST /engines/:id/maintenance` — RecordMaintenance

Caller: Org2. Gateway: `submitTransaction('RecordMaintenance', JSON.stringify(input))`. Success: HTTP `201`.

Request: Section 5.3; backend inserts the route `id` as `engineId`.

Response example:

```json
{
  "data": {
    "docType": "MAINTENANCE_RECORD",
    "recordId": "REC-2026-001",
    "requestId": "REQ-2026-001",
    "engineId": "ENGINE-001",
    "providerMsp": "Org2MSP",
    "technicianReference": "TECH-042",
    "workOrderReference": "WO-2026-001",
    "maintenanceType": "SCHEDULED_INSPECTION",
    "findings": "Oil filter contamination observed",
    "actionsPerformed": "Filter replaced and system inspected",
    "partsReplaced": [],
    "flightMinutesAtMaintenance": 12000,
    "flightCyclesAtMaintenance": 4500,
    "outcome": "SERVICEABLE",
    "workCompletedAt": "2026-11-27T10:30:00Z",
    "evidenceHashes": [],
    "regulatoryReferences": ["AMM 79-00-00"],
    "recordedAt": "2026-11-27T10:45:00Z",
    "recordedBy": "<Fabric client identity ID>",
    "transactionId": "<Fabric transaction ID>"
  }
}
```

### 6.7 `PATCH /engines/:id/status` — UpdateEngineStatus

Caller: conditional Org1 or Org2. Gateway:

```js
submitTransaction(
  'UpdateEngineStatus',
  engineId,
  newStatus,
  reason,
  evidenceHash
)
```

Success: HTTP `200`. Request: Section 5.4. Response: updated full `Engine` object inside `data`.

### 6.8 `POST /engines/:id/transfer` — TransferEngine

Caller: conditional Org1 or Org2. Gateway:

```js
submitTransaction('TransferEngine', engineId, targetMsp, referenceId)
```

Success: HTTP `201`.

Request: Section 5.5.

Response example for Org1-to-Org2:

```json
{
  "data": {
    "docType": "CUSTODY_TRANSFER",
    "transferId": "<Fabric transaction ID>",
    "engineId": "ENGINE-001",
    "fromMsp": "Org1MSP",
    "toMsp": "Org2MSP",
    "referenceId": "REQ-2026-001",
    "transferredBy": "<Fabric client identity ID>",
    "transferredAt": "2026-11-27T10:20:00Z",
    "transactionId": "<same Fabric transaction ID>"
  }
}
```

### 6.9 `GET /engines/:id/history` — GetEngineHistory

Caller: Org1 or Org2. Gateway: `evaluateTransaction('GetEngineHistory', engineId)`. Success: HTTP `200`.

Request: no body.

Response example:

```json
{
  "data": [
    {
      "txId": "<Fabric transaction ID>",
      "timestamp": "2026-11-27T10:00:00Z",
      "isDelete": false,
      "value": {
        "docType": "ENGINE",
        "engineId": "ENGINE-001",
        "manufacturer": "CFM International",
        "model": "LEAP-1A",
        "serialNumber": "SN-001",
        "aircraftMsn": "MSN12345",
        "aircraftRegistration": "CN-ABC",
        "manufactureDate": "2024-05-15",
        "totalFlightMinutes": 12000,
        "totalFlightCycles": 4500,
        "operatorMsp": "Org1MSP",
        "custodianMsp": "Org1MSP",
        "operationalStatus": "SERVICEABLE",
        "maintenanceStatus": "NONE",
        "activeMaintenanceRequestId": "",
        "lastMaintenanceRequestId": "",
        "lastMaintenanceRecordId": "",
        "location": "Casablanca",
        "statusReason": "",
        "statusEvidenceHash": "",
        "createdAt": "2026-11-27T10:00:00Z",
        "updatedAt": "2026-11-27T10:00:00Z",
        "createdBy": "<Fabric client identity ID>",
        "updatedBy": "<Fabric client identity ID>"
      }
    }
  ]
}
```

`value` is the full historical `Engine` JSON. A deletion event has `isDelete: true` and `value: null`. Fabric history order is newest-to-oldest.

### 6.10 `GET /engines/:id/maintenance` — GetMaintenanceHistory

Caller: Org1 or Org2. Gateway: `evaluateTransaction('GetMaintenanceHistory', engineId)`. Success: HTTP `200`.

Request: no body.

Response example:

```json
{
  "data": [
    {
      "docType": "MAINTENANCE_RECORD",
      "recordId": "REC-2026-001",
      "requestId": "REQ-2026-001",
      "engineId": "ENGINE-001",
      "providerMsp": "Org2MSP",
      "technicianReference": "TECH-042",
      "workOrderReference": "WO-2026-001",
      "maintenanceType": "SCHEDULED_INSPECTION",
      "findings": "Oil filter contamination observed",
      "actionsPerformed": "Filter replaced and system inspected",
      "partsReplaced": [],
      "flightMinutesAtMaintenance": 12000,
      "flightCyclesAtMaintenance": 4500,
      "outcome": "SERVICEABLE",
      "workCompletedAt": "2026-11-27T10:30:00Z",
      "evidenceHashes": [],
      "regulatoryReferences": ["AMM 79-00-00"],
      "recordedAt": "2026-11-27T10:45:00Z",
      "recordedBy": "<Fabric client identity ID>",
      "transactionId": "<Fabric transaction ID>"
    }
  ]
}
```

Return records oldest-to-newest, sorted by `recordedAt`, then `recordId`. Return `[]` when none exist.

### 6.11 `GET /engines/:id/maintenance/requests` — GetMaintenanceRequests

**Approved tenth operation.**

Caller: Org1 or Org2. Gateway: `evaluateTransaction('GetMaintenanceRequests', engineId)`. Expected success: HTTP `200`.

Request: no body.

Response example:

```json
{
  "data": [
    {
      "docType": "MAINTENANCE_REQUEST",
      "requestId": "REQ-2026-001",
      "engineId": "ENGINE-001",
      "requestedByMsp": "Org1MSP",
      "requestedBy": "<Fabric client identity ID>",
      "assignedToMsp": "Org2MSP",
      "reason": "Scheduled inspection and oil system check",
      "workScope": ["Inspect oil system", "Inspect fan blades"],
      "priority": "NORMAL",
      "supportingEvidenceHashes": [],
      "status": "REQUESTED",
      "requestedAt": "2026-11-27T10:10:00Z",
      "updatedAt": "2026-11-27T10:10:00Z",
      "completedAt": ""
    }
  ]
}
```

Return requests oldest-to-newest, sorted by `requestedAt`, then `requestId`. Return `[]` when none exist. This endpoint is separate from `GetMaintenanceHistory`, which returns maintenance records/interventions, not requests.

## 7. Maintenance and custody state transitions

### 7.1 MaintenanceStatus matrix

| Current | Next | Function | Caller and preconditions |
|---|---|---|---|
| `NONE` | `REQUESTED` | `RequestMaintenance` | Org1; custodian Org1; not retired; no active request |
| `COMPLETED` | `REQUESTED` | `RequestMaintenance` | Org1; custodian Org1; not retired; no active request |
| `REQUESTED` | `AWAITING_MAINTENANCE_START` | `TransferEngine` | Org1 transfers custody to Org2 using active request ID |
| `AWAITING_MAINTENANCE_START` | `IN_PROGRESS` | `UpdateEngineStatus` | Org2 is current custodian; active request exists |
| `IN_PROGRESS` | `AWAITING_PARTS` | `UpdateEngineStatus` | Org2 is current custodian; active request exists |
| `AWAITING_PARTS` | `IN_PROGRESS` | `UpdateEngineStatus` | Org2 is current custodian; work resumes |
| `IN_PROGRESS` | `COMPLETED` | `RecordMaintenance` | Org2 has custody; active request matches; valid record and metrics |
| `AWAITING_PARTS` | `COMPLETED` | Not allowed | Work must resume as `IN_PROGRESS` before completion |

`RequestMaintenance` creates request status `REQUESTED`. When `UpdateEngineStatus` moves the engine to `IN_PROGRESS`, the request status also becomes `IN_PROGRESS`. `AWAITING_PARTS` does not complete the request. `RecordMaintenance` sets request status `COMPLETED`, fills `completedAt`, clears the engine's active request ID, sets `lastMaintenanceRecordId`, and sets maintenance status `COMPLETED`.

### 7.2 Custody transitions

| From | To | Function | Required reference | Preconditions |
|---|---|---|---|---|
| `Org1MSP` | `Org2MSP` | `TransferEngine` | Active `MaintenanceRequest.requestId` | Caller Org1; current custodian Org1; request belongs to engine, assigned to Org2 and is `REQUESTED` |
| `Org2MSP` | `Org1MSP` | `TransferEngine` | Completed `MaintenanceRecord.recordId` | Caller Org2; current custodian Org2; referenced record belongs to engine; maintenance status `COMPLETED` |

Custody represents physical possession/responsibility, not legal ownership. `operatorMsp` remains `Org1MSP`.

`transferId` and `transactionId` are both set to the Fabric transaction ID for that transfer.

### 7.3 OperationalStatus matrix

| Current | Next | Function | Rule |
|---|---|---|---|
| `SERVICEABLE` | `UNSERVICEABLE` | `UpdateEngineStatus` | Only current custodian; reason required; evidence hash optional ||
| `UNSERVICEABLE` | `SERVICEABLE` | `RecordMaintenance` only | Only completed record with outcome `SERVICEABLE` |
| `SERVICEABLE` or `UNSERVICEABLE` | `RETIRED` | `UpdateEngineStatus` | Org1 only; Org1 must be current custodian; no active request |
| `RETIRED` | Any other status | Not allowed | Retirement is terminal |

A record with outcome `UNSERVICEABLE` completes the maintenance request but leaves the engine unserviceable. Custody may then return to Org1.

### 7.4 UpdateEngineStatus enum inference and permissions

The four-string signature is fixed:

```go
UpdateEngineStatus(ctx, engineID, newStatus, reason, evidenceHash)
```

The `newStatus` enum determines which field changes:

- `UNSERVICEABLE`: changes `operationalStatus`; caller must be the current custodian (Org1 or Org2); reason required; evidence optional.
- `RETIRED`: changes `operationalStatus`; Org1 only, Org1 must hold custody, and there must be no active maintenance request.
- `IN_PROGRESS`: changes `maintenanceStatus`; Org2 only, Org2 must hold custody, engine must be `AWAITING_MAINTENANCE_START` or `AWAITING_PARTS`, and an active request must exist. Also update its request status to `IN_PROGRESS`.
- `AWAITING_PARTS`: changes `maintenanceStatus`; Org2 only, Org2 must hold custody, engine must currently be `IN_PROGRESS`, and an active request must exist.
- `SERVICEABLE`, `REQUESTED`, `AWAITING_MAINTENANCE_START`, `COMPLETED`, and unknown values are rejected by this method because their transitions belong to other transactions.

A status update must set `statusReason`, `updatedAt`, and `updatedBy`. `statusReason` is required. `statusEvidenceHash` is optional and must be a valid SHA-256 hash when supplied. For maintenance workflow updates, `statusReason` records the reason for the latest status change.

### 7.5 Invariants

- At most one active request per engine.
- A request references an existing, non-retired engine.
- Provider is assigned by chaincode to Org2.
- Maintenance record must match the engine's active request and Org2 must hold custody.
- Flight minutes and cycles cannot decrease.
- Maintenance records are append-only; corrections are represented by new entries.
- `workCompletedAt` is a claimed work-completion time. `recordedAt` is the Fabric transaction timestamp; neither independently proves physical work timing.

## 8. Authorization and endorsement

| Operation | Org1 client | Org2 client |
|---|---|---|
| RegisterEngine | Allow | Deny |
| ReadEngine | Allow | Allow |
| GetAllEngines | Allow | Allow |
| RequestMaintenance | Allow | Deny |
| RecordMaintenance | Deny | Allow |
| UpdateEngineStatus | Conditional | Conditional |
| TransferEngine | Conditional | Conditional |
| GetEngineHistory | Allow | Allow |
| GetMaintenanceHistory | Allow | Allow |
| GetMaintenanceRequests | Allow | Allow |

For UpdateEngineStatus and TransferEngine, the exact conditional rules are in Section 7.

The backend must select a Fabric Gateway identity based on the verified authenticated account and its organization mapping. Never trust a caller-supplied `mspId` field to choose the Fabric identity.

The endorsement policy `AND('Org1MSP.peer','Org2MSP.peer')` requires both organizations' peers to endorse each state-changing transaction. MSP caller authorization is a separate check.

## 9. Validation and error contract

### 9.1 Shared validation rules

- Identifiers: 1–64 characters; first character is alphanumeric; remaining characters may be alphanumeric, `.`, `_`, `-`; normalize selected IDs to uppercase consistently.
- Required strings: trim whitespace, reject empty and overlong values.
- Enums: exact uppercase values from the declared set.
- Flight minutes/cycles: non-negative integers; maintenance values cannot be less than current engine values.
- SHA-256 hashes: exactly 64 hexadecimal characters. Hashes provide integrity checking, not evidence authenticity.
- `manufactureDate`: `YYYY-MM-DD`, not later than transaction date.
- `workCompletedAt`: RFC3339/RFC3339Nano with timezone, and not later than Fabric transaction timestamp.
- Unknown JSON properties are rejected in complex JSON inputs.
- Clients cannot set caller MSP, Fabric client identity, transaction ID, or ledger timestamps.
- Composite-key attributes must be valid UTF-8 and must not contain Fabric's reserved null character.

### 9.2 Stable chaincode error prefixes

Chaincode errors must begin with exactly one of these prefixes followed by a colon and a human-readable message:

```text
VALIDATION_ERROR: <message>
FORBIDDEN: <message>
NOT_FOUND: <message>
CONFLICT: <message>
```

Use these categories consistently:

| Prefix | Meaning | HTTP mapping |
|---|---|---:|
| `VALIDATION_ERROR` | Malformed JSON, missing/invalid input, invalid enum/hash/timestamp | 400 |
| `FORBIDDEN` | MSP or business permission denied | 403 |
| `NOT_FOUND` | Engine, request or record does not exist | 404 |
| `CONFLICT` | Duplicate ID/serial, active request already exists, wrong state or custody conflict | 409 |

The prefix is a stable machine-readable code. The suffix is explanatory text and may change. The backend must parse the prefix, not search for phrases in the message.

Backend-originated errors:

| HTTP | Code | Typical cause |
|---:|---|---|
| 401 | `UNAUTHENTICATED` | Missing, invalid or expired JWT |
| 502 | `FABRIC_UNAVAILABLE` | Gateway, peer, orderer or commit-status connectivity failure |
| 500 | `INTERNAL_ERROR` | Unknown/unclassified failure |

REST error envelope:

```json
{
  "error": {
    "code": "CONFLICT",
    "message": "engine ENGINE-001 already has an active maintenance request"
  }
}
```

The four chaincode prefixes must be implemented in Go. Current validation, registration and authorization helpers still return ordinary errors without these prefixes.

## 10. History queries and Gateway behavior

### 10.1 Engine history

- Use `GetHistoryForKey` on the engine's primary `ENGINE` composite key.
- Map each result to `EngineHistoryEntry`: `txId`, `timestamp`, `isDelete`, `value`.
- Preserve the complete historical Engine JSON in `value`; deletion entries use JSON `null`.
- Fabric history is returned newest-to-oldest.
- `GetHistoryForKey` requires `core.ledger.history.enableHistoryDatabase=true` on the peer executing the query. Verify this configuration on **both** Org1 and Org2 peers.
- History is read-only; do not use history queries in a state-changing transaction.

### 10.2 Maintenance history

- Query `MAINTENANCE_RECORD_BY_ENGINE` with `engineId`.
- Resolve each index entry to the primary `MAINTENANCE_RECORD` object.
- Sort oldest-to-newest by `recordedAt`, then `recordId`.
- Return `[]` when no records exist.

### 10.3 Maintenance-request query

The approved query implementation:

- Query `MAINTENANCE_REQUEST_BY_ENGINE` with `engineId`.
- Each index value contains the referenced `requestId`; resolve it to the primary `MAINTENANCE_REQUEST` record.
- Sort oldest-to-newest by `requestedAt`, then `requestId`.
- Return `[]` when no requests exist.

### 10.4 Query limits and pagination

Pagination is deferred for the academic demonstration. The peer `totalQueryLimit` applies to range and partial-composite-key queries, including `GetAllEngines`, `GetMaintenanceHistory`, and `GetMaintenanceRequests`. These queries may return limited results when the dataset exceeds the configured limit. `GetHistoryForKey` is a separate history-query mechanism and is not governed by this range-query limit. Add pagination if the demo dataset can exceed the configured query limit.

## 11. Backend authentication and Fabric Gateway identities

The backend authenticates Streamlit users using JWT sessions and bcrypt-compatible password hashing (the current Node implementation uses `bcryptjs`):

- Store password hashes generated with bcrypt; never store plaintext passwords.
- Issue signed JWTs after successful authentication; validate signature and expiry on every protected request.
- Keep JWT signing secret/private key and database credentials in ignored environment configuration, never Git.
- The backend derives the user's organization from the verified server-side account mapping, not from an untrusted body or query parameter.
- Map authenticated accounts to separate non-admin Fabric client identities for `Org1MSP` and `Org2MSP`.
- Chaincode continues to authorize the Fabric transaction submitter via the certificate MSP (`cid.GetMSPID`) and records the Fabric client identity ID (`cid.GetID`).

**Approved demonstration mapping:** use one distinct non-admin Fabric client identity for each authenticated demonstration account:

| Authenticated account | Organization | Fabric client identity |
|---|---|---|
| `airline` | `Org1MSP` | Dedicated non-admin Org1 client identity |
| `maintenance` | `Org2MSP` | Dedicated non-admin Org2 client identity |

After JWT verification, the backend looks up the account server-side and selects its configured Fabric identity. The client must never choose the MSP or identity through a request field. `requestedBy` and `recordedBy` identify the Fabric certificate used by the account. If more employee accounts are added later, provision a distinct non-admin Fabric identity for each account when individual on-chain attribution is required. Private keys remain on the blockchain/backend host and are never placed in GitHub or Streamlit.

### 11.1 Gateway connection requirements

The Node backend uses `@hyperledger/fabric-gateway` and `@grpc/grpc-js`. For each organization:

1. Open a TLS gRPC connection to a Gateway-enabled peer endpoint.
2. Trust that peer's TLS root CA.
3. Provide the client X.509 certificate and a signer backed by its private key.
4. Set the identity MSP ID exactly to `Org1MSP` or `Org2MSP`.
5. Connect through Fabric Gateway, then select `getNetwork('mychannel')` and `getContract('aeroengine')`.
6. Use `evaluateTransaction` for the five query functions and `submitTransaction` for the five write functions.
7. Decode returned bytes as UTF-8 JSON.
8. Wait for transaction commit success before responding to the REST caller.

Known test-network endpoints when backend runs in the same WSL environment:

| Organization | Peer endpoint | TLS server name |
|---|---|---|
| Org1 | `localhost:7051` | `peer0.org1.example.com` |
| Org2 | `localhost:9051` | `peer0.org2.example.com` |

If backend runs on Windows or another machine, adjust endpoint, TLS server-name override and CA path. Only the backend needs Fabric connectivity.

Reuse Gateway/gRPC connections safely and close them on controlled server shutdown. Never use admin identities for the application. Keep private keys, certificates with private material, wallets, generated identity directories and `.env` files out of Git.

## 12. Implementation status and next steps

### Verified local implementation

- Models and JSON tags described in Section 4.
- `RegisterEngineInput`.
- MSP authorization helpers.
- Validation helpers and tests.
- Storage helpers and tests.
- `SmartContract`.
- `RegisterEngine`, `ReadEngine`, `GetAllEngines`.
- All validation, storage, registration and read unit tests passed using local mocks.

### Application-side status reported by the teammate and checked against the latest remote branch

- Latest observed `dev-application` HEAD: `8a5c3508e2d3512c115d4c3ed095f35b25937b74` (commit message: add maintenance request query as tenth business API endpoint).
- Latest observed `dev-blockchain` HEAD before final contract/source commit: `2cbfc316017b7a4b991ca9b18cdc9eb2bfa80aa7`; it contains Draft 0.1 of `API_CONTRACT.md`, while the current Go source remains local and unpushed.
- The remote backend contains JWT authentication, bcryptjs password verification, server-side account-to-organization mapping, and authenticated engine routes.
- Both demonstration accounts (`airline` / Org1MSP and `maintenance` / Org2MSP) were reported tested by the application developer.
- Streamlit login/logout and organization-specific navigation/dashboards were reported tested by the application developer.
- The ten business route handlers are currently placeholders that return HTTP 503 until Fabric Gateway integration is implemented. This was confirmed by reading `backend/src/routes/engines.cjs` on `dev-application`.
- The backend's `/api/health` currently reports `blockchain: not_connected`; live Gateway integration and actual chaincode authorization remain pending.
- The application developer reports `npm audit` has zero known vulnerabilities. This is a teammate-reported result, not independently rerun here.

### Not yet verified or implemented

- `RequestMaintenanceInput` was added to the correct `models.go` and the full Go package test command passed after the change.
- `RecordMaintenanceInput` still needs to be added.
- `RequestMaintenance`, `RecordMaintenance`, `UpdateEngineStatus`, `TransferEngine`, `GetEngineHistory`, `GetMaintenanceHistory` are not implemented yet.
- `GetMaintenanceRequests` is approved as the tenth query but is not implemented yet.
- Stable error prefixes are not implemented yet.
- Chaincode entry point, packaging, lifecycle deployment, live integration, Gateway backend and REST authentication are not implemented yet.

Unit tests with local mocks do not establish real Fabric identity authorization, endorsement, MVCC behavior, peer query limits, history database configuration or Gateway connectivity. These must be integration-tested on the existing two-organization network.

## 13. Approval status and remaining operational checks

Both project members have approved the API and business-rule decisions in this document. Specifically, the four-argument `UpdateEngineStatus` signature and enum-inference rules, caller-supplied request and record IDs, transaction-generated transfer ID, optional evidence hashes, custodian-based operational status permissions, completion only from `IN_PROGRESS`, stable error prefixes, REST envelopes/status mapping, JWT/bcrypt authentication, per-account non-admin Fabric identity mapping, deferred pagination, Fabric-generated `recordedAt`, and the tenth `GetMaintenanceRequests` query are approved.

The following are **implementation and verification tasks**, not unresolved contract decisions:

1. Implement the four stable chaincode error prefixes consistently in Go and map them to the specified HTTP responses.
2. Verify `core.ledger.history.enableHistoryDatabase=true` on both peers and test `GetEngineHistory` from both organization contexts.
3. Create and configure one non-admin Fabric client identity for each demonstration account; keep private keys local to the backend/blockchain host.
4. Implement the tenth query and its index traversal/sorting.
5. Implement the remaining chaincode methods and test the complete transition matrix.
6. Integrate Gateway in Node, ensuring JWT account lookup determines which Fabric identity is selected.
7. Replace placeholder route handlers with Gateway calls and verify commit status before reporting writes as successful.
8. Run the live two-organization integration and demonstration tests.

## 14. References

- [Hyperledger Fabric Gateway Node.js API](https://hyperledger.github.io/fabric-gateway/main/api/node/)
- [Gateway `connect()` API](https://hyperledger.github.io/fabric-gateway/main/api/node/functions/connect.html)
- [Gateway Contract API](https://hyperledger.github.io/fabric-gateway/main/api/node/interfaces/Contract.html)
- [Fabric chaincode shim interfaces](https://github.com/hyperledger/fabric-chaincode-go/blob/main/shim/interfaces.go)

---

**Approval checklist**

- [x] Blockchain developer approved signatures and business rules.
- [x] Application developer approved routes, inputs, envelopes and status codes.
- [x] Both members approved `GetMaintenanceRequests` as the tenth operation.
- [x] Both members approved one distinct non-admin Fabric identity per authenticated demonstration account.
- [ ] Version 1.0 is committed on `dev-blockchain` and shared with the application branch.
