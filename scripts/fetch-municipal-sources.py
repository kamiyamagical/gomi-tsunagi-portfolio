#!/usr/bin/env python3
"""Fetch allowlisted public municipal sources; preserve raw bytes without approval.
Raw files live in ignored output/. Metadata is suitable for research review.
"""
import argparse
import concurrent.futures, datetime, hashlib, json, pathlib, urllib.request
ROOT = pathlib.Path(__file__).resolve().parents[1]
parser=argparse.ArgumentParser();parser.add_argument('--catalog',action='store_true');parser.add_argument('--missing',action='store_true');args=parser.parse_args()
SOURCES = json.loads((ROOT/('internal/municipal/catalog.json' if args.catalog else 'internal/municipal/sources.json')).read_text())
OUT = ROOT/'output/municipal-sources'
OUT.mkdir(parents=True, exist_ok=True)
cached={}
for name in ['manifest.json','discovered-manifest.json']:
    if (OUT/name).exists():
        for item in json.loads((OUT/name).read_text()):
            if item.get('status')==200 and (ROOT/item['file']).exists():cached[item['url']]=item
def fetch(s):
    if args.missing and s['fetch_url'] in cached:
        item=dict(cached[s['fetch_url']]);item['source_id']=s['source_id'];return item
    item = dict(source_id=s['source_id'],code=s['code'],name=s['name'],url=s['fetch_url'],fetched_at=datetime.datetime.now(datetime.timezone.utc).isoformat(),content_checked=False,license_checked=False)
    try:
        req=urllib.request.Request(s['fetch_url'],headers={'User-Agent':'Gomitsunagi-local-research/1.0'})
        with urllib.request.urlopen(req,timeout=30) as r:
            raw=r.read(20*1024*1024+1)
            if len(raw)>20*1024*1024: raise ValueError('source exceeds 20 MiB')
            digest=hashlib.sha256(raw).hexdigest()
            path=OUT/(s['slug']+'-'+digest[:12]+'.raw')
            path.write_bytes(raw)
            item.update(status=r.status,content_type=r.headers.get('Content-Type'),final_url=r.url,sha256=digest,bytes=len(raw),file=str(path.relative_to(ROOT)))
    except Exception as e: item.update(status='failed',error=str(e))
    return item
with concurrent.futures.ThreadPoolExecutor(max_workers=3) as pool:
    results=list(pool.map(fetch,SOURCES))
(OUT/('discovered-manifest.json' if args.catalog else 'manifest.json')).write_text(json.dumps(results,ensure_ascii=False,indent=2)+'\n')
print('取得対象',len(results),'成功',sum(r['status']==200 for r in results),'失敗',sum(r['status']!=200 for r in results))
for r in results:
    if r['status']!=200:print(r['code'],r['url'],r['error'])
