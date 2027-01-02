"""Probe the Dustbox relay using independent demo sessions and real prompts."""
import concurrent.futures
import json
import sys
import time
import urllib.error
import urllib.request
from threading import Barrier

URL = "https://www.dustbox.kr/api/gateway-demo"
ORIGIN = "https://www.dustbox.kr"


def post(op, **fields):
    request = urllib.request.Request(URL, data=json.dumps(dict(op=op, **fields)).encode(),
                                     headers={"Origin": ORIGIN, "Content-Type": "application/json"})
    return urllib.request.urlopen(request, timeout=100)


def login():
    with post("login") as response:
        return json.load(response)["key"]


def chat(key, prompt, barrier=None, on_event=None):
    if barrier:
        barrier.wait(timeout=20)
    start = time.monotonic()
    record = dict(deltas=0, position=0)
    try:
        with post("chat", key=key, messages=[prompt], stream=True) as response:
            for line in response:
                event = json.loads(line)
                kind = event["type"]
                elapsed = round(time.monotonic() - start, 2)
                if kind == "queued" and not record["position"]:
                    record["position"] = event["position"]
                if kind == "started":
                    record["start_s"] = elapsed
                if kind == "delta":
                    record["deltas"] += 1
                    record.setdefault("first_s", elapsed)
                if kind in ("done", "error"):
                    record.update(event, seconds=elapsed)
                if kind == "metrics":
                    record["interim"] = record.get("interim", 0) + 1
                if on_event:
                    on_event(event)
    except urllib.error.HTTPError as error:
        record.update(status=error.code, **json.load(error))
    return record


def main():
    key = login()
    with post("status", key=key) as response:
        state = json.load(response)
    assert state["ready"], state
    print(json.dumps(state), flush=True)
    count = 6
    keys = [login() for _ in range(count)]
    barrier = Barrier(count)
    with concurrent.futures.ThreadPoolExecutor(count) as pool:
        jobs = [pool.submit(chat, key, f"Write 50 words about the phases of the moon. Start with {i}.", barrier)
                for i, key in enumerate(keys)]
        records = [job.result() for job in jobs]
    print(json.dumps(records), flush=True)
    assert any(r.get("reason") == "queue" for r in records), records
    assert any(r.get("start_s", 0) > 1 and r.get("type") == "done" for r in records), records
    assert any(r.get("type") == "done" and r["deltas"] > 1 and r.get("tokens", 0) > 0 for r in records)
    quota = [chat(key, "Reply with only OK.") for _ in range(4)]
    print(json.dumps(quota), flush=True)
    assert all(r.get("type") == "done" for r in quota[:3]) and quota[3].get("reason") == "quota", quota


if __name__ == "__main__":
    if len(sys.argv) > 1:
        URL = sys.argv[1]
    main()
