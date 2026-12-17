"use strict";

const { setTimeout: delay } = require("node:timers/promises");

const admin = "lazycat-internal";
const socketTimeout = 10_000;

function connect(io, url) {
    const socket = io(url, {
        autoConnect: false,
        reconnection: false,
        transports: ["websocket"],
        timeout: socketTimeout,
    });

    return new Promise((resolve, reject) => {
        const timer = setTimeout(() => fail(new Error("No session state received")), socketTimeout);
        function fail(error) {
            clearTimeout(timer);
            socket.disconnect();
            reject(error);
        }

        socket.once("connect_error", fail);
        for (const state of ["setup", "loginRequired", "autoLogin"]) {
            socket.once(state, () => {
                clearTimeout(timer);
                socket.off("connect_error", fail);
                resolve({ socket, state });
            });
        }
        socket.connect();
    });
}

async function bootstrap(io, url, password) {
    let connection;
    const deadline = Date.now() + 150_000;
    while (!connection) {
        try {
            connection = await connect(io, url);
        } catch (error) {
            if (Date.now() >= deadline) {
                throw new Error("Kuma did not report its initialization state", { cause: error });
            }
            await delay(1_000);
        }
    }

    const { socket, state } = connection;
    try {
        if (state === "autoLogin") {
            return "ready";
        }

        if (state === "setup") {
            const result = await socket.timeout(socketTimeout).emitWithAck("setup", admin, password);
            if (!result?.ok) {
                throw new Error("Kuma could not initialize its internal administrator");
            }
        }

        const result = await socket.timeout(socketTimeout).emitWithAck("login", { username: admin, password, token: "" });
        if (!result?.ok) {
            if (state === "loginRequired") {
                return "existing-login";
            }
            throw new Error("Kuma rejected its newly initialized internal administrator");
        }

        const saved = await socket.timeout(socketTimeout).emitWithAck("setSettings", { disableAuth: true }, password);
        if (!saved?.ok) {
            throw new Error("Kuma did not save its automatic login setting");
        }
    } finally {
        socket.disconnect();
    }

    const verification = await connect(io, url);
    verification.socket.disconnect();
    if (verification.state !== "autoLogin") {
        throw new Error("Kuma did not enable automatic login");
    }
    return "ready";
}

module.exports = { bootstrap };
