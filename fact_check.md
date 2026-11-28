# AeroEngine-Blockchain — Fact Check & Project Handoff

Last updated: 2026-11-27  
Purpose: preserve verified project facts, current implementation state, decisions, and next steps when continuing in another ChatGPT chat.

## 1. Project overview

**Project:** Aircraft Engine Maintenance and Traceability Using Blockchain  
**Repository:** `Yassine-mounabih/AeroEngine-Blockchain` (private)  
**Goal:** build an original distributed application using Hyperledger Fabric to track aircraft engines, maintenance requests, maintenance interventions, and custody transfers.

This must go beyond the Fabric `asset-transfer` sample. The final project must include custom chaincode, a client application that actually invokes it, and a demonstration showing shared ledger state from both organization contexts.

## 2. Verified environment and Fabric network

- Host: Windows + WSL2 + Ubuntu 24.04 + Docker Desktop.
- Fabric version: **2.5.16**.
- Fabric samples: `~/fabric/fabric-samples`.
- Project clone: `~/AeroEngine-Blockchain`.
- Fabric test network was started from `~/fabric/fabric-samples/test-network` using:
  ```bash
  ./network.sh up createChannel
  ```
- Channel: `mychannel`.
- Orderer: `orderer.example.com`, localhost port `7050`.
- Org1 peer: `peer0.org1.example.com`, Org1MSP, localhost port `7051`.
- Org2 peer: `peer0.org2.example.com`, Org2MSP, localhost port `9051`.
- The shared channel is a Raft-based channel with both organizations.
- Fabric CLI environment in WSL:
  ```bash
  export PATH="$HOME/fabric/fabric-samples/bin:$PATH"
  export FABRIC_CFG_PATH="$HOME/fabric/fabric-samples/config"
  ```
- From the test-network directory:
  ```bash
  source scripts/envVar.sh
  setGlobals 1   # Org1
  setGlobals 2   # Org2
  ```

**Do not tear down or recreate the existing Fabric network.** Do not remove unrelated Docker containers or data. Other containers previously observed (`nostalgic_hamilton`, `manticlone-app-1`, `manticlone-db-1`) are unrelated and must be left untouched.

## 3. Basic Fabric exercise already completed

The sample Go chaincode `asset-transfer-basic` was deployed to `mychannel` under chaincode name `basic`.

- Chaincode version: `1.0`, sequence `1`.
- Both Org1 and Org2 installed and approved the definition.
- Committed endorsement policy:
  ```text
  AND('Org1MSP.peer','Org2MSP.peer')
  ```
- `InitLedger` was invoked.
- `asset1` was queried successfully from both Org1 and Org2.
- `asset6` was transferred from Michel to Christopher.
- The invocation was valid, and Org2 subsequently queried the updated owner.
- This verified that both organizations see the same channel ledger state.

This was only a Fabric proof-of-concept. It is **not** the final application and does not satisfy the custom-business-logic requirement by itself. Keep `basic` deployed; it can coexist with the custom chaincode.

## 4. Professor's project requirements

The professor's requirements PDF is stored in the ChatGPT Library at:

`/AeroEngine-Blockchain/Projet_applicatif.pdf`

Key minimum requirements extracted from pages 9–10:

1. Working Fabric network with at least two organizations, a channel, and peers.
2. A tailored data model and project-specific business rules implemented in custom chaincode.
3. Several relevant business operations, including create, consult, update, or transfer.
4. A client application (web, mobile, desktop, or API plus demo client) that genuinely interacts with the chaincode and ledger.
5. Demonstration of at least one transaction, its result, and consultation from two organization contexts.

Expected deliverables include source code, network/configuration, chaincode, client application, dependencies/scripts, a design document, test scenarios (including cross-organization checks), and a 10-minute demo.

## 5. Shared repository and branches

Private repository: `Yassine-mounabih/AeroEngine-Blockchain`

- `main`: stable integrated branch.
- `dev-blockchain`: user's branch, Fabric/network/Go chaincode.
- `dev-application`: teammate's branch, Node.js backend and Streamlit frontend.

User's GitHub account: `KhalilAbboud`. GitHub CLI authentication and `gh auth setup-git` were configured in WSL. User has WRITE permission.

At last known remote inspection:
- `dev-blockchain`: `05e8f446387c4331d452eafb7c934790c633684f`
- `dev-application`: `26ee9ebcbac521354dada7b12d11dc90457b0397`
- `main`: `05e8f446387c4331d452eafb7c934790c633684f`

