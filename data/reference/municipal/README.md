# 収集曜日CSVの変換試験用原本

2026-10-24に自治体公式サイトから取得した原本。日程の最新性・年度の確認とは分けて、CSV変換の回帰試験に使用する。これらのファイルが存在することは、確認済みデータ版としての承認を意味しない。

| ファイル | 著作者・資料 | 取得元・利用条件 | 変換時の件数 |
|---|---|---|---|
| 13102-20261024.csv | 中央区「ごみと資源の収集曜日」 | [原本](https://www.city.chuo.lg.jp/documents/984/gomitoshigen.csv)、[公開ページ](https://www.city.chuo.lg.jp/kusei/gaiyou/toukeidate/opendata.html)、[規約](https://www.city.chuo.lg.jp/documents/984/02termsofuse.pdf) | 56行、224地域・区分ルール |
| 13105-20261024.csv | 文京区「資源・ごみ収集日一覧」 | [原本](https://www.city.bunkyo.lg.jp/documents/6059/syusyubi.csv)、[公開ページ](https://www.city.bunkyo.lg.jp/b004/p006286.html)、[規約](https://www.city.bunkyo.lg.jp/documents/6060/202124163032.pdf) | 33行、132ルール |
| 13106-20261024.csv | 台東区「地域別収集曜日一覧」 | [原本](https://www.city.taito.lg.jp/kusei/online/opendata/koutu/gomibunbetuitiran.files/tiikibetusyuusyuuyoubiitiran.csv)、[公開ページ](https://www.city.taito.lg.jp/kusei/online/opendata/koutu/gomibunbetuitiran.html)、[利用条件](https://www.city.taito.lg.jp/kusei/online/opendata/about/opd.html) | 39行、117ルール |
| 13112-20261024.csv | 世田谷区「資源・ごみ収集曜日一覧」 | [原本](https://www.city.setagaya.lg.jp/documents/416/27-08-26.csv)、[公開ページ](https://www.city.setagaya.lg.jp/02241/416.html)、[規約](https://www.city.setagaya.lg.jp/01000/5451.html) | 118行、472ルール |

いずれも [クリエイティブ・コモンズ 表示4.0国際](https://creativecommons.org/licenses/by/4.0/deed.ja) の下で提供されている対象CSV。上表の各資料名・自治体名・出典とライセンスを、CSVおよび対応する加工データのクレジットとする。CSVの保存版は原本のまま。対応する `*-reviewed.json` はごみつなぎが各自治体のCSVを加工し、表記と日程を共通形式にしたデータで、原文と行位置を保持する。

### クレジット（加工データ）

`*-reviewed.json` は、以下の著作物を改変して利用しています。いずれも[クリエイティブ・コモンズ・ライセンス 表示4.0国際](https://creativecommons.org/licenses/by/4.0/deed.ja)で提供されています。

- ごみと資源の収集曜日、中央区
- 資源・ごみ収集日一覧、文京区
- 地域別収集曜日一覧、台東区
- 資源・ごみ収集曜日一覧、世田谷区

加工はごみつなぎが行ったもので、各区が作成・承認・推奨したものではありません。

台東区の掲載ページで収集曜日CSVの公開日は2022-03-29。ページ全体の更新日を、このファイルの更新日とみなさない。各CSVと現行カレンダー、年末年始、建物例外との照合は未完了。

`*-reviewed.json` は原本の行数・列対応・日程式・利用条件を照合した変換結果。対象期間の記載がないため `period_status: not_stated` とし、現在の日程を確定する候補には使用しない。台東区のCSVには現在のプラスチック回収区分が独立列として含まれない点も残る。

## 千代田区の確認済み補完データ

`chiyoda/` の7ファイルは公式2026年度カレンダー1〜6・9を加工した明示日付のDocument。各365日、5区分、対象期間 `[2026-04-01, 2027-04-01)`。原本SHA256、PDFページ、地域原文、加工表示、文字情報の利用規約URLを保持する。出典は千代田区「資源とごみの収集カレンダー（令和8年度版）」の各地区PDF（各ファイルの `source_url`）。ごみつなぎが日付・収集区分・対象地域のテキスト情報を抽出・加工した。適用条件は[千代田区ホームページ利用規約](https://www.city.chiyoda.lg.jp/koho/kuse/homepage/riyokiyaku/index.html)。区の規約で別扱いの写真・イラスト等は使用するデータに含めていない。

**出典・加工の表示：** 「資源とごみの収集カレンダー（令和8年度版）」（千代田区）を加工して作成。原本PDFのURLは各ファイルの `source_url` に記載。千代田区が作成・承認したデータではない。2026-12-31に規約を再確認し、出典と加工の表示を条件に、複製・公衆送信・翻案が認められていることを確認した（写真・イラスト等と第三者の権利がある部分は対象外）。

元の12地区のうち、7・8・10・11・12には日付と曜日の不整合があり、推測による補完はしない。全住所や全建物の対応を保証するデータではない。検査手順と保留箇所は `docs/review/municipal_20261024/pdf-verification.md` を参照。
