require("dotenv").config();

const express = require("express");
const helmet = require("helmet");
const fabric = require("./services/fabric.cjs");
const { ApiError, sendError } = require("./utils/errors.cjs");

const authRoutes = require("./routes/auth.cjs");
const engineRoutes = require("./routes/engines.cjs");
const { authenticate } = require("./middleware/auth.cjs");

const app = express();

app.disable("x-powered-by");
app.use(helmet());
app.use(express.json({ limit: "256kb" }));

const PORT = process.env.PORT || 3000;
const HOST = process.env.HOST || "127.0.0.1";

app.get("/", (req, res) => {
    res.json({
        application: "AeroEngine-Blockchain",
        status: "running"
    });
});

app.get("/api/health", (req, res) => {
    res.json({
        backend: "online",
        blockchain: "not_checked",
        channel: process.env.CHANNEL_NAME,
        chaincode: process.env.CHAINCODE_NAME
    });
});

app.get("/api/health/fabric", authenticate, async (req, res) => {
    res.set("Cache-Control", "no-store");

    let blockchain = "not_connected";

    try {
        const engines = await fabric.evaluate(
            req.user,
            "GetAllEngines"
        );

        if (Array.isArray(engines)) {
            blockchain = "connected";
        }

    } catch (error) {
        if (error.code === "FABRIC_NOT_CONFIGURED") {
            blockchain = "not_configured";
        }
    }

    res.json({
        backend: "online",
        blockchain,
        channel: process.env.CHANNEL_NAME,
        chaincode: process.env.CHAINCODE_NAME
    });
});

app.use("/auth", authRoutes);

app.get("/auth/me", authenticate, (req, res) => {
    res.json({ user: req.user });
});

app.use("/engines", authenticate, engineRoutes);

app.use((req, res) => {
    return sendError(
        res,
        new ApiError("NOT_FOUND", "Endpoint not found")
    );
});

app.use((err, req, res, next) => {
    if (res.headersSent) {
        return next(err);
    }

    if (err.type === "entity.parse.failed") {
        return sendError(
            res,
            new ApiError("VALIDATION_ERROR", "Invalid JSON")
        );
    }

    if (err.type === "entity.too.large") {
        return sendError(
            res,
            new ApiError("PAYLOAD_TOO_LARGE", "Request body too large")
        );
    }

    console.error("Internal request error");

    return sendError(
        res,
        new ApiError("INTERNAL_ERROR", "Internal server error")
    );
});

const server = app.listen(PORT, HOST);

server.on("listening", () => {
    console.log(`AeroEngine API running on http://${HOST}:${PORT}`);
});

server.on("error", (err) => {
    console.error(`Server startup failed: ${err.code}`);
    process.exit(1);
});


let shuttingDown = false;

function shutdown() {
    if (shuttingDown) return;

    shuttingDown = true;

    const timer = setTimeout(() => {
        fabric.closeConnections();
        process.exit(1);
    }, 110000);

    timer.unref();

    server.close(() => {
        clearTimeout(timer);
        fabric.closeConnections();
        process.exit(0);
    });
}

process.on("SIGINT", shutdown);
process.on("SIGTERM", shutdown);