A recent `git pull --ff-only origin dev-blockchain` failed due to a transient WSL DNS failure (`Could not resolve host: github.com`). Do not assume this is an authentication problem. Retry only when network/DNS is working and needed. Avoid destructive Git commands. The user prefers to run commands locally and share output; do not push or commit on their behalf unless explicitly asked.

## 6. Fixed project naming and application configuration

Keep these names consistent across chaincode, backend, frontend, docs, and deployment:

| Setting | Value |
|---|---|
| Project | `AeroEngine-Blockchain` |
| Channel | `mychannel` |
| Custom chaincode | `aeroengine` |
| Org1 MSP | `Org1MSP` |
| Org2 MSP | `Org2MSP` |
| Org1 role | Airline company |
| Org2 role | Maintenance company |
| Backend | Node.js / JavaScript, port `3000` |
| Frontend | Python / Streamlit, port `8502` |
| Chaincode | Go |

REST API agreed with teammate:

| HTTP route | Chaincode operation |
|---|---|
| `POST /engines` | `RegisterEngine` |
| `GET /engines` | `GetAllEngines` |
| `GET /engines/:id` | `ReadEngine` |
| `POST /engines/:id/maintenance/request` | `RequestMaintenance` |
| `POST /engines/:id/maintenance` | `RecordMaintenance` |
| `PATCH /engines/:id/status` | `UpdateEngineStatus` |
| `POST /engines/:id/transfer` | `TransferEngine` |
| `GET /engines/:id/history` | `GetEngineHistory` |
| `GET /engines/:id/maintenance` | `GetMaintenanceHistory` |
| `GET /engines/:id/maintenance/requests` | `GetMaintenanceRequests` |

The backend will use Hyperledger Fabric Gateway. The frontend will call the backend API; it should not connect directly to Fabric.

## 7. Organization responsibilities and security model

- **Org1MSP (airline):** registers engines, requests maintenance, consults engine and maintenance history, initiates transfer to the maintenance provider when a valid maintenance request exists.
- **Org2MSP (maintenance company):** records maintenance work, updates maintenance-related engine condition/status, consults records, and returns custody to the airline after recording completed maintenance.
- Custody transfer represents physical custody, not legal ownership. The airline remains the operator.
- Initial chaincode endorsement policy for the custom chaincode is intended to be:
  ```text
  AND('Org1MSP.peer','Org2MSP.peer')
  ```
  This means both organizations' peers endorse state-changing transactions. It is separate from chaincode authorization, which checks the submitting client's MSP.
- Chaincode MSP checks currently authorize by organization only. They do not distinguish employees or roles within an organization.
- Do not use peer identity/environment variables to determine the transaction submitter. Use the transaction client's identity via Fabric chaincode client identity (`cid`).
- For the final backend, use separate non-admin client identities for Org1 and Org2. Do not use admin identities as application identities. Fine-grained employee roles can later use Fabric CA certificate attributes.
- Never commit wallets, private keys, certificates containing private material, `.env`, or identity files. Keep private identity material local. Do not expose Docker socket or copy private keys to the teammate.

## 8. Domain model and business rules (design draft; refine before finalizing)

Proposed entities:

- `Engine`
- `MaintenanceRequest`
- `PartReplacement`
- `MaintenanceRecord`
- `CustodyTransferRecord`
- `EngineHistoryEntry`

### Engine fields

```text
DocType, EngineID, Manufacturer, Model, SerialNumber,
AircraftMSN, AircraftRegistration, ManufactureDate,
TotalFlightMinutes, TotalFlightCycles,
OperatorMSP, CustodianMSP,
OperationalStatus, MaintenanceStatus,
ActiveMaintenanceRequestID, LastMaintenanceRequestID,
LastMaintenanceRecordID, Location, StatusReason,
CreatedAt, UpdatedAt, CreatedBy, UpdatedBy
```

Operational status is separate from maintenance workflow status:

- Operational: `SERVICEABLE`, `UNSERVICEABLE`, `RETIRED`.
- Maintenance: `NONE`, `REQUESTED`, `AWAITING_MAINTENANCE_START`, `IN_PROGRESS`, `AWAITING_PARTS`, `COMPLETED`.

### MaintenanceRequest

```text
DocType, RequestID, EngineID, RequestedByMSP, RequestedBy, AssignedToMSP,
Reason, WorkScope []string, Priority, SupportingEvidenceHashes []string,
Status, RequestedAt, UpdatedAt, CompletedAt
```

