> 追記（2026-10-24）：最新の資料別件数・原本ハッシュ・取得失敗・変換問題は [取得・変換監査](municipal_20261024/source-audit.md) と [機械可読台帳](municipal_20261024/source-audit.json) を参照。以下は初回調査時点の記録であり、最新状態ではない。

# 23区の出典と検証状況

2026-10-24時点。23区の起点URLからHTTP 200で原本を取得した。HTTP成功はリンク先の全ファイルの取得、現行年度との一致、全住所の網羅を意味しない。取得時刻・SHA-256・ファイルサイズは [取得記録](municipal_20261024/fetch_manifest.json)、起点台帳は [sources.json](../../internal/municipal/sources.json) を参照。

| 区 | 参照元 | 取込方式 | 変換結果 | 二次利用条件 | 日程データ版 |
|---|---|---|---|---|---|
| 13101 千代田区 | [公式資料](https://www.city.chiyoda.lg.jp/koho/kurashi/gomi/wakekata/index.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13102 中央区 | [公式資料](https://www.city.chuo.lg.jp/kusei/gaiyou/toukeidate/opendata.html) | chuo_csv | 56行 → 224ルール候補 / 要確認 0件 | CSVのCC BY 4.0確認済み | 未承認 |
| 13103 港区 | [公式資料](https://www.city.minato.tokyo.jp/unei/kuse/kocho/faq/gomi/009.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13104 新宿区 | [公式資料](https://www.city.shinjuku.lg.jp/seikatsu/file09_01_00001.html) | reviewed_json | 171行 → 499ルール候補 / 要確認 20件 | 未確認 | 未承認 |
| 13105 文京区 | [公式資料](https://www.city.bunkyo.lg.jp/b004/p006286.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13106 台東区 | [公式資料](https://www.city.taito.lg.jp/kusei/online/opendata/koutu/gomibunbetuitiran.html) | reviewed_json | 39行 → 117ルール候補 / 要確認 0件 | CSVのCC BY 4.0確認済み | 未承認 |
| 13107 墨田区 | [公式資料](https://www.city.sumida.lg.jp/kuseijoho/sumida_info/opendata/opendata_ichiran/gomirecycle_data/bunbetu_data.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13108 江東区 | [公式資料](https://www.city.koto.lg.jp/388010/kurashi/gomi/kate/43735.html) | reviewed_json | 58行 → 174ルール候補 / 要確認 58件 | 未確認 | 未承認 |
| 13109 品川区 | [公式資料](https://www.city.shinagawa.tokyo.jp/kurashi/gomi/1009407/index.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13110 目黒区 | [公式資料](https://www.city.meguro.tokyo.jp/seisou/kurashi/gomi/youbiichiran.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13111 大田区 | [公式資料](https://www.city.ota.tokyo.jp/seikatsu/gomi/shigentogomi/gomishigen.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13112 世田谷区 | [公式資料](https://www.city.setagaya.lg.jp/02241/416.html) | reviewed_json | 118行 → 472ルール候補 / 要確認 0件 | CSVのCC BY 4.0確認済み | 未承認 |
| 13113 渋谷区 | [公式資料](https://www.city.shibuya.tokyo.jp/kurashi/gomi/kateigomi/gomid.html) | reviewed_json | 64行 → 192ルール候補 / 要確認 3件 | 未確認 | 未承認 |
| 13114 中野区 | [公式資料](https://www.city.tokyo-nakano.lg.jp/kurashi/gomi/syusyuyobi/nakanoku.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13115 杉並区 | [公式資料](https://www.city.suginami.tokyo.jp/s104/713.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13116 豊島区 | [公式資料](https://www.city.toshima.lg.jp/150/kurashi/gomi/shigen/2303021832.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13117 北区 | [公式資料](https://www.city.kita.lg.jp/living/bins/1002013/1002014.html) | reviewed_json | 136行 → 538ルール候補 / 要確認 6件 | 未確認 | 未承認 |
| 13118 荒川区 | [公式資料](https://www.city.arakawa.tokyo.jp/documents/735/2026-2.pdf) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13119 板橋区 | [公式資料](https://www.city.itabashi.tokyo.jp/tetsuduki/gomi/kaishu/index.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13120 練馬区 | [公式資料](https://www.city.nerima.tokyo.jp/kurashi/gomi/wakekata/ichiran/index.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13121 足立区 | [公式資料](https://www.city.adachi.tokyo.jp/seso/documents/gomidashi.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13122 葛飾区 | [公式資料](https://www.city.katsushika.lg.jp/kurashi/1000048/1001535/1001643.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |
| 13123 江戸川区 | [公式資料](https://www.city.edogawa.tokyo.jp/e025/kurashi/gomi_recycle/kategomi/yobihyo.html) | reviewed_json | 変換未実施 | 未確認 | 未承認 |

## 確認済み事項

- 中央・台東・世田谷の対象CSVは公開ページでCC BY 4.0を確認した。原本・クレジットは `data/reference/municipal/`。変換件数を固定した回帰試験を追加。
- 江東のCSVは隔週基準日が不足する。基準日なしの不燃区分は変換対象から外し、欠落をissuesに残す。年度PDFの2026年4月の各地区日付を目視確認したが、CSVの区分表記と現行PDFの表記、年末年始の扱い、利用条件の照合は未完了。
- 荒川の起点PDFは2026年度の一部地区だけの資料。1ページを画像で確認した。全地区を網羅する資料として扱わない。
- 新宿・渋谷・北のHTMLは列位置・結合セルを解析する候補変換処理を追加。行やセルの解釈ができない場合は原文とissuesを残す。集計した「行」は実住所数ではない。
- 台東の収集曜日CSVの公開日は2022-03-29。掲載ページの2025-07-09という更新日をCSV自体の更新日とみなさない。

## 有効化前に残る作業

1. 各区の現行日程の全地域・区分・対象期間・除外範囲を原本と照合する。HTML候補のissuesには見出し・関連表も混在するため、件数をそのまま地域欠落数にしない。
2. 残りの区のCSVアダプター、地区別HTML/PDF、年度別例外を追加する。番地・団地・集積所の範囲は原文を維持する。
3. 分別案内、訪問収集制度、問い合わせ先を収集日程とは別資料として台帳化する。現在のsorting_source_url/support_source_urlは未確定。
4. 年末年始の未発表範囲、資料間の不一致を明示し、対象期間を推測で埋めない。
5. 確認者・確認日・利用条件・期間・網羅状況を記入したDocument JSONをstageし、原本との照合後にapproveする。現時点で承認済みの実資料Documentは0件。

ローカルの取得原本と候補JSONは `output/municipal-sources/`。利用条件未確認のページを配布物に自動転載しないためGit対象外。再取得は `python3 scripts/fetch-municipal-sources.py`。起点ページだけではリンク先の年度PDF更新を検知できない区があり、今後、個々の配布ファイルを独立した取込元として追加する必要がある。
