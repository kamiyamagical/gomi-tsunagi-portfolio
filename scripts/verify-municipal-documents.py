#!/usr/bin/env python3
"""Retain official linked-document inventory, including district-only PDF labels.
Discovery is not content or license approval. Research copies stay in output/.
"""
import json,pathlib,html.parser,urllib.parse,hashlib,urllib.request,datetime,concurrent.futures,argparse
ROOT=pathlib.Path(__file__).resolve().parents[1];OUT=ROOT/'output/municipal-verification';OUT.mkdir(exist_ok=True)
class Links(html.parser.HTMLParser):
 def __init__(self):super().__init__();self.href=None;self.label='';self.links=[]
 def handle_starttag(self,t,a):
  if t=='a':self.href=dict(a).get('href');self.label=''
 def handle_data(self,d):
  if self.href:self.label+=d
 def handle_endtag(self,t):
  if t=='a' and self.href:self.links.append((' '.join(self.label.split()),self.href));self.href=None
parser=argparse.ArgumentParser();parser.add_argument('--discover',action='store_true');args=parser.parse_args()
registry=json.loads((ROOT/'internal/municipal/sources.json').read_text())+json.loads((ROOT/'internal/municipal/catalog.json').read_text());sources={s['source_id']:s for s in registry}
manifest=[]
for name in ['manifest.json','discovered-manifest.json']:
 manifest+=json.loads((ROOT/'output/municipal-sources'/name).read_text())
if (OUT/'manifest.json').exists():manifest+=json.loads((OUT/'manifest.json').read_text())
requests=[];known=set()
for m in manifest:
 if m.get('status')!=200 or 'html' not in m.get('content_type',''):continue
 s=sources.get(m.get('source_id'),m)
 p=Links();p.feed((ROOT/m['file']).read_text(encoding='utf-8-sig',errors='replace'))
 for title,href in p.links:
  url=urllib.parse.urljoin(m['url'],href).split('#')[0];host=urllib.parse.urlsplit(url).hostname or ''
  if not url.startswith('https://') or not ('.city.' in host or host.startswith('www.city.')):continue
  terms=any(w in title for w in ['著作権','サイトポリシー','利用規約','ホームページについて','ホームページのご利用','免責事項','このサイトについて','サイトについて','リンクについて','ホームページ利用'])
  pdf='.pdf' in urllib.parse.urlsplit(url).path.lower() and s.get('kind')=='schedule'
  holiday='年末年始' in title and ('ごみ' in title or '資源' in title or '収集' in title)
  calendar=('カレンダー' in title or '収集日' in title) and ('ごみ' in title or '資源' in title)
  if not (terms or pdf or holiday or calendar) or url in known:continue
  known.add(url);requests.append(dict(source_id='review-'+hashlib.sha256(url.encode()).hexdigest()[:16],code=s.get('code',m.get('code')),name=s.get('name',m.get('name')),title=title,url=url,parent_url=m['url'],kind='terms' if terms else 'exception' if holiday else 'schedule'))
# Explicit primary pages found through official search.
for code,url,title in [('13116','https://www.city.toshima.lg.jp/150/kurashi/gomi/shigen/009426.html','資源の分け方と収集曜日一覧'),('13121','https://www.city.adachi.tokyo.jp/gomi/kurashi/kankyo/gomi-wakekata.html','資源・ごみの現行案内')]:
 if url not in known:requests.append(dict(source_id='review-'+hashlib.sha256(url.encode()).hexdigest()[:16],code=code,title=title,url=url,kind='schedule'))
# The link audit retains town-name-only links and alternate official hosts.
link_audit=ROOT/'docs/review/municipal_20261024/calendar-link-audit.json'
if link_audit.exists():
 for page in json.loads(link_audit.read_text()):
  for link in page['links']:
   url=link['url'];host=urllib.parse.urlsplit(url).hostname or ''
   if link['downloaded'] or url in known or not url.startswith('https://') or '.city.' not in host:continue
   known.add(url);requests.append(dict(source_id='review-'+hashlib.sha256(url.encode()).hexdigest()[:16],code=page['code'],title=link['label'],url=url,parent_url=page['page_url'],kind='schedule'))
cache={m['url']:m for m in manifest if m.get('status')==200 and (ROOT/m['file']).exists()}
def fetch(s):
 r=dict(s)
 if s['url'] in cache:
  m=cache[s['url']];r.update({k:m[k] for k in ['status','file','sha256','fetched_at','content_type'] if k in m});return r
 try:
  req=urllib.request.Request(s['url'],headers={'User-Agent':'Gomitsunagi-source-verification/1.0'})
  with urllib.request.urlopen(req,timeout=40) as response:
   raw=response.read(100*1024*1024+1)
   if len(raw)>100*1024*1024:raise ValueError('research size limit 100 MiB')
   digest=hashlib.sha256(raw).hexdigest();p=OUT/(digest+'.raw');p.write_bytes(raw)
   r.update(status=response.status,file=str(p.relative_to(ROOT)),sha256=digest,content_type=response.headers.get('Content-Type',''),fetched_at=datetime.datetime.now(datetime.timezone.utc).isoformat())
 except Exception as e:r.update(status='failed',error=str(e))
 return r
with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:results=list(pool.map(fetch,requests))
# Preserve previous discoveries so multi-pass scans never discard an origin.
old={m['url']:m for m in manifest if m.get('source_id','').startswith('review-')};old.update({m['url']:m for m in results});results=list(old.values())
(OUT/'manifest.json').write_text(json.dumps(results,ensure_ascii=False,indent=2)+'\n')
print('research sources',len(results),'success',sum(m['status']==200 for m in results))
