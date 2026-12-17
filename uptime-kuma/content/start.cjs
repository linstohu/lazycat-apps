"use strict";

const { spawn } = require("node:child_process");
const { readFileSync } = require("node:fs");
const { createRequire } = require("node:module");
const { bootstrap } = require("./bootstrap.cjs");
const { createGateway } = require("./gateway.cjs");

function checkDatabaseConfig() {
    let config;
    try {
        config = readFileSync("/app/data/db-config.json", "utf8");
    } catch (error) {
        if (error.code === "ENOENT") {
            return;
        }
        throw error;
    }
    if (JSON.parse(config).type !== "sqlite") {
        throw new Error("The existing Kuma instance uses a database other than SQLite");
    }
}

async function start() {
    checkDatabaseConfig();
    const {
        LAZYCAT_KUMA_ADMIN_PASSWORD: password,
        LAZYCAT_KUMA_GATEWAY_TOKEN: token,
        ...kumaEnvironment
    } = process.env;
    if (!/^[a-f0-9]{64}$/.test(password) || !/^[a-f0-9]{64}$/.test(token)) {
        throw new Error("Lazycat did not provide both installation secrets");
    }

    const requireFromKuma = createRequire("/app/package.json");
    const { io } = requireFromKuma("socket.io-client");
    const upstream = new URL("http://127.0.0.1:3001");
    const gateway = createGateway(upstream, token);
    const kuma = spawn(process.execPath, ["/app/server/server.js"], {
        env: kumaEnvironment,
        stdio: "inherit",
    });

    let stopping = false;
    function stop(signal, status) {
        if (stopping) {
            return;
        }
        stopping = true;
        process.exitCode = status;
        gateway.close();
        kuma.kill(signal);
    }

    process.once("SIGTERM", () => stop("SIGTERM", 0));
    process.once("SIGINT", () => stop("SIGINT", 0));
    kuma.once("error", error => {
        console.error("Could not start Kuma:", error.message);
        process.exit(1);
    });
    kuma.once("exit", (code, signal) => {
        if (!stopping) {
            console.error("Kuma exited:", signal || code);
        }
        process.exit(stopping ? process.exitCode : code || 1);
    });
    gateway.on("error", error => {
        console.error("Kuma gateway:", error.message);
        stop("SIGTERM", 1);
    });

    try {
        const mode = await bootstrap(io, upstream.origin, password);
        if (!stopping) {
            if (mode === "existing-login") {
                console.log("Existing Kuma account detected. See the README to enable platform-only login.");
            }
            gateway.listen(3002);
        }
    } catch (error) {
        console.error("Kuma initialization:", error.message);
        stop("SIGTERM", 1);
    }
}

start().catch(error => {
    console.error("Kuma startup:", error.message);
    process.exitCode = 1;
});
