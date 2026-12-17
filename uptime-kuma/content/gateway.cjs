"use strict";

const { timingSafeEqual } = require("node:crypto");
const http = require("node:http");
const { pipeline } = require("node:stream");

const tokenHeader = "x-kuma-gateway-token";
const healthPath = "/_lpk/health";
const hopByHop = [
    "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
    "te", "trailer", "transfer-encoding", "upgrade",
];

function endUpgrade(socket, status, reason) {
    socket.end("HTTP/1.1 " + status + " " + reason + "\r\nConnection: close\r\nContent-Length: 0\r\n\r\n");
}

function withoutHopByHop(incoming) {
    const headers = { ...incoming };
    const connectionTokens = (headers.connection || "").toLowerCase().split(/\s*,\s*/);
    for (const name of [...hopByHop, ...connectionTokens]) {
        delete headers[name];
    }
    return headers;
}

function upstreamHeaders(incoming) {
    const headers = withoutHopByHop(incoming);
    delete headers[tokenHeader];
    for (const name of Object.keys(headers)) {
        if (name.startsWith("x-hc-")) {
            delete headers[name];
        }
    }
    if (headers.cookie) {
        headers.cookie = headers.cookie.split(";")
            .filter(cookie => !/^\s*hc-auth-token=/i.test(cookie))
            .join(";");
        if (!headers.cookie) {
            delete headers.cookie;
        }
    }
    return headers;
}

function createGateway(upstream, token) {
    const expected = Buffer.from(token);

    function authorized(request) {
        const received = Buffer.from(request.headers[tokenHeader] || "");
        return received.length === expected.length && timingSafeEqual(received, expected);
    }

    function forward(request, headers) {
        return http.request({
            hostname: upstream.hostname,
            port: upstream.port,
            method: request.method,
            path: request.url,
            headers,
        });
    }

    const server = http.createServer((request, response) => {
        if (request.method === "GET" && request.url === healthPath) {
            response.writeHead(200, { "content-type": "text/plain" }).end("ok\n");
            return;
        }
        if (!authorized(request)) {
            response.writeHead(403).end();
            return;
        }

        const backend = forward(request, upstreamHeaders(request.headers));
        backend.once("response", upstreamResponse => {
            response.writeHead(upstreamResponse.statusCode, withoutHopByHop(upstreamResponse.headers));
            pipeline(upstreamResponse, response, () => {});
        });
        backend.once("error", () => {
            if (response.headersSent) {
                response.destroy();
            } else {
                response.writeHead(502).end();
            }
        });
        response.once("close", () => backend.destroy());
        request.pipe(backend);
    });

    server.on("upgrade", (request, socket, head) => {
        if (!authorized(request)) {
            endUpgrade(socket, 403, "Forbidden");
            return;
        }
        if (!request.url.split("?", 1)[0].startsWith("/socket.io/") ||
            request.headers.upgrade?.toLowerCase() !== "websocket") {
            endUpgrade(socket, 400, "Bad Request");
            return;
        }

        const headers = { ...upstreamHeaders(request.headers), connection: "Upgrade", upgrade: "websocket" };
        const backend = forward(request, headers);
        backend.once("upgrade", (reply, upstreamSocket, upstreamHead) => {
            const responseHead = "HTTP/1.1 101 Switching Protocols\r\n" +
                reply.rawHeaders.reduce((lines, value, index) =>
                    lines + value + (index % 2 === 0 ? ": " : "\r\n"), "") + "\r\n";
            socket.write(responseHead);
            socket.write(upstreamHead);
            upstreamSocket.write(head);
            pipeline(upstreamSocket, socket, () => {});
            pipeline(socket, upstreamSocket, () => {});
        });
        backend.once("response", reply => {
            reply.resume();
            endUpgrade(socket, reply.statusCode, reply.statusMessage);
        });
        backend.once("error", () => endUpgrade(socket, 502, "Bad Gateway"));
        socket.once("close", () => backend.destroy());
        backend.end();
    });

    return server;
}

module.exports = { createGateway };
