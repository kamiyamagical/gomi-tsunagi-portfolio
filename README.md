# ごみつなぎ — ごみ出し支援サービス

本人がスマートフォンを使わずに支援を受け、窓口・収集担当者・承認された家族や関係者が予定と結果を共有するサービスです。Go・MySQL・Reactで、休止の受付から現場報告、窓口の確認と引継ぎまでを扱います。

**現在は架空データで動作するローカル実証版です。** 実際の自治体サービスとしての受付や外部への連絡は行いません。更新日：2026-10-24。

## できること

| 利用者 | 実装済みの機能 |
| --- | --- |
| 窓口 | 世帯登録・編集、合意計画の追加・変更とプレビュー、訪問確認、1回休止の受付・判断、本人への連絡結果の記録 |
| 窓口の確認担当 | 案件の引受、次の行動・期限・経過記録、引継ぎ依頼と受諾・辞退・取消、代理引受、確認結果を記録して完了 |
| 収集担当者 | 自分の担当訪問と置き場所の確認、収集済み・ごみなし・収集不能・未訪問の報告、窓口への確認依頼 |
| 家族・関係者 | 個別に許可された世帯の次回予定、休止、最近の結果の閲覧 |

ログイン不要のトップページはサービス概要を表示します。業務情報はログイン後に役割・自治体・訪問割当・世帯ごとの許可で制限し、家族には住所や内部メモを公開しません。本人のアカウントは不要です。

公開収集資料は、合意計画との照合・変更検知に使います。23区の権限と複数の収集区分、毎週・毎月・隔週・指定日の計画を扱えますが、**全23区の公式日程の確認・承認は未完了**です。資料の取得成功と、支援日として使えることは別です。

## 設計

Reactの画面とHTTP APIをGoサーバーが同一オリジンで配信し、MySQLに世帯・訪問・確認案件を保存します。ローカルでの構成は次のとおりです。

```mermaid
flowchart LR
    Browser["ブラウザ（React・TypeScript）"] --> Server["Go HTTPサーバー"]
    Server --> Workflow["認証・権限判定・業務処理"]
    Workflow --> DB[("MySQL")]
    Import["自治体の公開収集資料"] --> Calendar["資料の取込・照合"]
    Calendar --> DB
```

- **業務データの閲覧範囲**は、役割、自治体、訪問の担当割当、世帯ごとの閲覧許可をもとにサーバーで判定します。
- **訪問結果と窓口の確認案件**は別に扱います。結果報告や引継ぎでは、トランザクション内で対象をロックして状態を確認します。[確認案件の仕様](docs/followup_ownership_spec.md)
- **自治体の公開資料と世帯の合意計画**は別に管理します。資料の出典、対象期間、確認状況を扱い、予定は合意計画をもとに生成します。[資料と予定の運用](docs/municipal_operations.md)

## 初回準備

必要なもの：Go 1.27以上、Node.js 24系、npm、Docker Composeが使えるDocker環境、make。macOSの定期実行を使う場合はPython 3も必要です。Node.jsの版管理に nvm を使う場合はリポジトリのルートで `nvm install` と `nvm use` を実行してください。依存関係は `go.mod` / `go.sum` と `frontend/package-lock.json`、Nodeの版は `.nvmrc` に記録しています。

取得したリポジトリのルートで実行します。`.env` がない場合だけ次でコピーし、`MYSQL_ROOT_PASSWORD` と `MYSQL_PASSWORD` をローカル用の値へ変更してください。

```sh
cp -n .env.example .env
```

既存の `.env` は上書きしないでください。Goコマンドはルートの `.env` を読み込み、ターミナルで設定した環境変数を優先します。

```sh
make db-up
make migrate
make import-calendar
make seed-demo
make enable-demo-login
make prepare-demo
make frontend-install
make run
```

