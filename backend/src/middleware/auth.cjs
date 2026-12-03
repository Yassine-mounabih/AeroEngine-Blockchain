const jwt = require("jsonwebtoken");

const {
    config,
    findUser,
    publicUser
} = require("../config/auth.cjs");

const {
    ApiError,
    sendError
} = require("../utils/errors.cjs");

function unauthorized(res, message) {
    return sendError(
        res,
        new ApiError("UNAUTHENTICATED", message)
    );
}

function authenticate(req, res, next) {
    const authorization = req.headers.authorization || "";
    const match = /^Bearer ([^\s]+)$/i.exec(authorization);

    if (!match) {
        return unauthorized(
            res,
            "Authentication required"
        );
    }

    try {
        const decoded = jwt.verify(match[1], config.secret, {
            algorithms: ["HS256"],
            issuer: config.issuer,
            audience: config.audience
        });

        const user = findUser(decoded.sub);

        if (!user) {
            return unauthorized(res, "Unknown user");
        }

        req.user = publicUser(user);

        next();

    } catch {
        return unauthorized(
            res,
            "Invalid or expired token"
        );
    }
}

module.exports = { authenticate };
