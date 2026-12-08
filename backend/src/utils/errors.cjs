const statusCodes = {
    VALIDATION_ERROR: 400,
    UNAUTHENTICATED: 401,
    FORBIDDEN: 403,
    NOT_FOUND: 404,
    CONFLICT: 409,
    RATE_LIMITED: 429,
    PAYLOAD_TOO_LARGE: 413,
    FABRIC_UNAVAILABLE: 502,
    INTERNAL_ERROR: 500
};

class ApiError extends Error {
    constructor(code, message) {
        super(message);
        this.code = code;
    }
}

function normalizeError(error) {
    if (error instanceof ApiError) {
        return error;
    }

    if (error.code === "FORBIDDEN") {
        return new ApiError(
            "FORBIDDEN",
            "Unauthorized Fabric identity"
        );
    }

    if (error.code === "FABRIC_NOT_CONFIGURED") {
        return new ApiError(
            "FABRIC_UNAVAILABLE",
            "Blockchain connection is not configured"
        );
    }

    const messages = [
        ...(Array.isArray(error.details)
            ? error.details.map(detail => detail.message)
            : []),
        error.message
    ];

    for (const message of messages) {
        if (typeof message !== "string") continue;

        const match = message.match(
            /(?:^|:\s+|chaincode response \d+,\s+)(VALIDATION_ERROR|FORBIDDEN|NOT_FOUND|CONFLICT):\s*([\s\S]+)/
        );

        if (match) {
            return new ApiError(match[1], match[2].trim());
        }
    }

    if (error.name === "CommitError") {
        return new ApiError(
            "CONFLICT",
            "Fabric transaction was not committed as valid"
        );
    }

    if (
        error.name === "CommitStatusError" ||
        error.name === "SubmitError" ||
        [4, 14, "ENOENT", "EACCES"].includes(error.code)
    ) {
        return new ApiError(
            "FABRIC_UNAVAILABLE",
            "Fabric operation unavailable or outcome unconfirmed. Verify the ledger before retrying."
        );
    }

    return new ApiError(
        "INTERNAL_ERROR",
        "An unexpected internal error occurred"
    );
}

function sendError(res, error) {
    const normalized = normalizeError(error);

    return res
        .status(statusCodes[normalized.code] || 500)
        .json({
            error: {
                code: normalized.code,
                message: normalized.message
            }
        });
}

module.exports = { ApiError, normalizeError, sendError };
