# ごみつなぎ — ごみ出し支援サービス

本人がスマートフォンを使わずに支援を受け、窓口・収集担当者・承認された家族や関係者が予定と結果を共有するサービスです。

## 基準と現在の実装

実装の基準は[仕様書v0.4](docs/specification_v0_4.md)です。[工程ごとの進め方](docs/implementation_plan.md)に沿って実装しています。

**ローカルPCで、ログインから休止受付・判断・本人連絡、現場報告、窓口の確認完了、関係者の閲覧まで動作します。** 窓口・現場・関係者の権限をAPIで検証し、再送・同時更新をDBトランザクションで処理します。

**全44条件を確認済みです。2026年10月18日にiPhoneでの報告・関係者閲覧も確認し、フェーズ1の受入を完了しました。** 曜日変更画面・全画面幅・キーボード・通信切断の追補結果と実機手順は[受入追補](docs/review/phase1_acceptance_completion.md)を参照してください。全44条件の過去の結果と未確認部分は[最終検証記録](docs/review/phase1_verification.md)を参照してください。公開曜日・候補日は窓口の世帯詳細だけに表示します。

## 初回準備

必要なもの：Go 1.27以上、Node.js 24、npm、Docker Desktop、make。

プロジェクトのルートで実行します。

```sh
cd gomi-tsunagi-portfolio
node --version
npm --version
go version
```

`.env`がない場合だけ、`.env.example`を`.env`へコピーしてローカル用パスワードを設定します。既存の`.env`は上書きしないでください。Goの各コマンドはプロジェクトルートの`.env`を読み込みます。ターミナルで設定した環境変数が優先されます。

```sh
make db-up
make migrate
make import-calendar
make seed-demo
make enable-demo-login
make prepare-demo
make frontend-install
make frontend-build build
```

- `db-up`：MySQLを起動。既存環境は127.0.0.1:3307、DB名`gomi_support`、ユーザー`gomi_app`。
- `migrate`：番号順にSQLを適用。再実行で同じテーブルを増やしません。適用済みSQLの変更は検出して停止します。
- `import-calendar`：保存済みCP932のCSVを取り込みます。同じ内容なら版は増えず、成功履歴だけ追加されます。
- `frontend-install`：ロックファイルに従ってReact等の依存関係をインストールします。

既存MySQLボリュームがある場合、`.env`のパスワードを変えただけではDB側のパスワードは変わりません。MySQLのデータは既存の名前付きボリュームに保存されます。

## 起動と画面の確認

ターミナル1（Go API）：

```sh
make run
```

ターミナル2（React画面）：

```sh
cd gomi-tsunagi-portfolio
make frontend-dev
```