Priority: `NORMAL`, `HIGH`, `AOG`.  
Request status: `REQUESTED`, `IN_PROGRESS`, `COMPLETED`.

### MaintenanceRecord

```text
DocType, RecordID, RequestID, EngineID,
ProviderMSP, TechnicianReference,
WorkOrderReference, MaintenanceType,
Findings, ActionsPerformed,
PartsReplaced []PartReplacement,
FlightMinutesAtMaintenance int64, FlightCyclesAtMaintenance int64,
Outcome (`SERVICEABLE` or `UNSERVICEABLE`),
WorkCompletedAt,
EvidenceHashes []string, RegulatoryReferences []string,
RecordedAt, RecordedBy, TransactionID
```

Maintenance records should be append-only. Corrections should be represented by new records rather than overwriting old records. `WorkCompletedAt` is the submitted claim of when work was completed; `RecordedAt` should come from the Fabric transaction timestamp and does not independently prove when physical work happened.

### CustodyTransferRecord

```text
DocType, TransferID, EngineID, FromMSP, ToMSP,
ReferenceID, TransferredBy, TransferredAt, TransactionID
```

Permitted transfer directions:
- Org1 → Org2 with a valid maintenance request (Org1 submits).
- Org2 → Org1 with a completed maintenance record (Org2 submits).

### History

`EngineHistoryEntry` should capture `TxID`, timestamp, delete flag, and raw value. `GetHistoryForKey` requires peer history database support; verify this setting on both peers before relying on it.

### Important invariants to implement

- Engine IDs and serial numbers must be unique.
- At most one active maintenance request per engine.
- Flight minutes and cycles must never decrease.
- Only permitted organizations can execute each business operation.
- Maintenance and custody state transitions must be validated.
- A maintenance record must reference the correct engine and active request.
- Recording maintenance should complete the request and update engine maintenance status. The record outcome determines operational status (`SERVICEABLE` or `UNSERVICEABLE`).
- After maintenance, custody can be returned to Org1; operational status remains determined by the maintenance outcome.
- Use Fabric transaction timestamps for ledger event times; keep claimed work completion time separate and validate it.
- Store document/photo contents off-chain; store SHA-256 evidence hashes on-chain.
- Define and test a coherent state transition table before implementing all transaction functions.

## 9. Current custom Go chaincode work (verified as of 2026-11-27)

Local working directory:

`~/AeroEngine-Blockchain/chaincode/aeroengine`

Go module: `github.com/Yassine-mounabih/AeroEngine-Blockchain/chaincode/aeroengine`

Go version: `1.25.0`

Direct dependencies:
- `github.com/hyperledger/fabric-chaincode-go/v2 v2.0.0`
- `github.com/hyperledger/fabric-contract-api-go/v2 v2.2.0`

Current source layout:

    chaincode/aeroengine/
      go.mod
      go.sum
      chaincode/
        authorization.go
        contract.go
        models.go
        read_engine.go
        read_engine_test.go
        register_engine.go
        register_engine_test.go
        storage.go
        storage_test.go
        validation.go
        validation_test.go

Implemented locally:

- `SmartContract` structure.
- Domain models and status, priority and outcome constants.
- `RegisterEngineInput` and `RequestMaintenanceInput`.
- MSP authorization helpers using the transaction client's identity.
- Input validation helpers.
- Ledger storage helpers and composite-key handling.
- `RegisterEngine`, including strict JSON decoding, uniqueness checks, input validation, Org1 operator and initial custodian assignment, chaincode-managed creator and timestamps, and ledger indexes.
- `ReadEngine`.
- `GetAllEngines`.

Verification:

From `chaincode/aeroengine`, the latest observed command was `go test -count=1 ./...`.

The observed result was:

`ok github.com/Yassine-mounabih/AeroEngine-Blockchain/chaincode/aeroengine/chaincode`

Tests cover validation, storage, registration and read operations using local mock ledger implementations. They do not replace integration tests against a real Fabric network.

Security checks previously performed:

- No private-key PEM blocks were found in the Go source directory.
- No generated cryptographic identity files were found in the project tree during the previous audit.
- The root `.gitignore` was extended to exclude generated certificates, keystores and MSP material. Review its diff before committing.

Not yet implemented:

- `RequestMaintenance`
- `RecordMaintenance`
- `UpdateEngineStatus`
- `TransferEngine`
- `GetEngineHistory`
- `GetMaintenanceHistory`
- `GetMaintenanceRequests`
- Chaincode `main.go` entry point
- Live Fabric Gateway integration and deployment

