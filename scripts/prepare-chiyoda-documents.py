#!/usr/bin/env python3
"""Prepare reviewable documents ONLY from successful, hash-matched calendar audits.
This never approves a dataset. Run municipal-data stage/approve after original review.
"""
import json,pathlib,hashlib,re,pypdfium2
ROOT=pathlib.Path(__file__).resolve().parents[1]
def main():
 out=ROOT/'data/reference/municipal/chiyoda';out.mkdir(exist_ok=True)
 checks=json.loads((ROOT/'output/municipal-verification/chiyoda/manifest.json').read_text())
 sources={s['source_id']:s for s in json.loads((ROOT/'internal/municipal/catalog.json').read_text())}
 originals={m['url']:m for m in json.loads((ROOT/'output/municipal-sources/discovered-manifest.json').read_text())}
 for c in checks:
  target=out/(c['source_id']+'.json')
  if c.get('error'):target.unlink(missing_ok=True);continue
  s=sources[c['source_id']];m=originals[s['fetch_url']];raw=ROOT/m['file']
  if hashlib.sha256(raw.read_bytes()).hexdigest()!=c['sha256']:raise ValueError('original hash changed')
  audit=json.loads((ROOT/'output/municipal-verification/chiyoda'/target.name).read_text())
  if audit['sha256']!=c['sha256']:raise ValueError('audit hash mismatch')
  days=audit['dates'];number=int(re.search(r'r8calender-(\d+)',s['fetch_url']).group(1))
  pdf=pypdfium2.PdfDocument(raw);p=pdf[0];t=p.get_textpage();h=p.get_height();scope=t.get_text_bounded(469,h-138,810,h-70).replace('\r\n','／');t.close();p.close();pdf.close()
  if not scope:raise ValueError('missing geographic scope')
  rules=[]
  for label,ident,family in [('可燃','burnable','burnable'),('不燃','nonburnable','nonburnable'),('資源','resources','resource'),('プラ','plastic','plastic'),('蛍光管等','fluorescent_etc','hazardous')]:
   dates=[d['date'] for d in days if label in d['labels']]
   rules.append(dict(area_key='calendar-'+str(number),area_label='収集カレンダー'+str(number),scope_note=scope+'。集積所と住所の対応を窓口で確認。蛍光管等の排出時間は一部地域に例外あり。',category_id=ident,category_label=label,family=family,schedule=dict(kind='dates',dates=dates),locator='PDF 1–2ページ、各月の日付セル',original_text=label+'：原本の日付セルに表示された日だけを転記。地域原文：'+scope,requires_confirmation=True))
  d=dict(municipality_code='13101',source_id=s['source_id'],source_url=s['fetch_url'],parser_version='chiyoda-pdf-cells-v1',license='千代田区ホームページ利用規約（文字情報。出典・加工表示、第三者権利・別規定を除く）',license_url='https://www.city.chiyoda.lg.jp/koho/kuse/homepage/riyokiyaku/index.html',valid_from='2026-04-01',valid_until_exclusive='2027-04-01',period_status='specified',coverage_note=f'千代田区収集カレンダー{number}の全365日・5区分。千代田区の資料を加工。原本SHA256 {c["sha256"]}。画像・イラストは転載しない。町名・番地範囲は原文保持し住所自動確定はしない。年末年始を含む明示日付。全12地区のうち日付整合性合格7地区のみ。',source_rows=365,rules=rules)
  target.write_text(json.dumps(d,ensure_ascii=False,indent=2)+'\n');print(target.relative_to(ROOT))
if __name__=='__main__':main()
