# Local Fabric network and deployment

## Prerequisites

The integration demonstration was verified on Windows with WSL2, Ubuntu and Docker. The following versions were observed on the integration host on 8 December 2026:

| Component | Verified version |
|---|---|
| Fabric peer CLI | 2.5.16 |
| Fabric Samples revision | `5789681b4f4d24e58fa40f19a69f5496892374b6` |
| Docker Engine | 29.9.3 |
| Docker Compose | 5.7.1 |
| Go | 1.27.4 |
| Node.js | 24.23.0 |
| Python | 3.12.3 |

Install Git, Docker with Compose, Go (compatible with the chaincode's go.mod), Node.js, Python 3 with venv support, and Fabric binaries, Docker images and samples. Follow the official [Fabric 2.5 installation guide](https://hyperledger-fabric.readthedocs.io/en/release-2.5/install.html). Use Fabric 2.5.16 and the specified samples revision for reproducibility. The project expects the samples at `~/fabric/fabric-samples` unless `FABRIC_SAMPLES_DIR` is exported with another absolute path.

## Network configuration

| Setting | Value |
|---|---|
| Channel | mychannel |
| Chaincode | aeroengine |
| Language | Go |
| Chaincode version | 1.1 |
| Fresh deployment sequence | 1 |
| Existing integration deployment sequence | 2 |
| Endorsement policy | `AND('Org1MSP.peer','Org2MSP.peer')` |
| Org1 peer | peer0.org1.example.com, localhost:7051 |
| Org2 peer | peer0.org2.example.com, localhost:9051 |
| Orderer | orderer.example.com, localhost:7050 |
| State database for fresh setup | LevelDB |
| Backend | localhost:3000 |
| Streamlit | localhost:8502 |

## Fresh demonstration deployment

**Only for a clean environment. Do not run on the existing integration network or delete its ledger, identities, volumes or containers. Do not remove unrelated Docker resources.**

From the root of the project, with Docker running and Fabric Samples already installed:

```bash
bash network/setup-network.sh --fresh
```

The script checks prerequisites, creates the two-organization test network and channel, and deploys the custom chaincode with endorsement from both organizations. The version and sequence are for a fresh deployment only.

The scripts are newly added for reproducibility. Their syntax and fresh deployment were successfully validated on a second laptop on 8 December 2026. The existing integration network and application workflow were verified separately.

## Backend configuration

Install dependencies, then generate local credentials and identity paths from the fresh test network:

```bash
cd backend
npm ci
cd ..
bash network/configure-backend.sh
```

The configuration script requires the local non-admin User1 identities for both organizations. It generates a private JWT secret, prompts for account passwords, hashes passwords with bcrypt and creates an ignored local `backend/.env`. It refuses to overwrite an existing configuration. Keep passwords, JWT secrets, private keys, certificates and generated MSP materials out of version control. The tracked `backend/.env.example` documents configuration keys without credentials.

Start the backend:

```bash
cd backend
npm start
```

In another terminal, check the API:

```bash
curl http://127.0.0.1:3000/api/health
```

Start the frontend following the [main README](../README.md).

## Existing integration network

No network reset, redeployment or new credentials are required if an already configured integration network is running. Restart only the application process when necessary. Consult engine history from both organizations to verify preserved ledger data.
