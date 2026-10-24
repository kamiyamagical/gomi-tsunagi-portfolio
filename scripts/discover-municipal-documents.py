#!/usr/bin/env python3
"""Inventory official links without treating discovery as content approval."""
import html.parser,json,hashlib,pathlib,urllib.parse,re
class Links(html.parser.HTMLParser):
 def __init__(self):super().__init__();self.links=[];self.href=None;self.text=''
 def handle_starttag(self,t,a):
  if t=='a':self.href=dict(a).get('href');self.text=''
 def handle_data(self,d):
  if self.href:self.text+=d
 def handle_endtag(self,t):
  if t=='a' and self.href:self.links.append((' '.join(self.text.split()),self.href));self.href=None
registry=json.load(open('internal/municipal/sources.json'))
known={s['fetch_url'] for s in registry};catalog=[]
manifest=json.load(open('output/municipal-sources/manifest.json'))
extra=pathlib.Path('output/municipal-sources/discovered-manifest.json')
if extra.exists():manifest+=json.loads(extra.read_text())
for entry in manifest:
 if entry.get('status')!=200 or 'html' not in entry.get('content_type',''):continue
 m=next(x for x in registry if x['code']==entry['code'])
 p=Links();p.feed(pathlib.Path(entry['file']).read_text(encoding='utf-8-sig'))
 for title,href in p.links:
  if href.startswith('#'):continue
  url=urllib.parse.urljoin(entry['url'],href).split('#')[0];host=urllib.parse.urlsplit(url).hostname or ''
  if not (host.startswith('www.city.') or host.startswith('files.city.')) or not url.startswith('https://'):continue
  if url in known:continue
  if any(t in title for t in ['イベント','粗大','収集できない','許可業者','収集運搬','後期高齢']):continue
  if not any(t in title for t in ['収集日','収集曜日','収集カレンダー','地域別','カレンダー[PDF]','カレンダーNo.','資源とごみの','ごみと資源の','訪問収集','ふれあい収集','著作権','利用規約','分別一覧','分別ガイド','資源回収日','の地域にお住まい','ごみ分別','パンフレット','収集・資源回収一覧']):continue
  kind='support' if any(t in title for t in ['訪問','ふれあい']) else 'terms' if any(t in title for t in ['規約','著作権']) else 'sorting' if any(t in title for t in ['分け方','出し方','分別']) else 'schedule'
  known.add(url);catalog.append(dict(code=m['code'],name=m['name'],slug=m['slug'],source_id=m['slug']+'-ref-'+hashlib.sha256(url.encode()).hexdigest()[:12],source_url=url,fetch_url=url,parent_url=entry['url'],title=title,adapter='reviewed_json',kind=kind,review_status='pending',license_status='unverified',period_status='not_stated',unknowns=['原本の内容・対象期間と地域範囲の照合待ち','この配布物に適用される二次利用条件の確認待ち']))
curated=pathlib.Path('internal/municipal/curated.json')
if curated.exists():
 for source in json.loads(curated.read_text()):
  if source['fetch_url'] not in known:catalog.append(source);known.add(source['fetch_url'])
overrides=pathlib.Path('internal/municipal/source-overrides.json')
if overrides.exists():
 settings=json.loads(overrides.read_text())
 for source in catalog:source.update(settings.get(source['source_id'],{}))
pathlib.Path('internal/municipal/catalog.json').write_text(json.dumps(catalog,ensure_ascii=False,indent=2)+'\n')
for m in registry:
 items=[x for x in catalog if x['code']==m['code']];print(m['code'],m['name'],len(items),[(x['title'][:25],x['fetch_url']) for x in items[:3]])
