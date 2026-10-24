#!/usr/bin/env python3
"""Create local per-page PDF evidence; extraction never implies approval.
Requires pypdf. Use --render SOURCE_ID --page N with pypdfium2 for visual review.
"""
import argparse,json,pathlib,hashlib
from pypdf import PdfReader
parser=argparse.ArgumentParser();parser.add_argument('--render');parser.add_argument('--page',type=int,default=1);args=parser.parse_args()
root=pathlib.Path(__file__).resolve().parents[1];out=root/'output/municipal-sources/pdf-evidence';out.mkdir(exist_ok=True)
entries=[]
for name in ['manifest.json','discovered-manifest.json']:
 entries+=json.loads((root/'output/municipal-sources'/name).read_text())
results=[]
for m in entries:
 if m.get('status')!=200:continue
 raw=root/m['file']
 if not raw.read_bytes().startswith(b'%PDF'):continue
 sid=m['source_id'];record=dict(source_id=sid,url=m['url'],sha256=m['sha256'],content_verified=False)
 try:
  assert hashlib.sha256(raw.read_bytes()).hexdigest()==m['sha256']
  reader=PdfReader(raw);pages=[]
  for i,p in enumerate(reader.pages):pages.append(dict(page=i+1,text=p.extract_text() or ''))
  record.update(pages=len(pages),pages_without_text=[p['page'] for p in pages if len(p['text'].strip())<30],reason='文字抽出結果。地域対応・日付・凡例は原ページと目視照合してから登録する。')
  (out/(sid+'.json')).write_text(json.dumps(dict(**record,page_text=pages),ensure_ascii=False,indent=2))
  if args.render==sid:
   import pypdfium2
   doc=pypdfium2.PdfDocument(raw);doc[args.page-1].render(scale=1.5).to_pil().save(out/(sid+'-page-'+str(args.page)+'.png'))
 except Exception as e:record['error']=str(e)
 results.append(record)
(out/'manifest.json').write_text(json.dumps(results,ensure_ascii=False,indent=2)+'\n')
print('PDF',len(results),'抽出失敗',sum('error' in r for r in results),'目視承認は実施しない')
