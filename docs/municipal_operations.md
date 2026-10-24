# 23区対応のローカル実証手順

現在の実装は、区ごとの権限・世帯登録・合意計画・訪問業務を試せるローカル実証版。公式日程の全23区検証は未完了。データの状態は [出典と検証状況](review/municipal_sources_20261024.md) を参照する。

## 独立したデモの起動

Docker、Go 1.27以上、Node.js 24系、npm、makeが必要。初回はリポジトリのルートで `make frontend-install` を実行する。既存の開発用DBとは別のDB名・ポート・ボリュームを使う。

```sh
make municipal-demo-setup
make municipal-demo
```

- URL: http://127.0.0.1:8082/login
- DB: `gomi_support_municipal_demo`、ポート13317
- アカウント: `metro-desk`（全23区窓口）、`metro-field`（全23区現場）、`metro-supporter`（個別に許可された世帯のみ）、`chuo-desk`（中央区のみ）
- ランダム生成したパスワード: `output/municipal-demo-credentials.txt`。権限0600、Git対象外。既存アカウントのパスワードは再セットアップで変更しない。
- 各区2世帯は実証用データ。曜日は機能確認用の個別合意で、自治体の実収集曜日を示さない。
- 停止: アプリを終了し `make municipal-demo-stop`。DBボリュームは保持する。

窓口ホームから世帯登録、世帯詳細から支援計画追加・変更、公開資料の確認状況へ進む。公開資料が未確認の場合も、明示した個別合意を根拠付きで登録できる。未確認資料を「確認済み公開ルール」として選択することはできない。

## 計画変更

開始日は日本時間で翌日以降。保存前に追加日、変更・取消する訪問IDを表示する。追加予定の生成範囲は現在から28日間で、それより先は毎日の生成ジョブで補完する。既に存在する未来訪問は28日より先も変更対象を照合する。

同日・同区分の訪問IDは維持し、不要な訪問は取消状態で保持する。変更が必要な訪問に報告・休止・関連記録がある場合は一括変更を拒否する。過去・当日の予定や実績は書き換えない。入力変更後はプレビューをやり直す。競合時は最新データを読み直す。

## 公開資料の管理コマンド

専用デモDBを使う場合は `sh scripts/municipal-demo.sh data` に続けて引数を渡す。通常の `go run ./cmd/municipal-data` は `.env` のDBを使用するので接続先を確認する。

```sh
sh scripts/municipal-demo.sh data -action refresh
sh scripts/municipal-demo.sh data -action status

go run ./cmd/municipal-data -action convert-csv \
  -municipality 13106 -original data/reference/municipal/13106-20261024.csv \
  > output/taito-candidates.json
```

CSVは中央・文京・台東・墨田・江東・世田谷、HTMLは新宿・台東・品川・渋谷・中野・北・荒川・板橋・練馬・江戸川に対応。共通の `prepare` が原本の列を検証して承認前Documentを作成する。

```sh
go run ./cmd/municipal-data -action prepare -source chuo-schedule \
  -original data/reference/municipal/13102-20261024.csv > output/chuo-document.json
# 1資料だけの再取得
sh scripts/municipal-demo.sh data -action refresh -source chuo-schedule
```

PDFは `scripts/inspect-municipal-pdfs.py`（pypdf、画像生成はpypdfium2）でページ位置・原文をローカル保存する。`--render SOURCE_ID --page 1` で原ページを画像にして照合する。抽出不能・字体未対応・OCRの誤りを曜日の推測で埋めない。原ページ照合済みのルールだけをDocumentに記録する。文字抽出は承認ではない。

Documentには `municipality_code/source_id/source_url/parser_version/license/license_url/valid_from/valid_until_exclusive/coverage_note/rules` を記録する。各ruleに `area_key/area_label/scope_note/category_id/category_label/family/schedule/locator/original_text/requires_confirmation` を記録する。入力形式は `internal/municipal/document.go` とOpenAPIを参照する。

```sh
sh scripts/municipal-demo.sh data -action stage \
  -document output/reviewed-document.json -original output/original-source.csv
# 返されたデータ版IDを指定する。内容・期間・利用条件の照合を終えた確認者だけが実施。
sh scripts/municipal-demo.sh data -action approve -id DATASET_ID -reviewer REVIEWER_NAME
```

