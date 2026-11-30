# Domus エンタープライズナレッジ・データ照会プラットフォーム

Domus は、企業文書の管理、ナレッジ検索、根拠付き AI 回答に対応するカスタマイズ版です。

- [English](README.md) · [简体中文](README_CN.md) · 日本語 · [한국어](README_KO.md)
- [ローカル開発ガイド](website-docs/06-development/01-dev-guide.md)
- [デプロイとリリース設定](website-docs/01-getting-started/02-installation.md)

## 開発とデプロイ

フロントエンドは Vite、バックエンドは Go/Air の開発モードを使用します。開発中の変更ごとに Docker イメージを再構築する必要はありません。

本番用イメージ名は `domus-app`、`domus-ui`、`domus-docreader`、`domus-sandbox` です。レジストリは `DOMUS_IMAGE_PREFIX` で指定します。ソースの変更だけではイメージは公開されません。

## カスタマイズ範囲

ナレッジベース、チャット、エージェントと共通実行機能を維持し、共有スペース管理、自動化、独立したツールボックス画面、一部の連携入口を削除しています。過去の資料に記載された機能が本版に含まれるとは限りません。

## ライセンスと互換性

原著作者と依存コンポーネントのライセンス情報は [LICENSE](LICENSE) と [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) を参照してください。実際のモジュールパス、既存データの識別子、互換設定キーは変更していません。
