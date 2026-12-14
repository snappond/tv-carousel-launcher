# tv-carousel-launcher

ランチャーサーバー、カルーセル、Web管理画面、REST APIを提供します。

## 公開イメージの起動

```bash
docker compose up -d
```

`http://localhost:8080/` を開きます。管理画面は `http://localhost:8080/admin/` です。
ComposeはGHCRの`ghcr.io/snappond/tv-carousel-launcher:v0.0.1`を利用します。

## ソースからの開発起動

```bash
docker build -t tv-carousel-launcher:dev .
docker run --rm -p 8080:8080 -v launcher-data:/data tv-carousel-launcher:dev
```

Git tag `v*` をpushするとGitHub ActionsがGHCRへバージョンタグ付きイメージと`latest`を公開します。

## 環境変数

- `PORT`（既定: 8080）
- `DATA_DIR`（既定: /data）
- `PRESETS_DIR`（既定: /app/presets）
- `ICON_FETCH_TIMEOUT`（既定: 5s）
- `MAX_UPLOAD_SIZE_MB`（既定: 5）

データはDockerボリューム `launcher-data` に保存されます。
