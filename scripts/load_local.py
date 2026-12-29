"""Exercise a dedicated local KIKI CPU service while sampling worker identities."""
import json, time, urllib.request as u, urllib.error, concurrent.futures as cf
import sys, collections, statistics
port,model,count,parallel=sys.argv[1:]
base='http://127.0.0.1:'+port
def call(path,data=None):
    req=u.Request(base+path,None if data is None else json.dumps(data).encode(),headers={'Content-Type':'application/json','X-Kiki-UI':'local','Origin':base,'Sec-Fetch-Site':'same-origin'})
    with u.urlopen(req,timeout=100) as r:return json.load(r)
def snapshot():
    return sorted((w['id'],w['instance']) for w in call('/internal/workers'))
def ask(i):
    t=time.monotonic()
    try:
        r=call('/v1/chat/completions',dict(model=model,messages=[dict(role='user',content=f'Once upon a time {i} /no_think')],max_tokens=16,temperature=0))
        status=200 if r['usage']['completion_tokens'] else 'empty'
    except Exception as e:status=getattr(e,'code',type(e).__name__)
    return status,time.monotonic()-t
initial=snapshot()
assert initial
start=time.monotonic()
checks=lost=0
with cf.ThreadPoolExecutor(int(parallel)) as pool:
    jobs=[pool.submit(ask,i) for i in range(int(count))]
    while any(not f.done() for f in jobs):
        checks+=1
        try:lost+=snapshot()!=initial
        except Exception:lost+=1
        time.sleep(.5)
results=[f.result() for f in jobs]
times=sorted(t for s,t in results)
print(collections.Counter(s for s,t in results), 'seconds',round(time.monotonic()-start,2),'median',round(statistics.median(times),2),'p95',round(times[(95*len(times)-1)//100],2),'samples',checks,'changed/errors',lost,flush=True)
sys.exit(int(bool(lost or any(s!=200 for s,t in results))))
