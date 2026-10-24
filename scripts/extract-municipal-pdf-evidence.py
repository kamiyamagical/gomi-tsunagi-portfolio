#!/usr/bin/env python3
"""PDFium text evidence with source/page/hash and explicit decoding diagnostics.
This command never creates an approved schedule or invents a date interval.
"""
import json,pathlib,re,argparse
import pypdfium2
ROOT=pathlib.Path(__file__).resolve().parents[1];OUT=ROOT/'output/municipal-verification/pdf';OUT.mkdir(exist_ok=True)
p=argparse.ArgumentParser();p.add_argument('--render');p.add_argument('--page',type=int,default=1);a=p.parse_args()
ms=[]
for f in ['output/municipal-sources/manifest.json','output/municipal-sources/discovered-manifest.json','output/municipal-verification/manifest.json']:
 ms+=json.loads((ROOT/f).read_text())
seen=set();results=[]
for m in ms:
 if m.get('status')!=200 or m.get('sha256') in seen:continue
 raw=ROOT/m['file']
 if raw.read_bytes()[:4]!=b'%PDF':continue
 seen.add(m['sha256']);target=OUT/(m['sha256']+'.json')
 if target.exists():d=json.loads(target.read_text())
 else:
  try:
   doc=pypdfium2.PdfDocument(raw);pages=[]
   for i in range(len(doc)):
    page=doc[i];tp=page.get_textpage();text=tp.get_text_range();bad=sum(0x900<=ord(c)<=0x17ff for c in text)
    pages.append(dict(page=i+1,text=text,encoding_suspect=bad>20,characters=len(text),page_width=page.get_width(),page_height=page.get_height()))
    tp.close();page.close()
   doc.close();d=dict(sha256=m['sha256'],url=m['url'],pages=pages,approval='unreviewed');target.write_text(json.dumps(d,ensure_ascii=False,indent=2))
  except Exception as e:d=dict(sha256=m['sha256'],url=m['url'],error=str(e),pages=[])
 if a.render==m['source_id']:
  doc=pypdfium2.PdfDocument(raw);doc[a.page-1].render(scale=1.7).to_pil().save(OUT/(m['source_id']+'-'+str(a.page)+'.png'));doc.close()
 lines=[]
 for page in d['pages']:
  lines += [dict(page=page['page'],text=line.strip()) for line in page['text'].splitlines() if any(t in line for t in ['年末','年始','休み','休止','一部','除く','除き','異な','別途','集積所','2026','2027','令和8','令和９','令和８','令和9','５回','5回'])]
 results.append(dict(source_id=m['source_id'],code=m['code'],url=m['url'],sha256=m['sha256'],pages=len(d['pages']),suspect_pages=[x['page'] for x in d['pages'] if x['encoding_suspect']],empty_pages=[x['page'] for x in d['pages'] if x['characters']<30],evidence=str(target.relative_to(ROOT)),signals=lines,error=d.get('error')))
(OUT/'manifest.json').write_text(json.dumps(results,ensure_ascii=False,indent=2)+'\n')
print('unique PDFs',len(results),'pages',sum(x['pages'] for x in results),'encoding suspect',sum(bool(x['suspect_pages']) for x in results))
