# ドキュメント一覧

更新日：2026-10-24。初めて動かす場合は[初回準備と操作](getting_started.md)から始める。日付付きの検証・調査資料は、その時点の結果を保存した記録であり、現在の稼働状態を保証しない。

## 現在の仕様と操作

| 資料 | 用途 |
| --- | --- |
| [基本仕様v0.4](specification_v0_4.md) | サービスの目的・役割・基本業務・フェーズ1の44受入条件。追加実装は下記で補完 |
| [実装工程と到達点](implementation_plan.md) | 基本業務の完了と追加機能、残る範囲 |
| [確認案件の追加仕様](followup_ownership_spec.md) | 担当・期限・経過・引継ぎと権限 |
| [確認案件の実装計画・受入条件](followup_ownership_plan.md) | 実施した工程とF01〜F30の条件 |
| [OpenAPI](openapi.yaml) | 現在のAPI入力・応答・認証契約 |
| [初回準備と操作](getting_started.md) | 起動・デモ用アカウント・業務の確認例・テスト |
| [ローカル運用](local_operations.md) | 更新・デモデータ・定期ジョブ・LAN確認 |
| [23区対応の操作・資料更新](municipal_operations.md) | 独立デモ、計画変更、資料取得・変換・承認 |
| [参照データ台帳](../data/reference/municipal/README.md) | 資料の保存場所・出典・利用条件 |

## 検証記録

- [フェーズ1の受入追補・完了](review/phase1_acceptance_completion.md)／[44条件の検証](review/phase1_verification.md)：2026-10-18の基本業務。後から追加した機能は含まない。
- [確認案件の担当・引継ぎ](review/followup_ownership_20261024.md)：自動試験と独立した2セッションの画面確認。追加機能の実機確認は未実施。
- [通常開発環境への反映](review/development_followup_rollout_20261024.md)：移行008・データ保持・8080統合。本文前半の8081は統合前の履歴。
- [23区対応の実装検証](review/municipal_implementation_20261024.md)／[公式資料の確認状況](review/municipal_sources_20261024.md)：全23区の日程承認は未完了。
- [取得・変換監査](review/municipal_20261024/source-audit.md)／[PDF検証台帳](review/municipal_20261024/pdf-verification.md)：資料ごとの取得結果、変換、保留理由。
- [通信競合・再送](review/concurrency_fixes_verification.md)：競合と再送の改善記録。
- [工程1](review/stage1_verification.md)／[工程2](review/stage2_verification.md)／[工程3](review/stage3_verification.md)：各工程の当時の到達点。

## 調査資料

- [自治体の課題調査](research/municipal_collection_issues.md)。調査時点の出典と事実・仮説を参照する。
- [画面の使いやすさ](review/design_usability_20261024.md)。同日でも追加実装・権限縮小より前の記録を含む。

動画・スクリーンショット・DBバックアップ等の `output/` はローカル証跡で、リポジトリには含まれない。各記録の保存先は、リポジトリを取得しただけでは閲覧できない。
