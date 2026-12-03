const {
    invalid,
    requiredString,
    allowedFields
} = require("./validation.cjs");

function text(value, field, max = 1000, optional = false) {
    if (optional && value === undefined) return "";

    if (typeof value !== "string") {
        invalid(`${field} must be a string`);
    }

    const cleaned = value.trim();

    if (!optional) requiredString(cleaned, field);

    if ([...cleaned].length > max) {
        invalid(`${field} exceeds ${max} characters`);
    }

    return cleaned;
}

function hash(value, field, optional = false) {
    const cleaned = text(value, field, 64, optional);

    if (optional && !cleaned) return;

    if (!/^[a-fA-F0-9]{64}$/.test(cleaned)) {
        invalid(`${field} must be a valid SHA-256 hash`);
    }
}

function array(value, field, optional = true) {
    if (optional && value === undefined) return [];

    if (!Array.isArray(value)) {
        invalid(`${field} must be an array`);
    }

    return value;
}

function hashes(value, field) {
    array(value, field).forEach((item, index) => {
        hash(item, `${field}[${index}]`);
    });
}

function calendarDate(value, field) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(value)) {
        invalid(`${field} must use YYYY-MM-DD format`);
    }

    const parsed = new Date(value + "T00:00:00Z");

    if (
        Number.isNaN(parsed.getTime()) ||
        parsed.toISOString().slice(0, 10) !== value
    ) {
        invalid(`${field} is not a valid calendar date`);
    }
}

function completionTimestamp(value) {
    value = text(value, "workCompletedAt");

    const match = value.match(
        /^(\d{4}-\d{2}-\d{2})T([01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d{1,9})?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$/
    );

    if (!match) {
        invalid("workCompletedAt must be a valid RFC3339 timestamp");
    }

    calendarDate(match[1], "workCompletedAt");

    const timestamp = Date.parse(value);

    if (Number.isNaN(timestamp)) {
        invalid("Invalid work completion timestamp");
    }

    if (timestamp > Date.now()) {
        invalid("Work completion time cannot be in the future");
    }
}

function validateRegistration(input) {
    text(input.manufacturer, "manufacturer", 128);
    text(input.model, "model", 128);

    const msn = text(
        input.aircraftMsn, "aircraftMsn", 64, true
    );

    const registration = text(
        input.aircraftRegistration,
        "aircraftRegistration", 32, true
    );

    if (Boolean(msn) !== Boolean(registration)) {
        invalid(
            "Aircraft MSN and registration must be provided together"
        );
    }

    const date = text(
        input.manufactureDate, "manufactureDate", 10
    );

    calendarDate(date, "manufactureDate");

    if (date > new Date().toISOString().slice(0, 10)) {
        invalid("manufactureDate cannot be in the future");
    }

    text(input.location, "location", 256, true);

    const reason = text(
        input.statusReason, "statusReason", 1000, true
    );

    if (
        input.operationalStatus === "UNSERVICEABLE" &&
        !reason
    ) {
        invalid(
            "statusReason is required for an unserviceable engine"
        );
    }

    hash(
        input.statusEvidenceHash,
        "statusEvidenceHash", true
    );
}

function validateMaintenanceRequest(input) {
    text(input.reason, "reason");

    const scope = array(
        input.workScope, "workScope", false
    );

    if (!scope.length) {
        invalid("workScope must contain at least one item");
    }

    scope.forEach((item, index) => {
        text(item, `workScope[${index}]`);
    });

    hashes(
        input.supportingEvidenceHashes,
        "supportingEvidenceHashes"
    );
}

function validateMaintenanceRecord(input) {
    for (const field of [
        "technicianReference",
        "workOrderReference",
        "maintenanceType",
        "findings",
        "actionsPerformed"
    ]) {
        text(input[field], field);
    }

    completionTimestamp(input.workCompletedAt);

    array(input.partsReplaced, "partsReplaced")
        .forEach((part, index) => {

            allowedFields(part, [
                "partNumber",
                "removedSerialNumber",
                "installedSerialNumber"
            ]);

            text(
                part.partNumber,
                `partsReplaced[${index}].partNumber`
            );

            text(
                part.removedSerialNumber,
                "removedSerialNumber", 1000, true
            );

            text(
                part.installedSerialNumber,
                "installedSerialNumber", 1000, true
            );
        });

    hashes(input.evidenceHashes, "evidenceHashes");

    array(input.regulatoryReferences, "regulatoryReferences")
        .forEach((item, index) => {
            text(item, `regulatoryReferences[${index}]`);
        });
}

function validateStatusUpdate(input) {
    text(input.reason, "reason");
    hash(input.evidenceHash, "evidenceHash", true);
}

module.exports = {
    validateRegistration,
    validateMaintenanceRequest,
    validateMaintenanceRecord,
    validateStatusUpdate
};
