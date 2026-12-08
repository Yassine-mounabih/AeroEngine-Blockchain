const { test } = require("node:test");
const assert = require("node:assert/strict");
const { once } = require("node:events");
const crypto = require("node:crypto");
const express = require("express");
const bcrypt = require("bcryptjs");
const jwt = require("jsonwebtoken");

// Isolated test credentials
const password = "LocalTestPassword123!";
const secret = crypto.randomBytes(48).toString("hex");

process.env.JWT_SECRET = secret;
process.env.ORG1_PASSWORD_HASH = bcrypt.hashSync(password, 4);
process.env.ORG2_PASSWORD_HASH = bcrypt.hashSync(password, 4);

const fabric = require("../src/services/fabric.cjs");

const calls = [];
let nextError = null;

// Mock Fabric Gateway: no real blockchain connection
function fakeFabric(type, user, name, args) {
    calls.push({
        type,
        username: user.username,
        organization: user.organization,
        name,
        args
    });

    if (nextError) {
        const error = nextError;
        nextError = null;
        throw error;
    }

    return { mock: true };
}

fabric.evaluate = async (user, name, ...args) =>
    fakeFabric("evaluate", user, name, args);

fabric.submit = async (user, name, ...args) =>
    fakeFabric("submit", user, name, args);

const authRoutes = require("../src/routes/auth.cjs");
const engineRoutes = require("../src/routes/engines.cjs");
const { authenticate } = require("../src/middleware/auth.cjs");

