'use strict';
const http = require('node:http');
const {createHash, randomBytes} = require('node:crypto');
const {DatabaseSync} = require('node:sqlite');

const origin = 'https://www.dustbox.kr';
const path = '/api/gateway-conversation';
const retention = 30 * 24 * 60 * 60 * 1000;
const database = new DatabaseSync(process.env.CONVERSATION_DB || '/state/conversations.sqlite3');
database.exec(`
  PRAGMA journal_mode=WAL;
  PRAGMA secure_delete=ON;
  CREATE TABLE IF NOT EXISTS conversations (
    digest TEXT PRIMARY KEY,
    turns TEXT NOT NULL,
    revision INTEGER NOT NULL,
    expires INTEGER NOT NULL
  );
  CREATE INDEX IF NOT EXISTS conversations_expiration ON conversations(expires);
`);
const purge = database.prepare('DELETE FROM conversations WHERE expires <= ?');
const count = database.prepare('SELECT count(*) AS count FROM conversations');
const insert = database.prepare('INSERT INTO conversations VALUES (?, ?, 1, ?)');
const lookup = database.prepare('SELECT turns, revision FROM conversations WHERE digest = ? AND expires > ?');
const update = database.prepare('UPDATE conversations SET turns = ?, revision = revision + 1, expires = ? WHERE digest = ? AND revision = ? AND expires > ?');
const drop = database.prepare('DELETE FROM conversations WHERE digest = ? AND expires > ?');
const digest = value => createHash('sha256').update(value).digest('hex');
setInterval(() => purge.run(Date.now()), 60 * 60 * 1000).unref();

function validTurns(turns) {
  return Array.isArray(turns) && turns.length <= 40 && turns.length % 2 === 0 &&
    turns.every((text, index) => typeof text === 'string' && text.trim() &&
      text.length <= (index % 2 ? 8192 : 500)) && Buffer.byteLength(JSON.stringify(turns)) <= 100000;
}

function operation(body) {
  if (!body || typeof body !== 'object') return [400];
  const now = Date.now();
  if (body.op === 'create') {
    if (!validTurns(body.turns)) return [400];
    purge.run(now);
    if (count.get().count >= 10000) return [429];
    const code = randomBytes(32).toString('base64url');
    insert.run(digest(code), JSON.stringify(body.turns), now + retention);
    return [201, {code, revision:1}];
  }
  if (!['get','save','delete'].includes(body.op) ||
      typeof body.code !== 'string' || !/^[A-Za-z0-9_-]{43}$/.test(body.code)) return [400];
  const id = digest(body.code);
  const row = lookup.get(id, now);
  if (!row) return [404];
  if (body.op === 'get') return [200, {turns:JSON.parse(row.turns), revision:row.revision}];
  if (body.op === 'delete') {
    drop.run(id, now);
    return [200, {}];
  }
  if (!validTurns(body.turns) || !Number.isSafeInteger(body.revision) || body.revision < 1) return [400];
  const changed = update.run(JSON.stringify(body.turns), now + retention, id, body.revision, now);
  return changed.changes ? [200, {revision:body.revision + 1}] : [409];
}

const server = http.createServer(async (request, response) => {
  const send = (status, data = {}) => {
    response.writeHead(status, {
      'Content-Type':'application/json; charset=utf-8',
      'Cache-Control':'no-store, private',
      'X-Content-Type-Options':'nosniff',
    });
    response.end(JSON.stringify(data));
  };
  if (request.method !== 'POST' || request.url !== path ||
      request.headers.origin !== origin || request.headers['content-type'] !== 'application/json') return send(403);
  let body;
  try {
    const chunks = [];
    let length = 0;
    for await (const chunk of request) {
      length += chunk.length;
      if (length > 110000) return send(413);
      chunks.push(chunk);
    }
    body = JSON.parse(Buffer.concat(chunks).toString('utf8'));
  } catch {
    return send(400);
  }
  try {
    return send(...operation(body));
  } catch (error) {
    // Request content and credentials stay out of logs.
    console.error('Conversation store error:', error.code || error.name);
    return send(503);
  }
});
server.requestTimeout = 10000;
server.headersTimeout = 5000;
server.listen(Number(process.env.CONVERSATION_PORT || 3196), '127.0.0.1');
