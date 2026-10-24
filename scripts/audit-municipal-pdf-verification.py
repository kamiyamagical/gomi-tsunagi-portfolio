#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Export metadata-only evidence; extraction and keyword hits never mean approval."""
import json,pathlib,collections
ROOT=pathlib.Path(__file__).resolve().parents[1];OUT=ROOT/'docs/review/municipal_20261024'
def read(p):return json.loads((ROOT/p).read_text())
pdfs=read('output/municipal-verification/pdf/manifest.json');research=read('output/municipal-verification/manifest.json');decisions=read('docs/review/municipal_20261024/verification-decisions.json');checks=read('output/municipal-verification/chiyoda/manifest.json')
all_sources=read('output/municipal-sources/manifest.json')+read('output/municipal-sources/discovered-manifest.json')+research
by_hash=collections.defaultdict(list)
for m in all_sources:
 if m.get('sha256'):by_hash[m['sha256']].append(m)
rows=[]
for p in pdfs:
 aliases={m['url']:m for m in by_hash[p['sha256']]}
 rows.append(dict(source_id=p['source_id'],code=p['code'],url=p['url'],sha256=p['sha256'],pages=p['pages'],encoding_review_pages=p['suspect_pages'],low_text_pages=p['empty_pages'],extraction_error=p.get('error'),origin_urls=sorted(aliases),year_end_mention_pages=sorted({s['page'] for s in p['signals'] if '年末' in s['text'] or '年始' in s['text']}),exception_mention_pages=sorted({s['page'] for s in p['signals'] if any(k in s['text'] for k in ['一部','除く','異な','別途','集積所'])}),content_review='date_integrity_passed_visual_scope_and_yearend_reviewed' if any(c['source_id']==p['source_id'] and not c.get('error') for c in checks) else 'not_approved'))
(OUT/'pdf-inventory.json').write_text(json.dumps(dict(checked_at='2026-10-24',scope='Discovery corpus includes old editions, translations, guides and duplicates. Counts are NOT district coverage.',documents=rows,chiyoda_date_checks=checks),ensure_ascii=False,indent=2)+'\n')
link_pages=read('docs/review/municipal_20261024/calendar-link-audit.json')
lines=['# PDF・利用条件・年末年始の追加検証（2026-10-24）','',f'調査取得 {len(research)} URL（成功 {sum(m.get("status")==200 for m in research)}）。原本ハッシュで重複除去したPDF {len(rows)}件・{sum(x["pages"] for x in rows)}ページを機械検査した。これは全地区照合・全ページ目視確認の完了件数ではない。旧年度、外国語版、分別ガイド等を含む。',
 '',
 f'対象の掲載ページ {len(link_pages)}件にあるPDFリンク {sum(p["labelled_links"] for p in link_pages)}件を照合し、未取得リンク {sum(not l["downloaded"] for p in link_pages for l in p["links"])}件。町名リンクと同一PDFの対応も [リンク台帳](calendar-link-audit.json) に保持した。この51ページが区の全公開ページを尽くすという意味ではない。',
 '',
 '文字量・文字コードの要確認フラグは言語による誤検出を含む。自動抽出成功、年末年始という語の存在、掲載ページの更新日は、収集日・対象期間・二次利用許諾の確定根拠にしない。','', '## 千代田区12地区の照合','', '原本の全日付・曜日位置・月内日付の完全性・重複・全365日・区分文字を検査。地域見出しと年末年始は原ページをレンダリングして照合した。7地区（1〜6・9）は35ルールを作成・ローカルDBで承認。対象期間は `[2026-04-01, 2027-04-01)`。原本の文字情報を加工し、画像は再配布しない。番地・奇偶・除外条件を保持し、世帯の地域確定は窓口で行う。',
 '',
 '5地区（7・8・10・11・12）は原本の日付と曜日位置が不整合のため、承認・補正をしない。確認した原ページでも同じ数字が印字されている。これは単なるOCR結果の誤りとしては解消できない。最初に検出した箇所は次のとおり。','', '| 地区 | 確認した原本の記載 | 処理 |','|---|---|---|','| 7 | 2026年7月の月曜日欄が8、同週の水曜日も8 | 保留 |','| 8 | 2026年8月の木曜日欄が4、同週の火曜日も4 | 保留 |','| 10 | 2026年8月の金曜日欄が26、同週の水曜日も26 | 保留 |','| 11 | 2026年4月の土曜日欄が16、同週の木曜日も16 | 保留 |','| 12 | 2026年6月の土曜日欄が19、同週の金曜日も19 | 保留 |','', '修正版原本または区の確認根拠が必要。日付が誤っていると推測して正しい暦へ置換しない。検査は資料ごとに最初の不整合で停止するため、これが全不整合箇所とは断定しない。原本URL・SHA256・検査結果は [PDF台帳](pdf-inventory.json) に記録。',
 '',
 '## 区別の確認結果',
 '',
 '| 区 | 取得PDF数（地域数ではない） | 機械検査ページ | 全地区照合 |','|---|---:|---:|---|']
for d in decisions:
 ps=[p for p in rows if p['code']==d['code']];lines.append(f'| {d["name"]} | {len(ps)} | {sum(p["pages"] for p in ps)} | '+('7/12地区の日付整合性合格、5地区保留' if d['code']=='13101' else '未完了')+' |')
for d in decisions:
 lines+=['',f'### {d["name"]}',
 '',
 '- 利用条件：'+d['license_assessment']+(' [確認先]('+d['policy_url']+')' if d['policy_url'] else ''),'- 対象期間：'+d['period_assessment'],'- 年末年始：'+d['year_end_assessment'],'- 地域・建物等：'+d['exception_assessment']]
lines+=['','## 外部の確認が必要なものと、実装側の残件','', '- 外部確認：原本の日付不整合、二次利用許諾の対象範囲、未特定の当該年末年始告知、公開表に載らない建物・集積所の個別案内。前年の情報・一般FAQ・住所の文字列だけでは確定しない。','- 実装側の残件：千代田区以外のPDFの全地区・全日付変換と原ページ照合、資料間の完全な地域対応、確認済み例外の統合。許諾待ちと実装未完了を混同しない。','- 実機確認以外の作業も残っているため、23区計画全体を完了とはしない。','', '## 再実行','', '1. `scripts/verify-municipal-documents.py` で既存マニフェストの公式リンクを探索・取得（研究用100MiB上限。アプリの日次ジョブ20MiB上限とは別）。','2. `scripts/extract-municipal-pdf-evidence.py` でPDFiumのページ・ハッシュ・文字診断を作成。','3. `scripts/convert-chiyoda-pdf.py` で全12地区を検査。不整合が1件でもあれば終了コード1。失敗した資料の古い成功JSONは削除する。','4. `scripts/prepare-chiyoda-documents.py` は合格原本のハッシュを再照合し、レビュー用JSONだけを生成。承認は行わない。','5. 原本確認後、既存管理コマンドでstage/approve。確認日・確認者・対象期間・利用条件を記録する。','6. `scripts/audit-municipal-pdf-verification.py` で本台帳を再生成。','', '原本・ページ画像・全文抽出は `output/municipal-verification/` のローカル検証用。一般資料の許諾を一括で取得したとは扱わない。']
(OUT/'pdf-verification.md').write_text('\n'.join(lines)+'\n')
print(len(rows),'PDF metadata exported')
