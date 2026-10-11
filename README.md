# ごみつなぎ — ごみ出し支援サービス

「ごみつなぎ」は、ごみ出し支援の予定・実施結果・必要な確認を、本人・家族・収集担当者・窓口の間でつなぐサービスです。リポジトリ名は `gomi-tsunagi`。

本人がスマートフォンを使わずに支援を受け、家族・回収担当者・管理者が、それぞれの画面で予定と実施状況を確認できるサービスをGoで作るための設計資料です。

## 現在の基準

- [自治体の実態調査](docs/research/municipal_collection_issues.md)：9課題と10件の一次資料、仕様への反映、各資料の限界。
- [CSV検証記録](docs/research/csv_verification.json)：原データの件数、列名、文字コード、ハッシュ、対象地区の値。

## 今回の実装目標

1. 実CSVをMySQLへ保存し、定期的に確認・更新する。
2. 共通ログインと、管理者・回収担当者・関係者の3種類の画面を用意する。
3. 窓口の未来1回休止、本人への結果連絡、現場報告、家族の閲覧をつなぐ。
4. 例外理由と確認依頼を記録し、窓口が結果を記録して完了できるようにする。
5. 権限、二重送信、取得失敗、スマホ表示を確かめ、実装済みの範囲を記録する。

初版は合意した玄関先等からの収集。当日休止・期間休止・訂正・担当の受領管理はP1です。将来は室内からの搬出も対象にし、搬出と収集を別工程としてつなぎます。

## 次に行うこと

開発環境として、Goの起動確認用HTTPサーバーとMySQLのCompose設定を用意しています。業務機能、DB接続・CSV取込、OpenAPI新版、画面の実機検証はまだ作成していません。26時間は確保時間の下限であり、全機能の完成を保証する見積りではありません。

## ローカル開発

必要なもの：Go 1.27以上、DockerとDocker Compose、make。HTTPサーバーは標準ライブラリだけで起動します。業務APIのフレームワークとDBライブラリは実装着手時に選定します。

初回のみ `.env.example` を `.env` にコピーし、ローカル用のパスワードを設定します。Goは `.env` を自動読込しません。現在はDocker ComposeがDB設定に使用します。

```sh
make db-up
make db-status
make check
make build
make run
```

別のターミナルで起動確認：

```sh
curl -i http://127.0.0.1:8080/healthz
```

HTTP 200と `{"status":"ok"}` が返ります。これはHTTPサーバーの起動確認であり、DB接続確認は含みません。`Ctrl+C` でサーバーを停止できます。ポートを変更する場合は `APP_ADDR=127.0.0.1:8081 make run` を使用します。

MySQLは `127.0.0.1:3307`、DB名は `gomi_support`、アプリ用ユーザーは `gomi_app` です。既定の3306と分けています。DBに入る場合：

```sh
docker compose exec db mysql -u gomi_app -p gomi_support
```

パスワードは `.env` の `MYSQL_PASSWORD` を参照してください。停止は `make db-down`。データはDockerの名前付きボリュームに保持されます。既存ボリュームがある場合、`.env` のパスワード変更だけではDB側のパスワードは変わりません。

`cmd/server/main.go` が起動入口です。ビルド成果物は `bin/server`。`.env` と成果物はGit対象外で、出典付きの `data/reference/` はGitで管理します。Gitは `main` で初期化しています。

## データ出典

[中央区「ごみと資源の収集曜日」](https://www.city.chuo.lg.jp/kusei/gaiyou/toukeidate/opendata.html) を2026年10月11日に取得しました。[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.ja)。[保存したCSV](data/reference/chuo_gomitoshigen_20261011.csv) は取得時の原文です。仕様書では対象3地区の曜日を正規化して説明しています。中央区による本サービスの承認・推奨を示すものではありません。
