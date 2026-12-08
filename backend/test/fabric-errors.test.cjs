const test = require("node:test");
const assert = require("node:assert/strict");
const { normalizeError } = require("../src/utils/errors.cjs");

const cases = [
    ["NOT_FOUND", "engine ENGINE-NOT-FOUND-999 does not exist"],
    ["CONFLICT", "engine ENGINE-E2E-001 already exists"],
    ["CONFLICT", "organization Org2MSP is not the current custodian"],
    ["FORBIDDEN", "operation not authorized"],
    ["VALIDATION_ERROR", "invalid engine status"]
];

for (const [code, message] of cases) {
    test(`Real Fabric Gateway error: ${code} - ${message}`, () => {
        const error = {
            name: "GatewayError",
            code: 2,
            message: `2 UNKNOWN: chaincode response 500, ${code}: ${message}`,
            details: [
                {
                    address: "peer0.org1.example.com:7051",
                    message: `chaincode response 500, ${code}: ${message}`,
                    mspId: "Org1MSP"
                }
            ]
        };

        const result = normalizeError(error);

        assert.equal(result.code, code);
        assert.equal(result.message, message);
    });
}

test("Fabric Gateway error without details", () => {
    const result = normalizeError({
        name: "GatewayError",
        code: 2,
        message: "2 UNKNOWN: evaluate call to endorser returned error: chaincode response 500, NOT_FOUND: engine ENGINE-NOT-FOUND-999 does not exist"
    });

    assert.equal(result.code, "NOT_FOUND");
    assert.equal(result.message, "engine ENGINE-NOT-FOUND-999 does not exist");
});

test("Unexpected Fabric errors remain hidden", () => {
    const result = normalizeError({
        name: "GatewayError",
        code: 2,
        message: "chaincode response 500, unexpected internal failure"
    });

    assert.equal(result.code, "INTERNAL_ERROR");
    assert.equal(result.message, "An unexpected internal error occurred");
});
