# AeroEngine — Integration and test results

Date: 8 December 2026.

Integrated application revision: `92de0a7` on main. Fabric error normalization fix: `87c3eb6`. Blockchain development revision: `08fca6d`.

## Automated and integration checks

| Check | Result |
|---|---|
| Backend API and regression tests (`npm test`) | 75 passed, 0 failed |
| Go chaincode tests (`go test -count=1 ./...`) | Both packages passed |
| Python frontend syntax compilation | Passed |
| Live API checks including shared history | 11 passed, 0 failed |
| Fresh deployment script syntax | Passed |
| Backend configuration script Bash and embedded Python syntax | Passed |

The backend automated tests cover API behavior, authentication, authorization, validation and error mapping with test fixtures; the live integration separately exercised the running Fabric network. A fresh deployment and cross-organization smoke test using the new setup scripts passed on 8 December 2026.

## End-to-end scenario

Engine: `ENGINE-E2E-001`, serial `SN-E2E-001`, CFM International LEAP-1A.

Maintenance request: `REQ-E2E-001`. Maintenance record: `REC-E2E-001`.

The scenario used simulated oil filter contamination and corrective maintenance. All nine engine-state revisions were visible in the engine history.

| Step | Organization performing the operation | Operational status | Maintenance status | Custodian |
|---|---|---|---|---|
| Register engine | Org1MSP | SERVICEABLE | NONE | Org1MSP |
| Report contamination | Org1MSP | UNSERVICEABLE | NONE | Org1MSP |
| Create maintenance request | Org1MSP | UNSERVICEABLE | REQUESTED | Org1MSP |
| Transfer to maintenance | Org1MSP | UNSERVICEABLE | AWAITING_MAINTENANCE_START | Org2MSP |
| Start maintenance | Org2MSP | UNSERVICEABLE | IN_PROGRESS | Org2MSP |
| Wait for replacement parts | Org2MSP | UNSERVICEABLE | AWAITING_PARTS | Org2MSP |
| Resume maintenance | Org2MSP | UNSERVICEABLE | IN_PROGRESS | Org2MSP |
| Record corrective maintenance | Org2MSP | SERVICEABLE | COMPLETED | Org2MSP |
| Return custody to airline | Org2MSP | SERVICEABLE | COMPLETED | Org1MSP |

Recorded intervention: technician reference `TECH-042`, work order `WO-E2E-001`, replacement part `FILTER-001`, removed serial `OLD-001`, installed serial `NEW-001`. Outcome: SERVICEABLE. Completion timestamp: 2026-12-08T14:59:00Z.

The final return custody transaction was recorded at 2026-12-08T15:02:21.422Z (transaction ID `fb2178bec4133151e427e7d2c7d7d8c513fb7296f1c0ef670e30d731a041ff19`).

## Final verified ledger state

| Item | Expected and observed |
|---|---|
| Engine operational status | SERVICEABLE |
| Maintenance status | COMPLETED |
| Current custodian | Org1MSP |
| Engine history | 9 entries, visible to both organizations |
| Maintenance history | 1 record |
| Maintenance requests | 1 completed request |

## Negative scenarios

| Scenario | Observed result |
|---|---|
| Invalid login credentials | Login rejected |
| Duplicate registration | CONFLICT: engine already exists |
| Search nonexistent engine | NOT_FOUND: engine does not exist |
| Repeated return custody transfer | CONFLICT: Org2MSP is not the current custodian |

Initially, some Fabric Gateway business errors were incorrectly surfaced as INTERNAL_ERROR. The backend error parser was corrected to support the actual Fabric Gateway message format, and seven regression tests were added. The three affected UI scenarios were retested successfully.

## Live API verification

| Check | Result |
|---|---|
| Missing JWT | 401 UNAUTHENTICATED |
| Invalid JWT | 401 UNAUTHENTICATED |
| Airline reads engine | 200 |
| Maintenance reads engine | 200 |
| Airline searches nonexistent engine | 404 NOT_FOUND |
| Maintenance searches nonexistent engine | 404 NOT_FOUND |
| Maintenance attempts engine registration | 403 FORBIDDEN |
| Maintenance attempts maintenance request creation | 403 FORBIDDEN |
| Airline attempts maintenance record creation | 403 FORBIDDEN |
| Airline engine history | 9 entries |
| Maintenance engine history | 9 entries |

Final result: **11 passed, 0 failed.** Rejected operations did not change the nine-entry engine history.

Screenshots collected during the demonstration show the successful transaction workflow, the shared engine and maintenance histories, role-specific navigation, completed requests, and corrected error messages. They are supporting evidence to include in the design/report deliverable.

## Fresh deployment validation

On 8 December 2026, a second independent deployment was successfully performed. ENGINE-FRESH-001 was registered by Org1MSP and retrieved by Org2MSP. Network setup, backend configuration, frontend startup and cross-organization access all passed.
