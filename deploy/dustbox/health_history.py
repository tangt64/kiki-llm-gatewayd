"""Persistent transitions for the shared model and SSH relay."""
from contextlib import closing
from datetime import datetime, timezone
import http.client
import json
import sqlite3
import threading

MODEL = "Qwen3-8B"


class HealthHistory:
    def __init__(self, path):
        self.path = path
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute("""CREATE TABLE IF NOT EXISTS events (
                id INTEGER PRIMARY KEY, component TEXT NOT NULL,
                online INTEGER NOT NULL, at TEXT NOT NULL)""")

    def record(self, component, online):
        with closing(sqlite3.connect(self.path)) as db, db:
            db.execute("BEGIN IMMEDIATE")
            last = db.execute(
                "SELECT online FROM events WHERE component=? ORDER BY id DESC LIMIT 1",
                (component,),
            ).fetchone()
            if last is not None and bool(last[0]) == online:
                return
            at = datetime.now(timezone.utc).isoformat(timespec="milliseconds")
            db.execute("INSERT INTO events(component, online, at) VALUES (?, ?, ?)",
                       (component, online, at))
            db.execute("DELETE FROM events WHERE id <= (SELECT MAX(id)-1000 FROM events)")

    def recent(self):
        with closing(sqlite3.connect(self.path)) as db:
            rows = db.execute("SELECT component, online, at FROM events ORDER BY id DESC LIMIT 20")
            return [dict(component=part, online=bool(online), at=at) for part, online, at in rows]


def model_ready(port=19326):
    for path in ("/health", "/v1/models"):
        with closing(http.client.HTTPConnection("127.0.0.1", port, timeout=2)) as conn:
            try:
                conn.request("GET", path)
                response = conn.getresponse()
                if response.status != 200:
                    return False
                value = json.loads(response.read(65536))
                if path == "/health" and value.get("status") != "ok":
                    return False
                if path == "/v1/models" and not any(m.get("id") == MODEL for m in value.get("data", [])):
                    return False
            except (OSError, http.client.HTTPException, ValueError, AttributeError, TypeError):
                return False
    return True


class ModelMonitor:
    def __init__(self, history, probe=model_ready):
        self.history = history
        self.probe = probe
        self.failures = 0
        self.ready = False

    def sample(self):
        if self.probe():
            self.failures = 0
            self.ready = True
            self.history.record("model", True)
        else:
            self.failures += 1
            if self.failures >= 2:
                self.ready = False
                self.history.record("model", False)

    def run(self, stop=None):
        stop = stop or threading.Event()
        while not stop.is_set():
            try:
                self.sample()
            except sqlite3.Error:
                # A transient disk error must not stop availability checks.
                import traceback
                traceback.print_exc()
            stop.wait(3)
