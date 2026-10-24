#!/usr/bin/env python3
"""Strict Chiyoda FY2026 PDF calendars: decode cells, verify every date/weekday.
Requires pdfplumber and pypdfium2. No approval; all provenance remains attached.
"""
import statistics,pdfplumber,pypdfium2,re,datetime,calendar,json,pathlib,hashlib,sys
ROOT=pathlib.Path(__file__).resolve().parents[1]
def require(condition, detail):
 if not condition:raise ValueError(str(detail))
def convert(path):
 doc=pypdfium2.PdfDocument(path);pdf=pdfplumber.open(path);result=[]
 for pi,p in enumerate(pdf.pages):
  page=doc[pi];tp=page.get_textpage();h=page.get_height();words=p.extract_words();tables=[t for t in p.find_tables() if len(t.columns)==7 and len(t.rows)>10]
  for t in tables:
   x0,y0,x1,y1=t.bbox;header=tp.get_text_bounded(x0,h-y0,x1,h-(y0-45));header=re.sub(r'\s+','',header);m=re.search(r'（(20\d{2})年）(\d+)月',header)
   if not m:raise ValueError(header)
   year,month=map(int,m.groups());ds=[w for w in words if w['text'].isdigit() and x0<=w['x0']<x1 and y0+15<w['top']<y1 and 1<=int(w['text'])<=31];tops=sorted(set(round(w['top'],1) for w in ds));dates={}
   for w in ds:
    n=int(w['text']);col=min(6,int((w['x0']-x0)/((x1-x0)/7)));date=datetime.date(year,month,n)
    require((date.weekday()+1)%7==col,dict(page=pi+1,printed_date=str(date),printed_column=['Sunday','Monday','Tuesday','Wednesday','Thursday','Friday','Saturday'][col],reason='original date and weekday disagree; do not infer a replacement'))
    require(n not in dates,(date,'duplicate'))
    top=round(w['top'],1);bottom=min(next((v-8 for v in tops if v>top+2),y1),top+statistics.median([b-a for a,b in zip(tops,tops[1:])])-8);left=x0+(x1-x0)*col/7;right=x0+(x1-x0)*(col+1)/7
    content=tp.get_text_bounded(left+1,h-bottom,right-1,h-(w['top']-1));content=re.sub(r'\s+','',content);labels=[s for s in ['不燃','蛍光管等','可燃','プラ','資源'] if s in content]
    rest=content
    for s in labels:rest=rest.replace(s,'')
    rest=re.sub(r'\d+','',rest).replace('年末休み','').replace('年始休み','')
    if rest:raise ValueError((date,content,rest))
    dates[n]=dict(date=str(date),labels=labels,page=pi+1,cell=content)
   require(sorted(dates)==list(range(1,calendar.monthrange(year,month)[1]+1)),(year,month,sorted(dates)))
   result+=list(dates.values())
 pdf.close();doc.close()
 require(len(result)==365 and len({d['date'] for d in result})==365, 'missing or duplicate dates')
 require(min(d['date'] for d in result)=='2026-04-01' and max(d['date'] for d in result)=='2027-03-31','unexpected period')
 return sorted(result,key=lambda d:d['date'])
if __name__=='__main__':
 sources=json.loads((ROOT/'internal/municipal/catalog.json').read_text());manifest=json.loads((ROOT/'output/municipal-sources/discovered-manifest.json').read_text());by={m['url']:m for m in manifest}
 out=ROOT/'output/municipal-verification/chiyoda';out.mkdir(exist_ok=True)
 summaries=[]
 for source in sources:
  if not re.search(r'/r8calender-\d+\.pdf$',source['fetch_url']):continue
  m=by[source['fetch_url']];path=ROOT/m['file'];require(hashlib.sha256(path.read_bytes()).hexdigest()==m['sha256'],'original hash mismatch')
  try:
   dates=convert(path)
   record=dict(source_id=source['source_id'],url=m['url'],sha256=m['sha256'],valid_from='2026-04-01',valid_until_exclusive='2027-04-01',dates=dates,approval='pending_visual_review')
   (out/(source['source_id']+'.json')).write_text(json.dumps(record,ensure_ascii=False,indent=2)+'\n');summaries.append({k:v for k,v in record.items() if k!='dates'});print(source['source_id'],len(dates),'days validated',flush=True)
  except Exception as e:
   (out/(source['source_id']+'.json')).unlink(missing_ok=True)
   summaries.append(dict(source_id=source['source_id'],url=m['url'],sha256=m['sha256'],approval='rejected_pending_source_review',error=str(e)));print(source['source_id'],'ERROR',str(e),flush=True)
 (out/'manifest.json').write_text(json.dumps(summaries,ensure_ascii=False,indent=2)+'\n')
 if any('error' in s for s in summaries):sys.exit(1)