test("AeroEngine backend API", async t => {
    const app = express();

    app.use(express.json());
    app.use("/auth", authRoutes);

    app.get("/auth/me", authenticate, (req, res) => {
        res.json({ user: req.user });
    });

    app.use("/engines", authenticate, engineRoutes);

    // Random available port to avoid EADDRINUSE
    const server = app.listen(0, "127.0.0.1");
    await once(server, "listening");

    t.after(() => new Promise(resolve => {
        server.close(resolve);
    }));

    const base = `http://127.0.0.1:${server.address().port}`;

    const tokens = {};

    async function request(method, path, body, token) {
        const headers = {
            "Content-Type": "application/json"
        };

        if (token) {
            headers.Authorization = `Bearer ${token}`;
        }

        const response = await fetch(base + path, {
            method,
            headers,
            body: body === undefined
                ? undefined
                : JSON.stringify(body)
        });

        return {
            status: response.status,
            body: await response.json()
        };
    }

    // Authentication tests
    for (const [username, organization] of [
        ["airline", "Org1MSP"],
        ["maintenance", "Org2MSP"]
    ]) {
        await t.test(`Login: ${username}`, async () => {
            const result = await request(
                "POST", "/auth/login",
                { username, password }
            );

            assert.equal(result.status, 200);
            assert.equal(
                result.body.user.organization,
                organization
            );

            assert.ok(result.body.token);
            tokens[username] = result.body.token;
        });

        await t.test(`Identity: ${username}`, async () => {
            const result = await request(
                "GET", "/auth/me",
                undefined, tokens[username]
            );

            assert.equal(result.status, 200);
            assert.equal(result.body.user.username, username);
            assert.equal(
                result.body.user.organization,
                organization
            );
        });
    }

    await t.test("Reject incorrect password", async () => {
        const result = await request(
            "POST", "/auth/login",
            { username: "airline", password: "wrong" }
        );

        assert.equal(result.status, 401);
    });

    await t.test("Reject missing JWT", async () => {
        const result = await request("GET", "/engines");
        assert.equal(result.status, 401);
    });

    await t.test("Reject invalid JWT", async () => {
        const result = await request(
            "GET", "/engines", undefined, "invalid-token"
        );

        assert.equal(result.status, 401);
    });

    await t.test("Reject expired JWT", async () => {
        const expired = jwt.sign({}, secret, {
            algorithm: "HS256",
            subject: "airline",
            issuer: "aeroengine-backend",
            audience: "aeroengine-client",
            expiresIn: -1
        });

        const result = await request(
            "GET", "/engines", undefined, expired
        );

        assert.equal(result.status, 401);
    });

    // Synthetic business inputs
    const engineId = "ENGINE-TEST";

    const registration = {
        engineId,
        manufacturer: "CFM International",
        model: "LEAP-1A",
        serialNumber: "SN-TEST",
        manufactureDate: "2024-05-15",
        totalFlightMinutes: 12000,
        totalFlightCycles: 4500,
        operationalStatus: "SERVICEABLE"
    };

    const maintenanceRequest = {
        requestId: "REQ-TEST",
        reason: "Scheduled inspection",
        workScope: ["Inspect oil system"],
        priority: "NORMAL",
        supportingEvidenceHashes: []
    };

    const maintenanceRecord = {
        recordId: "REC-TEST",
        requestId: "REQ-TEST",
        technicianReference: "TECH-042",
        workOrderReference: "WO-TEST",
        maintenanceType: "INSPECTION",
        findings: "Filter contamination",
        actionsPerformed: "Filter replaced",
        partsReplaced: [],
        flightMinutesAtMaintenance: 12000,
        flightCyclesAtMaintenance: 4500,
        outcome: "SERVICEABLE",
        workCompletedAt: "2026-11-27T10:30:00Z",
        evidenceHashes: [],
        regulatoryReferences: []
    };

    async function success(
        username, method, path, body,
        status, type, name, args
    ) {
        const before = calls.length;

        const result = await request(
            method, path, body, tokens[username]
        );

        assert.equal(result.status, status);
        assert.deepEqual(result.body, {
            data: { mock: true }
        });

        assert.equal(calls.length, before + 1);

        assert.deepEqual(calls.at(-1), {
            type,
            username,
            organization: username === "airline"
                ? "Org1MSP"
                : "Org2MSP",
            name,
            args
        });
    }

    // Five read operations, tested for both organizations
    const queries = [
        ["/engines", "GetAllEngines", []],
        [`/engines/${engineId}`, "ReadEngine", [engineId]],
        [`/engines/${engineId}/history`,
            "GetEngineHistory", [engineId]],
        [`/engines/${engineId}/maintenance`,
            "GetMaintenanceHistory", [engineId]],
        [`/engines/${engineId}/maintenance/requests`,
            "GetMaintenanceRequests", [engineId]]
    ];

    for (const username of ["airline", "maintenance"]) {
        for (const [path, name, args] of queries) {
            await t.test(`${username}: ${name}`, async () => {
                await success(
                    username, "GET", path, undefined,
                    200, "evaluate", name, args
                );
            });
        }
    }

    // Five write operations
    const writes = [
        [
            "airline", "POST", "/engines",
            registration, 201, "RegisterEngine",
            [JSON.stringify(registration)]
        ],
        [
            "airline", "POST",
            `/engines/${engineId}/maintenance/request`,
            maintenanceRequest, 201, "RequestMaintenance",
            [JSON.stringify({ ...maintenanceRequest, engineId })]
        ],
        [
            "maintenance", "POST",
            `/engines/${engineId}/maintenance`,
            maintenanceRecord, 201, "RecordMaintenance",
            [JSON.stringify({ ...maintenanceRecord, engineId })]
        ],
        [
            "maintenance", "PATCH",
            `/engines/${engineId}/status`,
            { newStatus: "IN_PROGRESS", reason: "Work started" },
            200, "UpdateEngineStatus",
            [engineId, "IN_PROGRESS", "Work started", ""]
        ],
        [
            "airline", "POST",
            `/engines/${engineId}/transfer`,
            { targetMsp: "Org2MSP", referenceId: "REQ-TEST" },
            201, "TransferEngine",
            [engineId, "Org2MSP", "REQ-TEST"]
        ],
        [
            "maintenance", "POST",
            `/engines/${engineId}/transfer`,
            { targetMsp: "Org1MSP", referenceId: "REC-TEST" },
            201, "TransferEngine",
            [engineId, "Org1MSP", "REC-TEST"]
        ],
        [
            "airline", "PATCH",
            `/engines/${engineId}/status`,
            { newStatus: "RETIRED", reason: "End of service" },
            200, "UpdateEngineStatus",
            [engineId, "RETIRED", "End of service", ""]
        ]
    ];

    for (const [
        username, method, path, body, status, name, args
    ] of writes) {
        await t.test(`${username}: ${name}`, async () => {
            await success(
                username, method, path, body,
                status, "submit", name, args
            );
        });
    }

    // Validation and permission tests
    const rejected = [
        ["Org2 cannot register engines",
            "maintenance", "POST", "/engines",
            registration, 403],

        ["Org2 cannot request maintenance",
            "maintenance", "POST",
            `/engines/${engineId}/maintenance/request`,
            maintenanceRequest, 403],

        ["Org1 cannot record maintenance",
            "airline", "POST",
            `/engines/${engineId}/maintenance`,
            maintenanceRecord, 403],

        ["Org1 cannot start maintenance",
            "airline", "PATCH",
            `/engines/${engineId}/status`,
            { newStatus: "IN_PROGRESS", reason: "Test" }, 403],

        ["Org2 cannot retire engines",
            "maintenance", "PATCH",
            `/engines/${engineId}/status`,
            { newStatus: "RETIRED", reason: "Test" }, 403],

        ["Org1 cannot transfer to itself",
            "airline", "POST",
            `/engines/${engineId}/transfer`,
            { targetMsp: "Org1MSP", referenceId: "REQ-TEST" }, 403],

        ["Reject empty registration",
            "airline", "POST", "/engines", {}, 400],

        ["Reject missing flight minutes",
            "airline", "POST", "/engines",
            { ...registration, totalFlightMinutes: undefined }, 400],

        ["Reject null flight minutes",
            "airline", "POST", "/engines",
            { ...registration, totalFlightMinutes: null }, 400],

        ["Reject negative flight cycles",
            "airline", "POST", "/engines",
            { ...registration, totalFlightCycles: -1 }, 400],

        ["Reject invalid engine ID",
            "airline", "GET", "/engines/INVALID!ID",
            undefined, 400],

        ["Reject conflicting engine IDs",
            "airline", "POST",
            `/engines/${engineId}/maintenance/request`,
            { ...maintenanceRequest, engineId: "OTHER-ENGINE" }, 400],

        ["Reject unknown input fields",
            "airline", "POST", "/engines",
            { ...registration, custodianMsp: "Org2MSP" }, 400],

        ["Reject invalid evidence hash",
            "maintenance", "PATCH",
            `/engines/${engineId}/status`,
            {
                newStatus: "IN_PROGRESS",
                reason: "Test",
                evidenceHash: "invalid"
            }, 400],

        ["Reject direct SERVICEABLE update",
            "maintenance", "PATCH",
            `/engines/${engineId}/status`,
            { newStatus: "SERVICEABLE", reason: "Test" }, 400]
    ];

    for (const [
        name, username, method, path, body, status
    ] of rejected) {
        await t.test(name, async () => {
            const before = calls.length;

            const result = await request(
                method, path, body, tokens[username]
            );

            assert.equal(result.status, status);

            assert.equal(
                result.body.error.code,
                status === 403
                    ? "FORBIDDEN"
                    : "VALIDATION_ERROR"
            );

            // Rejected requests must never reach Fabric
            assert.equal(calls.length, before);
        });
    }

    // Fabric error mapping tests
    const errors = [
        ["VALIDATION_ERROR: Invalid input", 400, "VALIDATION_ERROR"],
        ["FORBIDDEN: Access denied", 403, "FORBIDDEN"],
        ["NOT_FOUND: Engine not found", 404, "NOT_FOUND"],
        ["CONFLICT: Engine already exists", 409, "CONFLICT"]
    ];

    for (const [message, status, code] of errors) {
        await t.test(`Map Fabric error: ${code}`, async () => {
            nextError = new Error(message);

            const result = await request(
                "GET", `/engines/${engineId}`,
                undefined, tokens.airline
            );

            assert.equal(result.status, status);
            assert.equal(result.body.error.code, code);
        });
    }

    await t.test("Handle missing Fabric configuration", async () => {
        nextError = Object.assign(
            new Error("Missing Fabric configuration"),
            { code: "FABRIC_NOT_CONFIGURED" }
        );

        const result = await request(
            "GET", "/engines", undefined, tokens.airline
        );

        assert.equal(result.status, 502);
        assert.equal(
            result.body.error.code,
            "FABRIC_UNAVAILABLE"
        );
    });

    await t.test("Hide unexpected internal errors", async () => {
        nextError = new Error("Sensitive internal information");

        const result = await request(
            "GET", "/engines", undefined, tokens.airline
        );

        assert.equal(result.status, 500);
        assert.equal(result.body.error.code, "INTERNAL_ERROR");

        assert.ok(
            !JSON.stringify(result.body)
                .includes("Sensitive internal information")
        );
    });

    // Structured authentication errors

    await t.test("Structured error: missing JWT", async () => {
        const result = await request("GET", "/engines");

        assert.equal(result.status, 401);
        assert.equal(
            result.body.error.code,
            "UNAUTHENTICATED"
        );
    });

    await t.test("Structured error: invalid JWT", async () => {
        const result = await request(
            "GET", "/engines", undefined, "invalid-token"
        );

        assert.equal(result.status, 401);
        assert.equal(
            result.body.error.code,
            "UNAUTHENTICATED"
        );
    });

    await t.test("Structured error: invalid login body", async () => {
        const result = await request(
            "POST", "/auth/login", {}
        );

        assert.equal(result.status, 400);
        assert.equal(
            result.body.error.code,
            "VALIDATION_ERROR"
        );
    });

    await t.test("Structured error: wrong password", async () => {
        const result = await request(
            "POST", "/auth/login",
            { username: "airline", password: "wrong" }
        );

        assert.equal(result.status, 401);
        assert.equal(
            result.body.error.code,
            "UNAUTHENTICATED"
        );
    });

    await t.test("Structured error: unknown account", async () => {
        const result = await request(
            "POST", "/auth/login",
            { username: "unknown-user", password }
        );

        assert.equal(result.status, 401);
        assert.equal(
            result.body.error.code,
            "UNAUTHENTICATED"
        );
    });


    // Advanced business validation tests

    const advanced = [
        ["Invalid calendar date",
            "airline", "POST", "/engines",
            { ...registration, manufactureDate: "2024-02-30" }],

        ["Future manufacture date",
            "airline", "POST", "/engines",
            { ...registration, manufactureDate: "9999-01-01" }],

        ["Missing unserviceable reason",
            "airline", "POST", "/engines",
            { ...registration, operationalStatus: "UNSERVICEABLE" }],

        ["Incomplete aircraft assignment",
            "airline", "POST", "/engines",
            { ...registration, aircraftMsn: "MSN123" }],

        ["Invalid registration evidence hash",
            "airline", "POST", "/engines",
            { ...registration, statusEvidenceHash: "invalid" }],

        ["Excessive manufacturer length",
            "airline", "POST", "/engines",
            { ...registration, manufacturer: "A".repeat(129) }],

        ["Invalid optional location type",
            "airline", "POST", "/engines",
            { ...registration, location: 123 }],

        ["Invalid supporting evidence",
            "airline", "POST",
            `/engines/${engineId}/maintenance/request`,
            {
                ...maintenanceRequest,
                supportingEvidenceHashes: ["invalid"]
            }],

        ["Empty work scope",
            "airline", "POST",
            `/engines/${engineId}/maintenance/request`,
            { ...maintenanceRequest, workScope: [] }],

        ["Invalid replaced parts array",
            "maintenance", "POST",
            `/engines/${engineId}/maintenance`,
            { ...maintenanceRecord, partsReplaced: "invalid" }],

        ["Missing part number",
            "maintenance", "POST",
            `/engines/${engineId}/maintenance`,
            {
                ...maintenanceRecord,
                partsReplaced: [{ installedSerialNumber: "NEW-1" }]
            }],

        ["Unknown replaced part field",
            "maintenance", "POST",
            `/engines/${engineId}/maintenance`,
            {
                ...maintenanceRecord,
                partsReplaced: [{ partNumber: "PART-1", unknown: true }]
            }],

        ["Invalid completion timestamp",
            "maintenance", "POST",
            `/engines/${engineId}/maintenance`,
            { ...maintenanceRecord, workCompletedAt: "invalid" }],

        ["Future completion timestamp",
            "maintenance", "POST",
            `/engines/${engineId}/maintenance`,
            {
                ...maintenanceRecord,
                workCompletedAt: "9999-01-01T00:00:00Z"
            }],

        ["Invalid regulatory references",
            "maintenance", "POST",
            `/engines/${engineId}/maintenance`,
            { ...maintenanceRecord, regulatoryReferences: [123] }]
    ];

    for (const [
        name, username, method, path, body
    ] of advanced) {
        await t.test(name, async () => {
            const before = calls.length;

            const result = await request(
                method, path, body, tokens[username]
            );

            assert.equal(result.status, 400);
            assert.equal(
                result.body.error.code,
                "VALIDATION_ERROR"
            );

            assert.equal(calls.length, before);
        });
    }

    await t.test("Accept explicit zero flight counters", async () => {
        const input = {
            ...registration,
            totalFlightMinutes: 0,
            totalFlightCycles: 0
        };

        await success(
            "airline", "POST", "/engines",
            input, 201, "submit", "RegisterEngine",
            [JSON.stringify(input)]
        );
    });

});
