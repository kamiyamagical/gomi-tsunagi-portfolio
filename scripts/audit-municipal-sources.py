#!/usr/bin/env python3
"""Reproduce source coverage from retained original hashes; never approve data.
Run after fetch-municipal-sources.py and building cmd/municipal-data.
"""
import argparse,collections,datetime,hashlib,json,pathlib,subprocess
parser=argparse.ArgumentParser();parser.add_argument('--converter',required=True);args=parser.parse_args()
root=pathlib.Path(__file__).resolve().parents[1]
load=lambda p:json.loads((root/p).read_text())
sources=load('internal/municipal/sources.json')+load('internal/municipal/catalog.json')
manifest=load('output/municipal-sources/manifest.json')+load('output/municipal-sources/discovered-manifest.json')
byurl={m['url']:m for m in manifest};result=[]
for s in sources:
 m=byurl.get(s['fetch_url'],{});r=dict(source_id=s['source_id'],code=s['code'],name=s['name'],kind=s['kind'],title=s.get('title',''),source_url=s['source_url'],fetch_url=s['fetch_url'],adapter=s['adapter'],fetched_at=m.get('fetched_at'),http_status=m.get('status','not_fetched'),sha256=m.get('sha256'),license_status=s['license_status'],content_review_status=s.get('review_status','pending'),content_checked_at=s.get('content_checked_at'),reviewer=s.get('reviewer'),period_status=s.get('period_status','not_stated'),unknowns=s.get('unknowns',[]))
 if m.get('status')!=200:r.update(conversion_status='unavailable',reason=m.get('error','取得記録なし'))
 else:
  raw=root/m['file'];assert hashlib.sha256(raw.read_bytes()).hexdigest()==m['sha256']
  if s['adapter'] in ('csv','chuo_csv','html'):
   p=subprocess.run([args.converter,'-action','prepare','-source',s['source_id'],'-original',str(raw)],cwd=root,capture_output=True,text=True)
   if p.returncode:r.update(conversion_status='failed',reason=p.stderr.strip())
   else:
    d=json.loads(p.stdout);r.update(conversion_status='pending_review',source_rows=d['source_rows'],rule_count=len(d['rules']),issues=d.get('issues',[]),categories=sorted({x['category_label'] for x in d['rules']}))
  else:r.update(conversion_status='manual_review',reason='原本取得済み。表・地図・PDFの地域対応と二次利用条件を個別に照合する必要がある。' if s['kind']=='schedule' else '案内文書の参照元。制度条件・分別を日程に自動変換しない。')
 result.append(r)
out=root/'docs/review/municipal_20261024';out.mkdir(exist_ok=True)
(out/'source-audit.json').write_text(json.dumps(result,ensure_ascii=False,indent=2)+'\n')
lines=['# 公式資料の取得・変換監査（2026-10-24）','','この台帳の変換件数は有効化件数ではない。同じ地域をCSVとHTMLで重複参照する場合があるため、件数を足して地域網羅率にはしない。日程資料・分別案内・支援制度は別の取込元として監視する。原本はローカルの output/municipal-sources にハッシュ付きで保持。','','| 区 | 取得成功 / 台帳資料 | 変換可能資料 / 元行 / ルール | 変換問題 | 支援案内取得 |','|---|---:|---:|---:|---:|']
for m in load('internal/municipal/sources.json'):
 rows=[r for r in result if r['code']==m['code']];converted=[r for r in rows if 'rule_count' in r];support=[r for r in rows if r['kind']=='support' and r['http_status']==200]
 lines.append('| %s | %d / %d | %d / %d / %d | %d | %d |'%(m['name'],sum(r['http_status']==200 for r in rows),len(rows),len(converted),sum(r['source_rows'] for r in converted),sum(r['rule_count'] for r in converted),sum(len(r.get('issues',[])) for r in converted),len(support)))
lines+=['','## 確認できなかった項目と理由','']
for r in result:
 if r['http_status']!=200:lines.append('- [%s：%s](%s)：%s'%(r['name'],r['title'],r['fetch_url'],r['reason']))
 if r.get('issues'):lines+=['','### '+r['name']+' / '+r['source_id'],'']+['- '+x for x in r['issues']]
lines+=['','## 共通の保留理由','','- 公式ページであっても、配布物に適用される二次利用条件が未確認の資料は未承認。','- 年度や終了日が原本に明記されていない資料に有効期間を推測で補っていない。','- PDF・地図の全地区・全区分の突合、年末年始の振替、集積所・建物例外は未完了の資料がある。機械抽出した文字列だけでは承認しない。','- 足立区の支援制度案内、荒川区の取得可能な現行支援案内、板橋区の清掃事務所による訪問収集制度の確定は未了。板橋区の掲載リンクは住民主体の生活援助であり、清掃事務所の収集制度と同一扱いしない。','- 全区の業務試験は本人との個別合意を用いたアプリ動作試験。公式日程の全地域網羅・全資料の内容検証を証明するものではない。','']
(out/'source-audit.md').write_text('\n'.join(lines))
print('資料',len(result),'取得成功',sum(r['http_status']==200 for r in result),'変換成功',sum('rule_count' in r for r in result))
