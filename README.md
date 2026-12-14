# tv-carousel-launcher

ランチャーサーバー、カルーセル、Web管理画面、REST APIを提供します。

## 起動

```bash
docker compose up -d --build
```

`http://localhost:8080/` を開きます。管理画面は `http://localhost:8080/admin/` です。

## 環境変数

- `PORT`（既定: 8080）
- `DATA_DIR`（既定: /data）
- `PRESETS_DIR`（既定: /app/presets）
- `ICON_FETCH_TIMEOUT`（既定: 5s）
- `MAX_UPLOAD_SIZE_MB`（既定: 5）

データはDockerボリューム `launcher-data` に保存されます。