[http://127.0.0.1:8080/](http://127.0.0.1:8080/) を開きます。`make run` が画面をビルドしてからGoサーバーを起動し、同じ8080番で画面とAPIを配信します。通常利用に別のフロントエンド用ターミナルは不要です。次回は `make db-up` → `make run` で起動します。

- MySQLの既定値：`127.0.0.1:3307`、DB `gomi_support`、ユーザー `gomi_app`。
- `seed-demo` は架空10世帯と3役各2名、合意計画・閲覧許可・予定を作成します。`prepare-demo` は有効な合意計画に従って過去7日分の訪問を補完します。
- ランダム生成したログイン情報は `output/demo-credentials.txt`（0600、Git対象外）。初期化の再実行で設定済みパスワードや既存の業務記録はリセットしません。
- DBデータは名前付きボリュームに保存します。既存ボリュームのパスワードは `.env` の変更だけでは変わりません。

`.env.example` は `DEV_ROLE_SWITCH=true` を指定しています。ローカルのヘッダーから次のアカウントへ切り替えられます。操作は開発DBに保存され、切替時に旧セッションは失効します。通常のログイン画面も利用できます。

| 役割 | アカウント | 範囲 |
| --- | --- | --- |
| 窓口 | desk1 / desk2 | 許可された自治体の世帯・計画・確認案件 |
| 現場 | field1 / field2 | 許可された自治体内の自分の担当訪問 |
| 家族・関係者 | supporter1 / supporter2 | 初期デモではそれぞれ世帯2 / 世帯1のみ |

役割切替はループバック接続専用です。LANでの実機確認は `DEV_ROLE_SWITCH=false` と通常ログインを使います。`make dev-preview` は `make run` の別名で、8081番に別アプリを起動しません。

停止は `Ctrl+C`、DB停止は `make db-down`。DBボリュームは保持されます。使用中ポートは `lsof -nP -iTCP:8080 -iTCP:5173 -sTCP:LISTEN` で確認できます。

## 業務の確認例

すべて架空の操作として試します。日付・訪問件数は投入日と既存データによって変わります。

1. **窓口**：世帯と未来の訪問を選び、1回休止を受付。本人意思の根拠を記録して適用し、別に本人への連絡結果を保存する。連絡自体は電話等で行い、このアプリから送信しない。
2. **現場**：自分の当日・過去の未報告訪問を開き、「ごみなし」等の結果と確認依頼を送信する。未来の訪問は報告できない。
3. **窓口1**：未担当案件を引き受け、次の行動・期限を設定。経過を記録し、窓口2へ引継ぎを依頼する。
4. **窓口2**：自分への引継ぎを受諾して対応を続け、確認できた結果を記録して完了する。受諾前は窓口1が担当を持ち続ける。
5. **関係者**：許可された世帯の予定と結果を確認する。上記の報告を見るには、その関係者に許可された世帯の訪問を選ぶ。

確認案件の担当と訪問の収集担当は別です。引継ぎは元の収集結果を変更しません。詳細は[確認案件の仕様](docs/followup_ownership_spec.md)。

## 23区の独立デモ

通常開発DBと分離して試す場合は、フロントエンド依存関係のインストール後に実行します。

```sh
make municipal-demo-setup
make municipal-demo
```

[http://127.0.0.1:8082/login](http://127.0.0.1:8082/login) を開きます。DBは `gomi_support_municipal_demo`、ポート13317。資格情報は `output/municipal-demo-credentials.txt`。各区2世帯の合意日は機能確認用で、公式の収集曜日を示しません。停止はアプリ終了後に `make municipal-demo-stop`。

[操作・資料更新手順](docs/municipal_operations.md)と[出典の検証状況](docs/review/municipal_sources_20261024.md)を参照してください。未確認資料や対象期間不明の資料は確定候補に使いません。

## 開発と検証

```sh
make check
make build
make frontend-test
make frontend-build
make api-check
make integration-test
```

`check` はGoテストとvet、`frontend-build` は型チェックとViteビルド、`api-check` はOpenAPI検証です。`integration-test` は実行ごとに独立した一時MySQLを起動し、終了後に削除します。Dockerが必要です。接続先は127.0.0.1の空きポートを自動割当し、実行時に表示します。複数の実行が重なってもDBを共有しません。同じ実行内のテストはデータを共有するため、パッケージを順番に実行します。通常の `go test ./...` ではMySQL結合テストはスキップされます。

GitHub Actionsでは、Pull Requestと `main` へのpushで、Goのテスト・vet・ビルド、MySQL結合テスト、フロントエンドのテスト・ビルド、OpenAPI検証を実行します。

画面開発でホットリロードを使う場合のみ、API起動中に別ターミナルで `make frontend-dev` を実行し、[http://127.0.0.1:5173/](http://127.0.0.1:5173/) を開きます。Viteは `/api/v1` を8080番へ転送します。APIポートを変更する場合は `APP_ADDR` と `frontend/vite.config.ts` を合わせてください。

ビルド成果物は `bin/server` と `frontend/dist/`。`/healthz` はHTTPサーバーの起動確認であり、DB接続や業務機能の正常性は保証しません。

## 実装・検証の到達点

| 範囲 | 記録と制約 |
| --- | --- |
| フェーズ1の基本業務 | 2026-10-18に44受入条件を確認。iPhoneの報告・関係者閲覧を含む。[受入記録](docs/review/phase1_acceptance_completion.md) |
| 確認案件の担当・引継ぎ | 2026-10-24にGo・MySQL・フロント51テスト・ビルド・OpenAPIと独立ブラウザの通し操作を確認。[検証記録](docs/review/followup_ownership_20261024.md) |
| 通常開発環境への反映 | 移行008と既存データ保持、8080番への統合を確認。[反映記録](docs/review/development_followup_rollout_20261024.md) |
| 23区対応 | 権限・計画・業務を実装。公式資料の全地域照合は未完了。[実装記録](docs/review/municipal_implementation_20261024.md) |

これらは各記録日の結果です。10月24日の追加機能の実機iPhone/Safari、HTTPSでの実通信、自然な03:00の定期実行、実際の自治体業務での効果は未確認です。フェーズ1の受入完了は追加機能や本番運用全体の受入完了を意味しません。

当日・期間休止、報告訂正、案件再開、通知送信、外部組織への業務依頼、ルート最適化は未実装です。公開デプロイ・実データ運用も未実施です。

## 構成とドキュメント

- `cmd/`：APIサーバー、移行、資料取込、予定生成、デモ用コマンド。
- `internal/`：認証・認可、公開資料、合意計画、業務処理、DB。移行SQLは `internal/database/migrations/`。
- `frontend/`：React・TypeScript・Viteの画面とテスト。
- `data/reference/`：参照CSV、自治体資料台帳・出典情報。
- [ドキュメント一覧](docs/README.md)：仕様・運用・検証・調査資料の入口。
- [ローカル運用](docs/local_operations.md)：既存環境更新、追加100世帯・架空履歴、定期処理、LAN確認。
- [OpenAPI](docs/openapi.yaml)：現在のAPI契約。

## データと公開時の扱い

デモの氏名・住所・記録は架空です。画面は自然な業務表記を使うため、発表や画像共有の際も架空データと説明してください。`.env`、資格情報、DBダンプ、ログ等を含む `output/` はGit対象外です。公開用の添付物に混ぜないでください。

初期取込は中央区「ごみと資源の収集曜日」の[保存済みCSV](data/reference/chuo_gomitoshigen_20261011.csv)（2026-10-11取得）を使用し、曜日を正規化しています。[配布元](https://www.city.chuo.lg.jp/kusei/gaiyou/toukeidate/opendata.html)・[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.ja)。自治体による本サービスの承認・推奨を示すものではありません。

23区の資料は一律の利用条件ではありません。[資料台帳の説明](data/reference/municipal/README.md)と資料ごとの出典・利用条件・対象期間を確認してください。取得日とDB取込日時、内容承認はそれぞれ別に記録します。