原本・ハッシュ・変換版・意味のハッシュをDBに保存する。原本が同じでも変換版が変わった候補は区別する。stageは有効化せず、approveが区別の有効版を更新する。合意計画・担当・休止・実績は更新しない。

毎日03:00のジョブは `sources.json` と `catalog.json` の各資料を独立して取得し、対応するCSV/HTMLを変換する。初回、構造・地域・区分・日程の変更は確認待ち。原本のバイトだけが変わり、すでに承認した意味・構造が一致する場合は内容確認を引き継ぐ。1資料の失敗でも他資料と合意計画の予定生成を継続する。PDF等は原本変更を記録して個別確認待ちにする。

HTTP成功・内容確認・対象期間は別項目。古い年度を取得できても確認済み扱いにしない。年末年始の振替や隔週基準日を推測しない。基盤管理用Web画面は設けていない。

## マイグレーションと権限

005は既存世帯・窓口・現場を中央区に所属させ、ID・パスワード・休止・報告を保持する。006は原本の変更確認状態を取得結果と分離する。007は変換状態・問題・原本行数・変換件数を追加する。008は確認案件の担当・期限・引継ぎ・履歴を追加する。既存openは未担当とし、既存closedの結果を保持する。アプリとジョブを停止して移行し、同時に新バージョンへ更新する。

世帯を起点に、計画・訪問・休止・連絡・報告・確認案件を区で絞り込む。現場は所属許可に加え訪問割当、関係者は世帯ごとの閲覧許可が必要。区別の問い合わせ先・対応選択肢はmunicipalitiesテーブルで保持するが、初期値は実証用。実際の支援制度を表す設定として未検証。

## 検証

```sh
make check
make integration-test
make frontend-test frontend-build api-check
go build ./...
```

結合テストは一時MySQLの専用DBを作成・削除する。23区×2世帯の実証入力と公式資料の全地域網羅試験は別。実機・公式日程の全件照合を終えるまでは、計画全体の受入完了とはしない。

## 対象期間と原本の再確認

`period_status: not_stated` の資料は開始日・終了日を空文字のまま保存し、内容承認後も `period_unknown` と表示する。計画の確定候補には表示しない。CSVの掲載ページ更新日をCSVの対象期間へ流用しない。

承認は未解決の変換問題、利用条件の欠落、最新取得原本とのハッシュ不一致を拒否する。内容を修正した場合は変換版を更新し、再stage・再approveする。確認者と内容確認日は承認時に保存する。

監査の再生成：

```sh
python3 scripts/fetch-municipal-sources.py
python3 scripts/fetch-municipal-sources.py --catalog
go build -o /tmp/gomi-municipal ./cmd/municipal-data
python3 scripts/audit-municipal-sources.py --converter /tmp/gomi-municipal
```

[資料別の取得・変換監査](review/municipal_20261024/source-audit.md) と機械可読JSONを残す。再取得時の通信失敗、20MiB上限、404は理由を保持する。取得成功件数は全地域の網羅率を意味しない。

## PDFの追加検査

最新の検査範囲・保留理由は [PDF検証台帳](review/municipal_20261024/pdf-verification.md) を参照。

- `scripts/audit-calendar-links.py` は町名だけのリンクも保存し、同じPDFへの別地域リンクを捨てない。リンク取得完了は内容照合完了ではない。
- `scripts/verify-municipal-documents.py` と `scripts/extract-municipal-pdf-evidence.py` は調査用の原本・ハッシュ・ページ別文字診断を保持する。研究用上限100MiBは日次取得ジョブの20MiB上限と別。
- `scripts/convert-chiyoda-pdf.py` は12地区を検査し、不整合を検出すると資料単位で保留し、全体は終了コード1。2026年版原本には5地区に日付不整合があるため、現状の終了コード1は検知の成功である。
- `scripts/prepare-chiyoda-documents.py` は合格した原本のハッシュを再確認してレビュー用JSONを出力する。自動承認しない。原本が変わった場合は再検査・再照合する。
- 千代田区の地域番号は区を含む取込元で識別する。町丁目・番地原文を保持し、世帯住所から自動で地区を選ばない。
- 7地区の対象期間は2026-04-01以上2027-04-01未満。2027年度へ曜日を延長しない。
