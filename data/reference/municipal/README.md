# 収集曜日CSVの変換試験用原本

2026-10-24に自治体公式サイトから取得した原本。日程の最新性・年度の確認とは分けて、CSV変換の回帰試験に使用する。これらのファイルが存在することは、確認済みデータ版としての承認を意味しない。

| ファイル | 著作者・資料 | 取得元・利用条件 | 変換時の件数 |
|---|---|---|---|
| 13102-20261024.csv | 中央区「ごみと資源の収集曜日」 | [原本](https://www.city.chuo.lg.jp/documents/984/gomitoshigen.csv)、[公開ページ](https://www.city.chuo.lg.jp/kusei/gaiyou/toukeidate/opendata.html)、[規約](https://www.city.chuo.lg.jp/documents/984/02termsofuse.pdf) | 56行、224地域・区分ルール |
| 13105-20261024.csv | 文京区「資源・ごみ収集日一覧」 | [原本](https://www.city.bunkyo.lg.jp/documents/6059/syusyubi.csv)、[公開ページ・条件](https://www.city.bunkyo.lg.jp/b004/p006286.html) | 33行、132ルール |
| 13106-20261024.csv | 台東区「地域別収集曜日一覧」 | [原本](https://www.city.taito.lg.jp/kusei/online/opendata/koutu/gomibunbetuitiran.files/tiikibetusyuusyuuyoubiitiran.csv)、[公開ページ・条件](https://www.city.taito.lg.jp/kusei/online/opendata/koutu/gomibunbetuitiran.html) | 39行、117ルール |
| 13112-20261024.csv | 世田谷区「資源・ごみ収集曜日一覧」 | [原本](https://www.city.setagaya.lg.jp/documents/416/27-08-26.csv)、[公開ページ](https://www.city.setagaya.lg.jp/02241/416.html)、[規約](https://www.city.setagaya.lg.jp/01000/5451.html) | 118行、472ルール |

いずれも [クリエイティブ・コモンズ 表示4.0国際](https://creativecommons.org/licenses/by/4.0/deed.ja) の下で提供されている対象CSV。原本ファイルは改変していない。本アプリの変換処理は上記著作物を改変して利用する。変換後は表記・日程を共通形式にし、原文と行位置を保持する。自治体が本アプリを採用・承認していることを意味しない。

台東区の掲載ページで収集曜日CSVの公開日は2022-03-29。ページ全体の更新日を、このファイルの更新日とみなさない。各CSVと現行カレンダー、年末年始、建物例外との照合は未完了。

`*-reviewed.json` は原本の行数・列対応・日程式・利用条件を照合した変換結果。対象期間の記載がないため `period_status: not_stated` とし、現在の日程を確定する候補には使用しない。台東区のCSVには現在のプラスチック回収区分が独立列として含まれない点も残る。

## 千代田区の確認済み補完データ

`chiyoda/` の7ファイルは公式2026年度カレンダー1〜6・9を加工した明示日付のDocument。各365日、5区分、対象期間 `[2026-04-01, 2027-04-01)`。原本SHA256、PDFページ、地域原文、加工表示、文字情報の利用規約URLを保持する。原本PDF画像はここへ転載しない。

元の12地区のうち、7・8・10・11・12には日付と曜日の不整合があり、推測による補完はしない。全住所や全建物の対応を保証するデータではない。検査手順と保留箇所は `docs/review/municipal_20261024/pdf-verification.md` を参照。
