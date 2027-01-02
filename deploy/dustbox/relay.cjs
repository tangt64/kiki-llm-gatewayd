const http = require("node:http");
const crypto = require("node:crypto");
const {createInterface} = require("node:readline");

const sessions = new Map();
const pending = new Map();
const waiting = [];
const site = "https://www.dustbox.kr";
let active, cache, expires = 0, id = 0, lastPing = Date.now();

function bridge(op, messages, onEvent, timeout) {
    const requestId = ++id;
    const timer = setTimeout(() => receive(requestId, 504, {}), timeout);
    pending.set(requestId, (status, data) => {
        if (status !== 206) {
            clearTimeout(timer);
            pending.delete(requestId);
        }
        onEvent(status, data);
    });
    process.stdout.write(JSON.stringify({id: requestId, op, messages}) + "\n");
}

function receive(requestId, status, data) {
    pending.get(requestId)?.(status, data);
}

function positions() {
    waiting.forEach((job, index) => job.write({type: "queued", position: index + 1}));
}

function startNext() {
    if (active || !waiting.length) return;
    const job = waiting.shift();
    active = job;
    clearTimeout(job.timer);
    positions();
    job.write({type: "started"});
    bridge("chat", job.messages, (status, data) => {
        if (status === 206) {
            job.write(data);
            return;
        }
        job.write(status === 200 ? {type: "done", ...data} : {type: "error", status});
        job.close();
        job.session.busy = false;
        active = undefined;
        startNext();
    }, 85000);
}

function enqueue(res, messages, session, streaming) {
    if (streaming) res.writeHead(200, {"Content-Type": "application/x-ndjson", "Cache-Control": "no-store, no-transform",
        "X-Accel-Buffering": "no"});
    let answer = "", resultStatus = 200;
    const job = {
        messages, session,
        write(data) {
            if (res.destroyed || res.writableEnded) return;
            if (streaming) res.write(JSON.stringify(data) + "\n");
            else if (data.type === "delta") answer += data.text;
            else if (data.type === "error") resultStatus = data.status;
        },
        close() {
            if (res.destroyed) return;
            if (!streaming) {
                res.writeHead(resultStatus, {"Content-Type":"application/json", "Cache-Control":"no-store"});
                res.end(JSON.stringify(resultStatus === 200 ? {answer} : {}));
            } else res.end();
        },
    };
    function remove() {
        const index = waiting.indexOf(job);
        if (index < 0) return;
        waiting.splice(index, 1);
        session.busy = false;
        clearTimeout(job.timer);
        positions();
    }
    job.timer = setTimeout(() => {
        remove();
        job.write({type: "error", status: 504});
        job.close();
    }, 45000);
    res.on("close", remove);
    session.busy = true;
    waiting.push(job);
    positions();
    startNext();
}

setInterval(() => { if (Date.now() - lastPing > 60000) process.exit(1); }, 5000);
createInterface({input: process.stdin}).on("line", line => {
    if (line === "ping") {
        lastPing = Date.now();
        process.stdout.write("pong\n");
    }
    else receive(...JSON.parse(line));
}).on("close", () => process.exit());

http.createServer(async (req, res) => {
    const send = (status, data = {}, extra = {}) => {
        res.writeHead(status, {"Content-Type": "application/json", "Cache-Control": "no-store", ...extra});
        res.end(JSON.stringify(data));
    };
    if (req.method !== "POST" || req.url !== "/api/gateway-demo" ||
        req.headers.origin !== site || req.headers["content-type"] !== "application/json") return send(403);
    let q;
    try {
        let raw = "";
        req.setEncoding("utf8");
        for await (const chunk of req) {
            raw += chunk;
            if (raw.length > 16000) return send(413);
        }
        q = JSON.parse(raw);
    } catch {
        return send(400);
    }
    const now = Date.now();
    if (q?.op === "login") {
        for (const [key, session] of sessions) if (session.expires <= now) sessions.delete(key);
        if (sessions.size >= 1000) return send(429);
        const key = crypto.randomBytes(32).toString("hex");
        sessions.set(key, {expires: now + 1800000, requests: [], busy: false});
        return send(200, {role: "demo", key});
    }
    const session = sessions.get(q?.key);
    if (!session || session.expires <= now) return send(401);
    if (q.op === "status") {
        if (expires > now) return send(200, {...cache, queued: waiting.length});
        if (pending.size >= (active ? 2 : 1)) return send(429);
        return bridge("status", undefined, (status, data) => {
            if (status === 200) {
                cache = data;
                expires = Date.now() + 3000;
            }
            send(status, {...data, queued: waiting.length});
        }, 11000);
    }
    if (q.op !== "chat") return send(403);
    const messages = q.messages;
    if (!Array.isArray(messages) || messages.length > 7 || messages.length % 2 !== 1 ||
        !messages.every(text => typeof text === "string" && text.trim()) ||
        messages.at(-1).length > 500 || messages.join("").length > 2400) return send(400);
    session.requests = session.requests.filter(time => now - time < 60000);
    if (session.busy) return send(429, {reason: "outstanding"});
    if (session.requests.length >= 3) return send(429, {reason: "quota"}, {
        "Retry-After": Math.ceil((session.requests[0] + 60000 - now) / 1000),
    });
    if (waiting.length >= 4) return send(429, {reason: "queue"});
    session.requests.push(now);
    enqueue(res, messages, session, q.stream === true);
}).listen(3194, "127.0.0.1");
