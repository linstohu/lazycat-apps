"use strict";

const assert = require("node:assert/strict");
const { EventEmitter } = require("node:events");
const { readFileSync } = require("node:fs");
const http = require("node:http");
const path = require("node:path");
const { Duplex, PassThrough, Writable } = require("node:stream");
const { finished } = require("node:stream/promises");
const { test } = require("node:test");
const vm = require("node:vm");

const { bootstrap } = require("../content/bootstrap.cjs");
const { createGateway } = require("../content/gateway.cjs");

const token = "a".repeat(64);
const password = "b".repeat(64);
const upstream = new URL("http://127.0.0.1:3001");
const tokenHeader = "x-kuma-gateway-token";

function mockKuma(states, responses) {
    const calls = [];
    function io() {
        const socket = new EventEmitter();
        socket.connect = () => queueMicrotask(() => socket.emit(states.shift()));
        socket.disconnect = () => {};
        socket.timeout = () => socket;
        socket.emitWithAck = async (...args) => {
            calls.push(args);
            return responses.shift();
        };
        return socket;
    }
    return { io, calls };
}

test("fresh install initializes the internal admin and confirms automatic login", async () => {
    const kuma = mockKuma(["setup", "autoLogin"], [{ ok: true }, { ok: true }, { ok: true }]);
    assert.equal(await bootstrap(kuma.io, upstream.origin, password), "ready");
    assert.deepEqual(kuma.calls, [
        ["setup", "lazycat-internal", password],
        ["login", { username: "lazycat-internal", password, token: "" }],
        ["setSettings", { disableAuth: true }, password],
    ]);
});

test("interrupted initialization can resume without creating another user", async () => {
    const kuma = mockKuma(["loginRequired", "autoLogin"], [{ ok: true }, { ok: true }]);
    assert.equal(await bootstrap(kuma.io, upstream.origin, password), "ready");
    assert.deepEqual(kuma.calls.map(([event]) => event), ["login", "setSettings"]);
});

test("restarting an initialized instance leaves account and settings alone", async () => {
    const kuma = mockKuma(["autoLogin"], []);
    assert.equal(await bootstrap(kuma.io, upstream.origin, password), "ready");
    assert.deepEqual(kuma.calls, []);
});

test("an existing manually configured login is retained", async () => {
    const kuma = mockKuma(["loginRequired"], [{ ok: false }]);
    assert.equal(await bootstrap(kuma.io, upstream.origin, password), "existing-login");
    assert.deepEqual(kuma.calls.map(([event]) => event), ["login"]);
});

test("the gateway is not started when new-instance automatic login cannot be confirmed", async () => {
    const kuma = mockKuma(["setup", "loginRequired"], [{ ok: true }, { ok: true }, { ok: true }]);
    await assert.rejects(bootstrap(kuma.io, upstream.origin, password), /did not enable automatic login/);
});

test("the Lazycat request script replaces client-supplied tokens and admits only admins", () => {
    const manifest = readFileSync(path.join(__dirname, "../lzc-manifest.yml"), "utf8");
    const script = manifest.split("      do: |\n")[1].split("\nservices:")[0]
        .replace(/\{\{[^{}]+\}\}/g, token);

    function inject(incoming) {
        const headers = new Map(Object.entries(incoming));
        let status = 200;
        vm.runInNewContext(script, {
            ctx: {
                headers: {
                    get: name => headers.get(name.toLowerCase()),
                    del: name => headers.delete(name.toLowerCase()),
                    set: (name, value) => headers.set(name.toLowerCase(), value),
                },
                response: { send: code => { status = code; } },
            },
        });
        return [status, headers.get(tokenHeader)];
    }

    assert.deepEqual(inject({ [tokenHeader]: token }), [403, undefined]);
    assert.deepEqual(inject({ "x-hc-user-id": "guest", "x-hc-user-role": "NORMAL", [tokenHeader]: token }),
        [403, undefined]);
    assert.deepEqual(inject({ "x-hc-user-id": "owner", "x-hc-user-role": "ADMIN", [tokenHeader]: "bad" }),
        [200, token]);
});

function response() {
    const stream = new Writable({ write(chunk, encoding, done) { done(); } });
    stream.writeHead = function (status) {
        this.statusCode = status;
        return this;
    };
    return stream;
}

test("direct dashboard and Socket.IO requests require a gateway token", async t => {
    const forward = t.mock.method(http, "request");
    const server = createGateway(upstream, token);
    for (const url of ["/dashboard", "/socket.io/?EIO=4&transport=polling"]) {
        const reply = response();
        server.emit("request", { method: "GET", url, headers: { "x-hc-user-role": "ADMIN" } }, reply);
        await finished(reply);
        assert.equal(reply.statusCode, 403);
    }

    const denied = { end: reply => assert.match(reply, /^HTTP\/1\.1 403/) };
    server.emit("upgrade", { url: "/socket.io/", headers: { [tokenHeader]: "bad" } }, denied, Buffer.alloc(0));
    assert.equal(forward.mock.callCount(), 0);
});

test("authorized HTTP reaches Kuma with the original host and without ingress credentials", async t => {
    const upstreamRequest = new PassThrough();
    const forward = t.mock.method(http, "request", () => upstreamRequest);
    const server = createGateway(upstream, token);
    const request = new PassThrough();
    Object.assign(request, {
        method: "GET",
        url: "/dashboard",
        headers: {
            [tokenHeader]: token,
            host: "uptime-kuma.example.heiyu.space",
            cookie: "hc-auth-token=internal; other=application",
            "x-hc-user-id": "owner",
        },
    });
    const reply = response();
    server.emit("request", request, reply);
    const incoming = new PassThrough();
    Object.assign(incoming, { statusCode: 200, headers: {} });
    upstreamRequest.emit("response", incoming);
    request.end();
    incoming.end("dashboard");
    await finished(reply);
    assert.equal(reply.statusCode, 200);
    assert.deepEqual(forward.mock.calls[0].arguments[0].headers, {
        host: "uptime-kuma.example.heiyu.space",
        cookie: " other=application",
    });
});

test("authorized WebSocket handshakes and buffered bytes pass through the gateway", async t => {
    function socket() {
        const writes = [];
        const stream = new Duplex({
            read() {},
            write(chunk, encoding, done) {
                writes.push(chunk.toString());
                done();
            },
        });
        return { stream, writes };
    }

    const upstreamRequest = new PassThrough();
    const forward = t.mock.method(http, "request", () => upstreamRequest);
    const server = createGateway(upstream, token);
    const browser = socket();
    const kuma = socket();
    server.emit("upgrade", {
        method: "GET",
        url: "/socket.io/?EIO=4&transport=websocket",
        headers: { [tokenHeader]: token, upgrade: "websocket", origin: "https://kuma.example" },
    }, browser.stream, Buffer.from("client bytes"));
    upstreamRequest.emit("upgrade", { rawHeaders: ["Upgrade", "websocket", "Connection", "Upgrade"] },
        kuma.stream, Buffer.from("server bytes"));

    assert.equal(forward.mock.calls[0].arguments[0].headers.upgrade, "websocket");
    assert.equal(forward.mock.calls[0].arguments[0].headers[tokenHeader], undefined);
    assert.match(browser.writes.join(""), /^HTTP\/1\.1 101[^]*\r\n\r\nserver bytes$/);
    assert.deepEqual(kuma.writes, ["client bytes"]);
    browser.stream.destroy();
    kuma.stream.destroy();
});
