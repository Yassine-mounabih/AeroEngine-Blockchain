# AeroEngine Blockchain

AeroEngine is an academic distributed application for aircraft engine maintenance and traceability using Hyperledger Fabric. It records engine operational status, maintenance requests, maintenance interventions, part replacements and custody transfers on a shared ledger.

## Organizations

| Organization | MSP | Application account |
|---|---|---|
| Airline Company | Org1MSP | airline |
| Maintenance Company | Org2MSP | maintenance |

## Main features

- Register and consult aircraft engines.
- Manage engine operational and maintenance statuses.
- Create and track maintenance requests.
- Transfer engine custody between organizations without changing legal ownership.
- Record maintenance interventions and replacement parts.
- Consult engine history, maintenance history and blockchain transaction identifiers.
- Display fleet metrics through a Streamlit dashboard.
- Authenticate users and enforce organization-based permissions.
- Validate inputs and return structured API errors.

## Architecture

```mermaid
flowchart TD
    A[Airline user] --> C[Streamlit frontend]
    B[Maintenance user] --> C
    C --> D[Express REST API]
    D --> E[Fabric Gateway]
    E --> F[Org1 peer]
    E --> G[Org2 peer]
    F --> H[Shared channel: mychannel]
    G --> H
    I[Raft orderer] --> H
```

The backend selects the appropriate Fabric identity for each authenticated organization. The custom Go chaincode implements the business rules on the shared channel. The demonstration uses two organizations and one orderer on a local Fabric test network; it is not a multi-host production deployment.

## Repository structure

| Path | Purpose |
|---|---|
| `backend/` | Node.js/Express API, authentication, Fabric Gateway integration and tests |
| `frontend/` | Python/Streamlit application |
| `chaincode/aeroengine/` | Custom Go smart contract and tests |
| `network/` | Network installation and backend configuration instructions and scripts |
| `documentation/` | Test results and project documentation |
| `API_CONTRACT.md` | API and chaincode interface specification |

## Installation and launch

See [network setup instructions](network/README.md) for prerequisites, Fabric setup and local credentials. Do not recreate a network that already contains demonstration data.

Once Fabric is deployed and the backend is configured, run these commands from the repository on Ubuntu/WSL.

Backend (terminal 1):

```bash
cd backend
npm ci
npm start
```

Frontend (terminal 2, starting at repository root):

```bash
cd frontend
python3 -m venv .venv
source .venv/bin/activate
python -m pip install -r requirements.txt
python -m streamlit run app.py --server.address 127.0.0.1 --server.port 8502
```

Open http://127.0.0.1:8502 and sign in with the account credentials configured locally. The backend defaults to http://127.0.0.1:3000.

## Tests

From the repository root:

```bash
(cd backend && npm ci && npm test)
(cd chaincode/aeroengine && go test -count=1 ./...)
python3 -m compileall -q frontend/*.py
```

See [documented test results](documentation/TEST_RESULTS.md).

This project is an academic demonstration with simulated maintenance data. It is not certified aviation maintenance software and does not authorize actual aircraft operations.