ブラウザで [http://127.0.0.1:5173](http://127.0.0.1:5173) を開きます。

ログイン不要のトップページにサービス概要と支援の流れを表示します。「利用者ログイン」から`/login`へ進めます。トップページはAPI接続やログイン状態に依存せず表示されます。

共通ログイン画面で、`output/demo-credentials.txt`のログイン名とパスワードを入力します。ファイルはGit対象外・所有者だけが読める権限（0600）です。共有するソースやスクリーンショットに含めないでください。

| 役割 | ログイン名 | 確認できるもの |
| --- | --- | --- |
| 窓口 | desk1 / desk2 | 世帯検索・連絡方法・合意計画・訪問一覧・未割当・未報告・公開曜日変更の見直し |
| 現場 | field1 / field2 | 自分の担当日の作業対象・休止一覧・住所と置き場所・未排出時対応 |
| 関係者 | supporter1 / supporter2 | 許可世帯のみ。supporter1は偶数、supporter2は奇数番号の架空世帯 |

初回の資格情報作成は`make enable-demo-login`で行います。既存ファイルや設定済みパスワードは上書きしません。`seed-demo`を繰り返しても資格情報や訪問結果をリセットしません。2026年10月18日（日）は通常訪問がありません。日付別確認では10月19日（月）を選ぶと、窓口に4件（未割当1件）、field1に架空世帯04の1件が表示されます。

画面には取得時刻・更新ボタンがあり、画面復帰時も再取得します。通信失敗時は前回の情報と警告を表示します。401ではログインへ戻り、403/404では取得済みの対象情報を消します。住所未確認の架空世帯には地図リンクを表示しません。

APIのみを確認する場合：

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/api/v1/collection-rules
```

`/healthz`はHTTP起動確認だけです。未ログインの業務APIは401とJSONを返します。収集ルールAPIはdeskのログイン時だけ利用でき、field/supporterでは403です。DB未準備やDB接続失敗は503になります。

画面とAPIの停止は各ターミナルの`Ctrl+C`。DBの停止は`make db-down`です。使用中のポートは`lsof -nP -iTCP:8080 -iTCP:5173 -sTCP:LISTEN`で確認できます。APIのポートを変える場合は`APP_ADDR`と`frontend/vite.config.ts`のプロキシ先をそろえてください。

## 構成と追加ライブラリ

- `cmd/server/`：HTTP起動、`internal/httpapi/`：API応答。
- `cmd/migrate/`・`internal/database/migrations/`：SQLマイグレーション。
- `cmd/import-calendar/`・`internal/calendar/`：CSV解析、検証、保存、読出し。
- `internal/config/`：環境設定、`internal/database/`：DB接続とマイグレーション実行。
- `frontend/`：React・TypeScript・Viteの画面。ブラウザは相対パス`/api/v1`を使い、ViteがGoへ転送します。
- [OpenAPI](docs/openapi.yaml)：全16操作の契約。役割別応答型、セッション、Origin/CSRF、休止・本人連絡・報告・確認案件を定義しています。

GoではMySQL接続に`go-sql-driver/mysql`、CP932の変換に`golang.org/x/text`、`.env`読込に`godotenv`を使用します。フロントエンドはReact・Vite・TypeScriptと型定義、OpenAPI検証用のSwagger Parserを使用します。

原CSVはバイト列のまま保存し、全行の9列もJSONで保持します。燃やすごみの曜日だけをISO曜日番号（月曜1〜日曜7）に正規化します。対象外の「丁目」空欄や曜日のセル内改行も保持します。入力サイズは5 MiBまでで、必須列や対象3地区の欠落・重複・不正な曜日は拒否します。

公開データ3テーブルに加え、工程2でaccounts・households・support_plans・visits・household_access_grants・job_runsを追加しました。適用管理にはschema_migrationsを使用します。取込はトランザクションで保存してから有効版を切り替えます。検証・保存に失敗した場合は前の有効版を維持し、DBに記録可能なら失敗履歴を残します。

## 自動チェック

```sh
make check
make build
make frontend-test
make frontend-build
make api-check
make integration-test
```

`integration-test`は開発DBと別のMySQLを127.0.0.1:13307に起動します。テスト専用DB・固定のテスト用資格情報・一時メモリ領域を使い、終了時に専用コンテナを削除します。開発用MySQLのボリュームには触れません。Dockerが必要で、13307が空いている必要があります。

`make frontend-test`はVitest・React Testing Library・jsdomで、実際の画面とフックの通信競合・再送を検証します。初回・依存追加後は`make frontend-install`を実行してください。

通常の`go test ./...`ではMySQL結合テストをスキップします。実DBの確認には必ず`make integration-test`を使用してください。

画面のビルド成果物は`frontend/dist/`、Goの成果物は`bin/server`です。`make frontend-build build`の後、Goサーバーから http://127.0.0.1:8080 で配布用画面も利用できます。/deskなどへの直接アクセスに対応し、/api/のエラーはJSONのまま返します。

現在の検証結果と未確認範囲は[最終検証記録](docs/review/phase1_verification.md)に記録します。画面幅の確認は実機スマートフォン検証とは区別します。

## 参考資料・データ出典

- [自治体の実態調査](docs/research/municipal_collection_issues.md)
- [CSVの原データ検証記録](docs/research/csv_verification.json)

中央区「ごみと資源の収集曜日」を2026年10月11日に取得した[保存済みCSV](data/reference/chuo_gomitoshigen_20261011.csv)を使用します。[配布元](https://www.city.chuo.lg.jp/kusei/gaiyou/toukeidate/opendata.html)・[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.ja)。曜日を正規化して表示しています。中央区による本サービスの承認・推奨を示すものではありません。

公開資料の取得日と、ローカルDBへの取込日時は別です。工程1は保存済み資料の読込みであり、自治体サイトの現在の内容を確認する処理ではありません。

## 工程2：更新・生成・確認

```sh
make daily-job
make inspect-plans
```

`daily-job`は中央区へ条件なしGETを送り、30秒・5 MiBで制限し、全体検証後にだけ有効版を切り替えます。同じCSVなら版は増えず取込成功履歴が追加されます。失敗時も合意計画から予定を生成し、取得失敗は終了コード1とimport_runs/job_runsに残ります。確認成功から72時間以上と直近失敗の警告は別々に表示します。閲覧APIではHTTP取得しません。

`seed-demo`は架空10世帯、3役各2名、計画、閲覧許可と予定を用意します。再実行で既存データをリセットしません。世帯01は月曜のみの個別合意、09は7日後から有効、10は14日後を終了日とする未割当計画です。未排出時対応はreport_only/contact_deskを混在させています。アカウントは資格情報未設定・無効で作成し、`enable-demo-login`で初回のみ資格情報を設定します。

`inspect-plans`は計画・合意曜日・見直し要否・訪問総数・未割当数・直近10回のジョブをJSON表示します。履歴の全件はDBに保持します。現在の公開曜日が確認済み版から変わった地区だけneeds_review=trueとなり、合意曜日と既存訪問は変えません。見直し一覧から世帯詳細への画面導線は工程3で接続済みです。詳細で確認時と現在の公開曜日を比較できます。

予定範囲は日本時間の本日から28日間と計画期間の共通部分で、終了日は含みません。APIサーバーの起動時も同じ処理で不足分を補完します。通常の祝日による曜日移動や年末年始の推測補正は行いません。再実行・同時実行でも訪問の一意制約を守り、休止・実績・担当を上書きしません。

## 毎日03:00のローカル定期処理（Mac）

このMacのシステム時間帯を日本標準時（+0900）として、LaunchAgentを使います。Docker DesktopとDBを起動し、ユーザーがログインしている環境が前提です。PCの電源が切れている間の実行は保証されず、アプリ起動時に予定を補完します。システム時間帯を変更すると実行時刻も変わるため、日本標準時を維持してください。

```sh
make build-jobs
sh scripts/install-scheduler.sh
launchctl kickstart "gui/$(id -u)/jp.gomitsunagi.daily"
make inspect-plans
```

登録先は`~/Library/LaunchAgents/jp.gomitsunagi.daily.plist`。DB設定はプロジェクトの`.env`を読み、plistにパスワードは含めません。ログは`output/jobs/daily.log`。job_runsのtrigger_name=schedulerで、取込結果と予定生成結果を別々に確認できます。プロジェクトの移動後は再登録し、ジョブのGoコードを変更したらmake build-jobsでバイナリを更新してください。

停止・登録解除：

```sh
launchctl bootout "gui/$(id -u)/jp.gomitsunagi.daily"
rm "$HOME/Library/LaunchAgents/jp.gomitsunagi.daily.plist"
```

工程2の実測と未確認範囲は[工程2検証記録](docs/review/stage2_verification.md)に記載します。

## 認証・接続設定（工程3）

パスワードはランダムsalt付きPBKDF2-HMAC-SHA256（600,000回）、セッションはランダム256bitの識別子を発行しDBにはSHA-256ハッシュを保存します。有効期限は8時間。CookieはHttpOnly・SameSite=Lax、HTTPS運用時は`COOKIE_SECURE=true`を指定します。アカウント停止・セッション失効・期限切れ・世帯閲覧許可はAPIごとに確認します。

ログインには許可Origin、ログアウトには許可Originと`X-CSRF-Token`が必要です。CSRFトークンはセッション確認APIで取得します。環境変数`ALLOWED_ORIGINS`でブラウザが接続するOriginをカンマ区切りで明示します。デフォルトはlocalhost/127.0.0.1の5173と8080です。認証情報や業務データはlocalStorage等へ保存しません。

配布用の確認：

```sh
make frontend-build build
make run
```

http://127.0.0.1:8080/login を開きます。開発用の5173と配布用の8080は同じホストのCookieを共有するため、片方のログアウトは両方に影響します。

同じネットワークのスマートフォンで確認するときは、Macの実際のLAN IPを使い、次の値を置き換えて起動します（現在のサーバーは先に停止）。

```sh
APP_ADDR=0.0.0.0:8080 ALLOWED_ORIGINS=http://MAC_LAN_IP:8080 make run
```

スマートフォンで`http://MAC_LAN_IP:8080`を開きます。2026年10月18日に専用環境でiPhoneのログイン・過去の担当訪問の報告・関係者の結果閲覧をユーザーが確認しました。具体的な機種・OSバージョンは未申告です。再検証時には使用端末と結果を記録してください。外部公開はしていません。開発用Vite経由でLAN確認する場合も、Viteのhost設定と許可Originを明示する必要があります。

## 一連の業務を試す

現在のPCではDB・6名の資格情報・配布用画面を準備済みです。Goサーバー起動中は http://127.0.0.1:8080/login を開けます。次回起動は`make db-up`の後に`make run`を実行します。

1. **desk1**：世帯を選び、未来の訪問を1件選んで休止を受付。申請詳細で本人意思の根拠を入力し適用する。申請中は予定を維持し、適用した1回だけ休止になる。
2. **desk1**：実際に本人へ連絡した結果として、宛先・方法・時刻・伝達結果を記録する。デモではすべて架空の記録とする。紙の発送だけでは「伝達を確認」にチェックしない。このアプリから電話・メール等は送信しない。
3. **field1**：担当日を選び訪問詳細へ。過去の訪問は`make prepare-demo`で直前7日分を用意できる（有効期間内の合意曜日だけ。再実行で重複・上書きしない）。未来の報告は不可。実施日時には対象訪問日の時刻を入力する。
4. **field1**：「ごみなし」や「収集不能」を選び、必要な理由・メモ・確認依頼を入力して送信。通常の当日収集は「収集済み」→「確認して送信」の2操作。休止への実訪問は事実として保存し、不一致案件を作る。
5. **desk1**：ホームの「未解決の確認案件」を開き、確認できた結果を記録して完了する。同じ世帯の別案件へのリンクも使える。
6. **supporter1**：許可された偶数番号の世帯を開き、次回予定・休止・最近の結果を確認。住所、内部メモ、本人連絡の詳細は表示されない。

2026年10月18日の画面検証では、世帯02の10月20日を休止・本人伝達済み、世帯06の10月17日を「ごみなし」・確認案件完了として記録しました。以後も架空データとして残しています。ログイン情報は`output/demo-credentials.txt`にあります。

送信中はボタンを無効化し、失敗時は入力を保持します。同じ画面で同じ内容を再送すると、休止受付・本人連絡は同じ冪等キーを使用します。判断・案件完了が競合したときは409となるため、最新表示を取得して状態を確認してください。報告の同内容再送は成功、異なる内容の2件目は409です。訂正・同日の再訪問はフェーズ2です。

## 保存構造と画面検証

`internal/workflow/`に休止・判断・本人連絡・報告・案件完了の業務処理をまとめています。`visits`は予定と集計用の結果、`visit_reports`は入力内容・実施時刻・記録者・再送比較用ハッシュを保持し、同じトランザクションで更新します。`suspensions`・`notice_records`・`followup_cases`を分け、`idempotency_records`に初回応答を保存します。`job_runs`は定期処理の成否を記録する補助テーブルです。

Vite起動中の`/qa.html`は360・390・1280pxのiframe表示を比較する開発専用ページです。`?route=/desk`等で確認先を選べます。配布ビルドには含めません。これは実機スマートフォン試験の代わりにはなりません。

## 通信競合・再送・一覧整合性の改善（2026年10月18日）

ログイン状態は認証の世代と確認要求の順番を照合し、ログアウトや別アカウントへの切替より前の応答を無視します。ログイン・ログアウト中の画面復帰では確認要求を増やしません。ログアウトの通信失敗時はエラーを表示し、再試行できます。

休止受付・本人連絡では、同じフォーム内の結果不明の送信について、HTTPメソッド・対象・送信内容ごとに再送キーを保持します。入力をA→B→Aと変更しても元のAを再送できます。成功を確認した内容の次の送信は新しい操作として扱います。ページ離脱やログアウト後の復元は行いません。

窓口・現場の訪問一覧は、訪問・休止・案件・報告を同一のREPEATABLE READトランザクションから読み取ります。取得中に別の利用者が更新しても、同じ応答に更新前後の状態を混在させません。

APIの想定外エラーは標準エラー出力にJSONで記録します。`request_id`を応答の同名項目または`X-Request-ID`と照合できます。記録項目はメソッド・ルートパターン・ステータス・エラー分類、MySQLの場合は番号・SQLSTATEです。SQL文・エラーメッセージ原文・本文・Cookie・クエリ文字列は記録しません。ログ分類は原因調査の入口であり、SQLの詳細は含みません。

追加の再現条件と確認結果は[通信競合等の修正検証](docs/review/concurrency_fixes_verification.md)を参照してください。APIのURL・JSON形式・DBスキーマは変更していません。

## 受入追補（2026年10月18日）

5種類の業務フォームについて通信失敗・422時の入力保持と二重送信防止を検証し、その後の表示改善の回帰テストも含め、フロントエンドは28テストが成功しています。更新APIはOpenAPIで必須の項目の省略と、許可されないnullを400で拒否します。未訪問報告のperformed_atは明示的なnullを指定してください。空文字・falseの明示は契約に従って扱います。URL・応答型・DBスキーマの追加はありません。

日付入力の内部へキーボードで移動した場合もフォーカス枠を表示します。iPhone検証用の18080番サーバーと専用DBは検証終了後に停止・削除しました。通常の起動には開発用DBと`output/demo-credentials.txt`を使用してください。実機検証と`make integration-test`で同じ専用DBを使う場合は、試験がDBを初期化・削除するため同時実行しないでください。

未来日の通常訪問は「実施予定」、当日・過去の未報告訪問は「報告待ち」と区別します。関係者の次回予定と最近の結果を混同しないための表示改善です。日付は日本時間で判定し、フロントエンドは追加の回帰テストを含め28テストが成功しています。
