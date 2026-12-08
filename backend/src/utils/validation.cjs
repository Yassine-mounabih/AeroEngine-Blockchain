const { ApiError } = require("./errors.cjs");

function invalid(message) {
    throw new ApiError("VALIDATION_ERROR", message);
}

function requireObject(body) {
    if (!body || typeof body !== "object" || Array.isArray(body)) {
        invalid("A JSON object is required");
    }
}

function identifier(value, field = "engineId") {
    if (typeof value !== "string") {
        invalid(`${field} must be a string`);
    }

    const cleaned = value.trim();

    if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(cleaned)) {
        invalid(`${field} is invalid`);
    }

    return cleaned.toUpperCase();
}

function requiredString(value, field) {
    if (typeof value !== "string" || !value.trim()) {
        invalid(`${field} is required`);
    }

    return value.trim();
}

function optionalHash(value, field) {
    if (value === undefined || value === "") {
        return "";
    }

    if (
        typeof value !== "string" ||
        !/^[a-fA-F0-9]{64}$/.test(value)
    ) {
        invalid(`${field} must be a SHA-256 hash`);
    }

    return value.toLowerCase();
}

function nonNegativeInteger(value, field) {
    if (!Number.isSafeInteger(value) || value < 0) {
        invalid(`${field} must be a non-negative integer`);
    }

    return value;
}

function allowedFields(body, fields) {
    requireObject(body);

    for (const key of Object.keys(body)) {
        if (!fields.includes(key)) {
            invalid(`Unknown input field: ${key}`);
        }
    }
}

function withEngineId(body, id) {
    requireObject(body);

    const engineId = identifier(id);

    if (
        Object.hasOwn(body, "engineId") &&
        identifier(body.engineId) !== engineId
    ) {
        invalid("Body engineId does not match route engineId");
    }

    return { ...body, engineId };
}

function requireOrganization(user, ...organizations) {
    if (!organizations.includes(user?.organization)) {
        throw new ApiError(
            "FORBIDDEN",
            "Your organization cannot perform this operation"
        );
    }
}

module.exports = {
    invalid,
    identifier,
    requiredString,
    optionalHash,
    nonNegativeInteger,
    allowedFields,
    withEngineId,
    requireOrganization
};
