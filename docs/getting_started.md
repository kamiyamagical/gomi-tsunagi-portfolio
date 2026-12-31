# 初回準備と操作

ごみつなぎをローカルで動かし、操作と検証を行うための手順です。概要は[README](../README.md)を参照してください。

## 初回準備

**対応環境：** macOSとLinux。Linux（Ubuntu 24.04）では、空のDBからの初回準備とブラウザでの通し操作をCIで確認しています。Windowsでは動作を確認していません。`make` やシェルのコマンドを使うため、試す場合はWSL2を使ってください。

必要なもの：Go 1.27以上、Node.js 24系、npm、Docker Composeが使えるDocker環境、make。macOSの定期実行を使う場合はPython 3も必要です。Node.jsの版管理に nvm を使う場合はリポジトリのルートで `nvm install` と `nvm use` を実行してください。依存関係は `go.mod` / `go.sum` と `frontend/package-lock.json`、Nodeの版は `.nvmrc` に記録しています。

リポジトリを取得し、そのルートへ移動します。

```sh
git clone https://github.com/kamiyamagical/gomi-tsunagi-portfolio.git
cd gomi-tsunagi-portfolio
```

以降のコマンドはリポジトリのルートで実行します。`.env` がない場合だけ次でコピーし、`MYSQL_ROOT_PASSWORD` と `MYSQL_PASSWORD` をローカル用の値へ変更してください。

```sh
cp -n .env.example .env
```

既存の `.env` は上書きしないでください。Goコマンドはルートの `.env` を読み込み、ターミナルで設定した環境変数を優先します。

Dockerを起動してから、次を順に実行します。ポート8080と3307を使います。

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

確認案件の担当と訪問の収集担当は別です。引継ぎは元の収集結果を変更しません。詳細は[確認案件の仕様](followup_ownership_spec.md)。

## 23区の独立デモ

通常開発DBと分離して試す場合は、フロントエンド依存関係のインストール後に実行します。

```sh
make municipal-demo-setup
make municipal-demo
```

[http://127.0.0.1:8082/login](http://127.0.0.1:8082/login) を開きます。DBは `gomi_support_municipal_demo`、ポート13317。資格情報は `output/municipal-demo-credentials.txt`。各区2世帯の合意日は機能確認用で、公式の収集曜日を示しません。停止はアプリ終了後に `make municipal-demo-stop`。

[操作・資料更新手順](municipal_operations.md)と[出典の検証状況](review/municipal_sources_20261024.md)を参照してください。未確認資料や対象期間不明の資料は確定候補に使いません。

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

GitHub Actionsでは、Pull Requestと `main` へのpushで、Goのテスト・vet・ビルド、MySQL結合テスト、フロントエンドのテスト・ビルド、OpenAPI検証を実行します。空のMySQLで初回準備を行い、Chromiumで現場報告から窓口の案件完了、関係者による結果閲覧まで確認します。

画面開発でホットリロードを使う場合のみ、API起動中に別ターミナルで `make frontend-dev` を実行し、[http://127.0.0.1:5173/](http://127.0.0.1:5173/) を開きます。Viteは `/api/v1` を8080番へ転送します。APIポートを変更する場合は `APP_ADDR` と `frontend/vite.config.ts` を合わせてください。

ビルド成果物は `bin/server` と `frontend/dist/`。`/healthz` はHTTPサーバーの起動確認であり、DB接続や業務機能の正常性は保証しません。
