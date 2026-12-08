const fs = require("node:fs");
const crypto = require("node:crypto");
const grpc = require("@grpc/grpc-js");

const {
    connect,
    signers,
    hash
} = require("@hyperledger/fabric-gateway");

const connections = new Map();

const identities = Object.freeze({
    airline: {
        mspId: "Org1MSP",
        prefix: "ORG1"
    },
    maintenance: {
        mspId: "Org2MSP",
        prefix: "ORG2"
    }
});

function requiredEnv(name) {
    const value = process.env[name];

    if (!value || !value.trim()) {
        const error = new Error(
            `Missing Fabric configuration: ${name}`
        );

        error.code = "FABRIC_NOT_CONFIGURED";
        throw error;
    }

    return value;
}

function getContract(user) {
    const identityConfig = identities[user?.username];

    if (
        !identityConfig ||
        identityConfig.mspId !== user.organization
    ) {
        const error = new Error(
            "Unauthorized Fabric identity"
        );

        error.code = "FORBIDDEN";
        throw error;
    }

    if (connections.has(user.username)) {
        return connections.get(user.username).contract;
    }

    const { mspId, prefix } = identityConfig;

    const endpoint = requiredEnv(`${prefix}_PEER_ENDPOINT`);
    const hostAlias = requiredEnv(`${prefix}_PEER_HOST_ALIAS`);

    const tlsCert = fs.readFileSync(
        requiredEnv(`${prefix}_TLS_CERT_PATH`)
    );

    const credentials = fs.readFileSync(
        requiredEnv(`${prefix}_CLIENT_CERT_PATH`)
    );

    const privateKey = crypto.createPrivateKey(
        fs.readFileSync(
            requiredEnv(`${prefix}_PRIVATE_KEY_PATH`)
        )
    );

    const channelName = requiredEnv("CHANNEL_NAME");
    const chaincodeName = requiredEnv("CHAINCODE_NAME");

    const certificate = new crypto.X509Certificate(credentials);

    if (!certificate.checkPrivateKey(privateKey)) {
        throw new Error("Fabric certificate and key do not match");
    }

    const tlsCredentials = grpc.credentials.createSsl(tlsCert);

    const client = new grpc.Client(
        endpoint,
        tlsCredentials,
        {
            "grpc.ssl_target_name_override": hostAlias
        }
    );

    let gateway;

    try {
        gateway = connect({
            client,

            identity: {
                mspId,
                credentials
            },

            signer: signers.newPrivateKeySigner(privateKey),
            hash: hash.sha256,

            evaluateOptions: () => ({
                deadline: Date.now() + 10000
            }),

            endorseOptions: () => ({
                deadline: Date.now() + 15000
            }),

            submitOptions: () => ({
                deadline: Date.now() + 10000
            }),

            commitStatusOptions: () => ({
                deadline: Date.now() + 60000
            })
        });

        const network = gateway.getNetwork(channelName);
        const contract = network.getContract(chaincodeName);

        connections.set(user.username, {
            client,
            gateway,
            contract
        });

        return contract;

    } catch (error) {
        gateway?.close();
        client.close();
        throw error;
    }
}

function decodeResult(result) {
    return JSON.parse(
        Buffer.from(result).toString("utf8")
    );
}

async function evaluate(user, functionName, ...args) {
    const contract = getContract(user);

    const result = await contract.evaluateTransaction(
        functionName,
        ...args
    );

    return decodeResult(result);
}

async function submit(user, functionName, ...args) {
    const contract = getContract(user);

    const result = await contract.submitTransaction(
        functionName,
        ...args
    );

    return decodeResult(result);
}

function closeConnections() {
    for (const connection of connections.values()) {
        connection.gateway.close();
        connection.client.close();
    }

    connections.clear();
}

module.exports = {
    evaluate,
    submit,
    closeConnections
};