The approved `API_CONTRACT.md` is version 1.0 and defines ten operations: five writes and five queries. `GetMaintenanceRequests` is approved as the tenth operation.

Important limitation:

The current unit tests use local mocks. The custom chaincode has not yet been deployed and exercised against the existing two-organization Fabric network. Real client identity authorization, endorsement, commit behavior, history database behavior and cross-organization access remain to be verified.

## 10. Immediate next steps

Proceed incrementally, checking terminal output after each step:

1. Implement `RequestMaintenance` according to API Contract 1.0, including input validation, Org1 authorization, active-request checks, ledger storage and engine-state updates.
2. Add unit tests for successful requests, invalid input, unauthorized callers, duplicate request IDs and active-request conflicts.
3. Implement `GetMaintenanceRequests` as an Org1/Org2 query using the approved composite-key index.
4. Implement `RecordMaintenance`, its input model, validation, append-only storage and tests.
5. Implement `UpdateEngineStatus` and `TransferEngine` according to the approved status-transition and custody rules.
6. Implement `GetMaintenanceHistory` and `GetEngineHistory`. Verify history database support on both peers before relying on `GetHistoryForKey`.
7. Test authorization, invalid transitions, duplicate IDs, active-request constraints, monotonic flight metrics and cross-organization behavior.
8. Add `main.go` to create and start the contract chaincode.
9. Run the complete Go test suite and build the chaincode.
10. Package, install, approve and commit `aeroengine` on `mychannel` with the agreed two-organization endorsement policy. Keep the existing `basic` chaincode untouched.
11. Generate and use proper non-admin Org1 and Org2 client identities for backend Gateway connections.
12. Integrate the Node.js backend (port 3000) with Fabric Gateway and implement the approved REST routes.
13. Integrate the Streamlit frontend (port 8502) with the backend and test actual ledger read/write flows.
14. Demonstrate engine registration, maintenance request, custody transfer, maintenance record, return transfer and queries from both organization contexts.
15. Update README, architecture/design documentation, setup scripts, test evidence and the 10-minute demo plan.
16. Review, commit and push from the local WSL Git checkout. Do not commit secrets or private identity material.

## 11. Collaboration and working style

- Work in small, verifiable steps.
- Give exact commands and specify the working directory.
- Wait for the user to share command output before moving to the next step.
- Prefer short, direct explanations.
- Do not repeat completed setup steps or recreate the Fabric network.
- Do not assume a command succeeded just because it was provided; verify outputs.
- Distinguish verified implementation from design proposals and future work.
- If continuing in a new chat, use this document as the project handoff and first check the current local Git status and files before modifying anything.

## 12. Development progress — Registration and read milestone (2026-11-27)

Completed locally on `dev-blockchain`:

- Added `RegisterEngineInput` and `RequestMaintenanceInput` to `models.go`.
- Added the `SmartContract` structure in `contract.go`.
- Implemented `RegisterEngine` in `register_engine.go`.
- Added strict JSON decoding and rejection of unknown fields.
- Added engine ID and serial number uniqueness checks.
- Added registration validation, including manufacture date, aircraft identification, flight metrics and operational status.
- Chaincode assigns `OperatorMSP` and `CustodianMSP` to Org1MSP during registration.
- Creator identity and timestamps are assigned by chaincode.
- Engine and serial-number indexes are written to the ledger.
- Implemented `ReadEngine` and `GetAllEngines` in `read_engine.go`.

Tests cover registration, duplicate identifiers, invalid registration data, system-managed field injection, storage, validation and read operations.

Latest observed test command, run from `chaincode/aeroengine`:

`go test -count=1 ./...`

Latest observed result:

`ok github.com/Yassine-mounabih/AeroEngine-Blockchain/chaincode/aeroengine/chaincode`

Important limitation:

Tests use local mock ledger implementations. The custom chaincode has not yet been deployed or invoked on the actual two-organization Fabric network. Authorization, endorsement, real ledger behavior and cross-organization access still require integration testing.

Current chaincode files:

- `models.go`
- `authorization.go`
- `validation.go`
- `validation_test.go`
- `storage.go`
- `storage_test.go`
- `contract.go`
- `register_engine.go`
- `register_engine_test.go`
- `read_engine.go`
- `read_engine_test.go`

Next:

Implement `RequestMaintenance` according to API Contract 1.0, then implement `GetMaintenanceRequests` and continue with the maintenance and custody workflow.
