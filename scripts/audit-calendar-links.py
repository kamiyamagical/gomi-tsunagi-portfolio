#!/usr/bin/env python3
"""Audit all labelled PDF links on downloaded schedule pages, preserving aliases.
A successful link check is NOT a district/day/category content review.
"""
import json,pathlib,html.parser,urllib.parse,collections
ROOT=pathlib.Path(__file__).resolve().parents[1]
class Links(html.parser.HTMLParser):
 def __init__(self):super().__init__();self.href=None;self.parts=[];self.items=[]
 def handle_starttag(self,tag,attrs):
  if tag=='a':self.href=dict(attrs).get('href');self.parts=[]
 def handle_data(self,data):
  if self.href:self.parts.append(data)
 def handle_endtag(self,tag):
  if tag=='a' and self.href:self.items.append((' '.join(''.join(self.parts).split()),self.href));self.href=None
manifests=[]
for name in ['output/municipal-sources/manifest.json','output/municipal-sources/discovered-manifest.json','output/municipal-verification/manifest.json']:manifests+=json.loads((ROOT/name).read_text())
by_url={m['url']:m for m in manifests if m.get('status')==200};registry=json.loads((ROOT/'internal/municipal/sources.json').read_text())+json.loads((ROOT/'internal/municipal/catalog.json').read_text());sources={s['fetch_url']:s for s in registry};pages=[]
for url,m in by_url.items():
 s=sources.get(url,m)
 if s.get('kind')!='schedule' or 'html' not in m.get('content_type',''):continue
 p=Links();p.feed((ROOT/m['file']).read_text(encoding='utf-8-sig',errors='replace'));links=[]
 for label,href in p.items:
  target=urllib.parse.urljoin(url,href).split('#')[0]
  if not urllib.parse.urlparse(target).path.lower().endswith('.pdf'):continue
  original=by_url.get(target,{})
  links.append(dict(label=label,url=target,downloaded=bool(original),sha256=original.get('sha256')))
 if links:pages.append(dict(code=s['code'],page_url=url,page_sha256=m['sha256'],labelled_links=len(links),unique_urls=len({l['url'] for l in links}),all_links_downloaded=all(l['downloaded'] for l in links),links=links,content_review='pending'))
out=ROOT/'docs/review/municipal_20261024/calendar-link-audit.json';out.write_text(json.dumps(pages,ensure_ascii=False,indent=2)+'\n')
print('pages',len(pages),'links',sum(p['labelled_links'] for p in pages),'unresolved',sum(not l['downloaded'] for p in pages for l in p['links']))
for p in pages:
 if '2026calender' in p['page_url']:print('Adachi',p['labelled_links'],p['unique_urls'],p['all_links_downloaded'])
