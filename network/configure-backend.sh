#!/usr/bin/env bash

set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
FABRIC_DIR="${FABRIC_SAMPLES_DIR:-$HOME/fabric/fabric-samples}"

if [[ -e "$PROJECT_DIR/backend/.env" ]]; then
    echo "Backend .env already exists."
    echo "Aborting to protect existing credentials."
    exit 1
fi

if ! git -C "$PROJECT_DIR" check-ignore -q backend/.env; then
    echo "ERROR: backend/.env is not excluded by Git."
    exit 1
fi

python3 - "$PROJECT_DIR" "$FABRIC_DIR" <<'PY'
import sys
import os
import secrets
import getpass
import subprocess
from pathlib import Path

project = Path(sys.argv[1])
fabric = Path(sys.argv[2]).resolve()
backend = project / "backend"
env_file = backend / ".env"

organizations = (
    fabric / "test-network" / "organizations"
    / "peerOrganizations"
)

def single_file(directory):
    files = [
        p for p in directory.iterdir()
        if p.is_file()
    ] if directory.is_dir() else []

    if len(files) != 1:
        raise SystemExit(
            f"Expected exactly one identity file in {directory}"
        )

    return files[0].resolve()

def identity(org, prefix, port):
    domain = f"{org}.example.com"
    base = organizations / domain
    peer = f"peer0.{domain}"

    msp = base / "users" / f"User1@{domain}" / "msp"

    tls = base / "peers" / peer / "tls" / "ca.crt"

    if not tls.is_file():
        raise SystemExit(f"Missing TLS certificate: {tls}")

    return {
        f"{prefix}_PEER_ENDPOINT": f"localhost:{port}",
        f"{prefix}_PEER_HOST_ALIAS": peer,
        f"{prefix}_TLS_CERT_PATH": str(tls.resolve()),
        f"{prefix}_CLIENT_CERT_PATH": str(
            single_file(msp / "signcerts")
        ),
        f"{prefix}_PRIVATE_KEY_PATH": str(
            single_file(msp / "keystore")
        )
    }

org1 = identity("org1", "ORG1", 7051)
org2 = identity("org2", "ORG2", 9051)

subprocess.run(
    ["node", "-e", "require('bcryptjs')"],
    cwd=backend,
    check=True
)

def password_hash(username):
    password = getpass.getpass(
        f"Choose password for {username}: "
    )
    confirmation = getpass.getpass(
        f"Confirm password for {username}: "
    )

    if password != confirmation:
        raise SystemExit("Passwords do not match.")

    if len(password) < 12 or len(password.encode()) > 72:
        raise SystemExit(
            "Use at least 12 characters and at most 72 bytes."
        )

    result = subprocess.run(
        [
            "node", "-e",
            "const b=require('bcryptjs');"
            "const p=require('fs').readFileSync(0,'utf8');"
            "process.stdout.write(b.hashSync(p,12));"
        ],
        input=password,
        text=True,
        capture_output=True,
        cwd=backend,
        check=True
    )

    return result.stdout.strip()

values = {
    "PORT": "3000",
    "HOST": "127.0.0.1",
    "CHANNEL_NAME": "mychannel",
    "CHAINCODE_NAME": "aeroengine",
    "JWT_SECRET": secrets.token_hex(48),
    "ORG1_PASSWORD_HASH": password_hash("airline"),
    "ORG2_PASSWORD_HASH": password_hash("maintenance"),
    **org1,
    **org2
}

for value in values.values():
    if any(c in value for c in ['"', '\\', '\n', '\r']):
        raise SystemExit("Unsupported character in configuration.")

fd = os.open(
    env_file,
    os.O_WRONLY | os.O_CREAT | os.O_EXCL,
    0o600
)

with os.fdopen(fd, "w") as output:
    for key, value in values.items():
        output.write(f'{key}="{value}"\n')

print("Backend configuration created successfully.")
print("Accounts: airline and maintenance")
print("Credentials and identity material must remain private.")
PY
