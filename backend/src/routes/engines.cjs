const express = require("express");
const fabric = require("../services/fabric.cjs");
const { sendError } = require("../utils/errors.cjs");

const {
    invalid,
    identifier,
    requiredString,
    optionalHash,
    nonNegativeInteger,
    allowedFields,
    withEngineId,
    requireOrganization
} = require("../utils/validation.cjs");

const {
    validateRegistration,
    validateMaintenanceRequest,
    validateMaintenanceRecord,
    validateStatusUpdate
} = require("../utils/business_validation.cjs");

const router = express.Router();

const ORG1 = "Org1MSP";
const ORG2 = "Org2MSP";

function handle(status, operation) {
    return async (req, res) => {
        try {
            const result = await operation(req);
            return res.status(status).json({ data: result });
        } catch (error) {
            return sendError(res, error);
        }
    };
}

// 1. RegisterEngine
router.post("/", handle(201, async req => {
    requireOrganization(req.user, ORG1);

    const input = req.body;

    allowedFields(input, [
        "engineId",
        "manufacturer",
        "model",
        "serialNumber",
        "aircraftMsn",
        "aircraftRegistration",
        "manufactureDate",
        "totalFlightMinutes",
        "totalFlightCycles",
        "operationalStatus",
        "location",
        "statusReason",
        "statusEvidenceHash"
    ]);

    identifier(input.engineId);
    identifier(input.serialNumber, "serialNumber");

    for (const field of [
        "manufacturer", "model", "manufactureDate"
    ]) {
        requiredString(input[field], field);
    }

    nonNegativeInteger(
        input.totalFlightMinutes, "totalFlightMinutes"
    );

    nonNegativeInteger(
        input.totalFlightCycles, "totalFlightCycles"
    );

    if (!["SERVICEABLE", "UNSERVICEABLE"]
        .includes(input.operationalStatus)) {
        invalid("Invalid initial operational status");
    }

    validateRegistration(input);

    return fabric.submit(
        req.user,
        "RegisterEngine",
        JSON.stringify(input)
    );
}));

// 2. GetAllEngines
router.get("/", handle(200, async req => {
    return fabric.evaluate(req.user, "GetAllEngines");
}));

// 3. ReadEngine
router.get("/:id", handle(200, async req => {
    return fabric.evaluate(
        req.user,
        "ReadEngine",
        identifier(req.params.id)
    );
}));

// 4. RequestMaintenance
router.post("/:id/maintenance/request", handle(201, async req => {
    requireOrganization(req.user, ORG1);

    const input = withEngineId(req.body, req.params.id);

    allowedFields(input, [
        "engineId",
        "requestId",
        "reason",
        "workScope",
        "priority",
        "supportingEvidenceHashes"
    ]);

    identifier(input.requestId, "requestId");
    requiredString(input.reason, "reason");

    if (
        !Array.isArray(input.workScope) ||
        input.workScope.length === 0
    ) {
        invalid("workScope must be a non-empty array");
    }

    input.workScope.forEach(item => {
        requiredString(item, "workScope item");
    });

    if (!["NORMAL", "HIGH", "AOG"].includes(input.priority)) {
        invalid("Invalid maintenance priority");
    }

    validateMaintenanceRequest(input);

    return fabric.submit(
        req.user,
        "RequestMaintenance",
        JSON.stringify(input)
    );
}));

// 5. RecordMaintenance
router.post("/:id/maintenance", handle(201, async req => {
    requireOrganization(req.user, ORG2);

    const input = withEngineId(req.body, req.params.id);

    allowedFields(input, [
        "recordId",
        "requestId",
        "engineId",
        "technicianReference",
        "workOrderReference",
        "maintenanceType",
        "findings",
        "actionsPerformed",
        "partsReplaced",
        "flightMinutesAtMaintenance",
        "flightCyclesAtMaintenance",
        "outcome",
        "workCompletedAt",
        "evidenceHashes",
        "regulatoryReferences"
    ]);

    identifier(input.recordId, "recordId");
    identifier(input.requestId, "requestId");

    for (const field of [
        "technicianReference",
        "workOrderReference",
        "maintenanceType",
        "findings",
        "actionsPerformed",
        "workCompletedAt"
    ]) {
        requiredString(input[field], field);
    }

    nonNegativeInteger(
        input.flightMinutesAtMaintenance,
        "flightMinutesAtMaintenance"
    );

    nonNegativeInteger(
        input.flightCyclesAtMaintenance,
        "flightCyclesAtMaintenance"
    );

    if (!["SERVICEABLE", "UNSERVICEABLE"]
        .includes(input.outcome)) {
        invalid("Invalid maintenance outcome");
    }

    validateMaintenanceRecord(input);

    return fabric.submit(
        req.user,
        "RecordMaintenance",
        JSON.stringify(input)
    );
}));

// 6. UpdateEngineStatus
router.patch("/:id/status", handle(200, async req => {
    const engineId = identifier(req.params.id);

    allowedFields(req.body, [
        "newStatus", "reason", "evidenceHash"
    ]);

    const newStatus = requiredString(
        req.body.newStatus, "newStatus"
    );

    const reason = requiredString(req.body.reason, "reason");

    const evidenceHash = optionalHash(
        req.body.evidenceHash, "evidenceHash"
    );

    switch (newStatus) {
        case "RETIRED":
            requireOrganization(req.user, ORG1);
            break;

        case "IN_PROGRESS":
        case "AWAITING_PARTS":
            requireOrganization(req.user, ORG2);
            break;

        case "UNSERVICEABLE":
            requireOrganization(req.user, ORG1, ORG2);
            break;

        default:
            invalid("Status cannot be set by UpdateEngineStatus");
    }

    validateStatusUpdate(req.body);

    return fabric.submit(
        req.user,
        "UpdateEngineStatus",
        engineId,
        newStatus,
        reason,
        evidenceHash
    );
}));

// 7. TransferEngine
router.post("/:id/transfer", handle(201, async req => {
    const engineId = identifier(req.params.id);

    allowedFields(req.body, [
        "targetMsp", "referenceId"
    ]);

    const targetMsp = req.body.targetMsp;

    const referenceId = identifier(
        req.body.referenceId, "referenceId"
    );

    if (targetMsp === ORG2) {
        requireOrganization(req.user, ORG1);
    } else if (targetMsp === ORG1) {
        requireOrganization(req.user, ORG2);
    } else {
        invalid("Invalid target organization");
    }

    return fabric.submit(
        req.user,
        "TransferEngine",
        engineId,
        targetMsp,
        referenceId
    );
}));

// 8. GetEngineHistory
router.get("/:id/history", handle(200, async req => {
    return fabric.evaluate(
        req.user,
        "GetEngineHistory",
        identifier(req.params.id)
    );
}));

// 9. GetMaintenanceHistory
router.get("/:id/maintenance", handle(200, async req => {
    return fabric.evaluate(
        req.user,
        "GetMaintenanceHistory",
        identifier(req.params.id)
    );
}));

// 10. GetMaintenanceRequests
router.get("/:id/maintenance/requests", handle(200, async req => {
    return fabric.evaluate(
        req.user,
        "GetMaintenanceRequests",
        identifier(req.params.id)
    );
}));

module.exports = router;
