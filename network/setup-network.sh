#!/usr/bin/env bash

set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FABRIC_DIR="${FABRIC_SAMPLES_DIR:-$HOME/fabric/fabric-samples}"

FABRIC_VERSION="2.5.16"
SAMPLES_COMMIT="5789681b4f4d24e58fa40f19a69f5496892374b6"

CHANNEL_NAME="mychannel"
CHAINCODE_NAME="aeroengine"
CHAINCODE_VERSION="1.1"
CHAINCODE_SEQUENCE="1"

if [[ "${1:-}" != "--fresh" ]]; then
    echo "This script is intended only for a fresh demonstration network."
    echo "Usage: bash network/setup-network.sh --fresh"
    exit 1
fi

if [[ ! -f "$FABRIC_DIR/test-network/network.sh" ]]; then
    echo "Fabric Samples directory not found: $FABRIC_DIR"
    exit 1
fi

if [[ "$(git -C "$FABRIC_DIR" rev-parse HEAD)" != "$SAMPLES_COMMIT" ]]; then
    echo "Fabric Samples revision differs from the tested version."
    exit 1
fi

if ! git -C "$FABRIC_DIR" diff --quiet HEAD -- test-network; then
    echo "Fabric Test Network configuration has local changes."
    exit 1
fi

docker info >/dev/null

CONTAINERS="$(docker ps -a --format '{{.Names}}')"

if grep -Eq 'peer0\.org[12]\.example\.com|orderer\.example\.com' <<< "$CONTAINERS"; then
    echo "Existing Fabric containers detected."
    echo "Aborting to protect the existing network."
    exit 1
fi

VOLUMES="$(docker volume ls --format '{{.Name}}')"

if grep -Eq 'peer0\.org[12]\.example\.com|orderer\.example\.com' <<< "$VOLUMES"; then
    echo "Existing Fabric volumes detected."
    echo "Aborting to protect existing ledger data."
    exit 1
fi

cd "$FABRIC_DIR/test-network"

if [[ -d organizations/peerOrganizations || -d organizations/ordererOrganizations ]]; then
    echo "Existing Fabric identities detected."
    echo "Aborting to protect existing configuration."
    exit 1
fi

export PATH="$FABRIC_DIR/bin:$PATH"
export FABRIC_CFG_PATH="$FABRIC_DIR/config"

PEER_VERSION="$(peer version)"

if ! grep -Fq "Version: v$FABRIC_VERSION" <<< "$PEER_VERSION"; then
    echo "Unexpected Fabric CLI version."
    exit 1
fi

echo "Creating the AeroEngine Fabric network..."

./network.sh up createChannel \
    -c "$CHANNEL_NAME" \
    -s goleveldb \
    -i "$FABRIC_VERSION"

echo "Deploying the AeroEngine chaincode..."

./network.sh deployCC \
    -c "$CHANNEL_NAME" \
    -ccn "$CHAINCODE_NAME" \
    -ccp "$PROJECT_DIR/chaincode/aeroengine" \
    -ccl go \
    -ccv "$CHAINCODE_VERSION" \
    -ccs "$CHAINCODE_SEQUENCE" \
    -ccep "AND('Org1MSP.peer','Org2MSP.peer')"

echo "AeroEngine network setup completed successfully."
