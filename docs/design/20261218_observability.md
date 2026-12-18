# OpenTelemetry・Prometheus・Grafana によるオブザーバビリティの整備

## 背景

現状、運用時に見られるのは Cloud Logging のログだけで、次のことがわからない。

- API ごと・RPC メソッドごとのリクエスト数、エラー率、レイテンシの推移
- 遅いリクエストのうち、どこ（DB・Firebase・microCMS）で時間がかかっているか
- DB コネクションプールの使用状況（`MaxOpenConns=20` に張り付いていないか）
- バッチジョブ（`build-class-change-notifications-job` / `dispatch-notifications-job`）がいつ成功し、何件送ったか（ログの `dispatch summary` を目で見るしかない）
- 異常に気付く手段（アラート）がない

OpenTelemetry（以下 OTel）で計装し、メトリクスを Prometheus に、ダッシュボードとアラートを Grafana に集約する。

## 要件

- アプリは OTel SDK で計装し、特定のバックエンドに依存しない（OTLP で送る）。
- メトリクスは Prometheus に保存し、PromQL で参照できる。
- ダッシュボードとアラートは Grafana で管理する。設定はコードで管理し、PR でレビューする。
- トレースとログを相互に辿れる（ログから該当リクエストのトレースへ、トレースから該当ログへ）。
- データベースには既存の Cloud SQL インスタンス（`swift2023groupc:asia-northeast1:dotto`）を使う。新たな DB インスタンスは立てない。
- 監視基盤の実行環境は Cloud Run と Compute Engine の費用を比較して決める。
- 監視基盤は dev / stg / prd で 1 つを共有し、ラベル（`deployment.environment.name`）で環境を区別する。

### 対象外

- ログ基盤の移行。ログは引き続き Cloud Logging に出力する（Grafana からは参照のみ）。
- クライアント（モバイルアプリ・Web）の計装。
- SLO の策定。まずは計測とアラートの土台を作り、数か月の実績値から SLO を決める。

## 現状

| 項目 | 現状 |
| --- | --- |
| 実行環境 | `admin-api` / `app-api` は Cloud Run Service、`*-job` は Cloud Run Job。1 つのイメージを共有する |
| DB | Cloud SQL for PostgreSQL 18。インスタンスは 1 つで、環境は DB 名で分離（`dotto` / `dotto_stg` / `dotto_dev`）。Public IP、IAM 認証 |
| DB 接続 | `cloudsqlconn` + pgx（`database/sql` 経由）+ GORM。`internal/shared/db` |
| ログ | `log/slog` の JSON を Cloud Logging に出力（`internal/shared/logging`）。`logging.Middleware` が `X-Cloud-Trace-Context` / `traceparent` をパースし、ログに trace ID を載せている |
| トレース | Cloud Run が自動で作るリクエスト単位のスパンのみ。アプリ内のスパン（DB・外部 API）はない |
| メトリクス | Cloud Run / Cloud SQL の組み込みメトリクス（Cloud Monitoring）のみ。アプリ固有のメトリクスはない |
| インフラのコード | GCP リソースは別リポジトリ（infra）の Terraform で管理 |

## 全体構成

```mermaid
flowchart LR
  subgraph CR[Cloud Run]
    A1[app-api]
    A2[admin-api]
    J1[build-class-change-notifications-job]
    J2[dispatch-notifications-job]
  end

  subgraph VM[Compute Engine: obs-1 e2-small]
    C[OTel Collector]
    P[(Prometheus)]
    G[Grafana]
    PX[Cloud SQL Auth Proxy]
    CF[cloudflared]
  end

  SQL[(Cloud SQL<br/>既存インスタンス)]
  CT[Cloud Trace]
  CL[Cloud Logging]
  CM[Cloud Monitoring]
  U((開発者))

  A1 & A2 & J1 & J2 -- OTLP/gRPC<br/>Direct VPC egress --> C
  A1 & A2 & J1 & J2 -- stdout JSON --> CL
  C -- metrics<br/>OTLP/HTTP --> P
  C -- traces --> CT
  G --> P
  G --> CT
  G --> CL
  G --> CM
  G -- 設定・状態 --> PX
  G -- 業務 KPI（読み取り専用） --> PX
  PX -- IAM 認証 --> SQL
  U -- Cloudflare Access --> CF --> G
```

| シグナル | 経路 | 保存先 | Grafana のデータソース |
| --- | --- | --- | --- |
| メトリクス | アプリ → Collector → Prometheus（OTLP 受信） | Prometheus（VM のディスク、30 日） | Prometheus |
| トレース | アプリ → Collector → Cloud Trace | Cloud Trace | Google Cloud Trace |
| ログ | アプリ → stdout → Cloud Logging（現状どおり） | Cloud Logging | Google Cloud Logging |
| GCP のメトリクス（Cloud Run / Cloud SQL） | 組み込み | Cloud Monitoring | Google Cloud Monitoring |
| Grafana の設定・アラート状態 | Grafana → Auth Proxy → Cloud SQL | 既存インスタンスの新規 DB `grafana` | — |
| 業務 KPI（登録ユーザー数、通知送信数など） | Grafana → Auth Proxy → Cloud SQL | 既存 DB（読み取り専用ロール） | PostgreSQL |

## 実行環境の選定（Cloud Run と Compute Engine）

### 前提

- 監視基盤のうち **Prometheus は常時稼働かつ永続ディスクが必要**。TSDB はローカルの POSIX ファイルシステムを前提とし、Cloud Storage FUSE のようなオブジェクトストレージ上での運用はサポートされない。
- **Grafana のアラートは Grafana プロセス内で評価する**ため、アラートを使う以上 Grafana も常時稼働が必要（ゼロスケールできない）。
- Collector は Cloud Run のアプリから常に受信できる必要がある。
- 規模は小さい（メトリクスの系列数は数千〜1 万程度を想定。「カーディナリティ」参照）。

### 費用の比較

asia-northeast1 の公開価格による月額の概算（USD、730 時間/月、税抜、無料枠・割引を除く）。**実装前に GCP の料金計算ツールで再確認する。**

#### A. Compute Engine に集約（Collector・Prometheus・Grafana を 1 台の VM で動かす）

| 項目 | 構成 | 月額（概算） |
| --- | --- | --- |
| VM | e2-small（2 vCPU 共有、2 GB） | 約 $16 |
| ブートディスク + データ | pd-balanced 30 GB | 約 $4 |
| 外部 IPv4（送信専用、受信は全拒否） | 1 個 | 約 $4 |
| スナップショット | 日次、7 世代 | 約 $1 |
| **合計** | | **約 $25** |

メモリが足りなければ e2-medium（4 GB、約 $32）に上げる。その場合の合計は約 $41。1 年の確約利用割引（CUD）でさらに下げられる。

#### B. Cloud Run に集約（それぞれを Cloud Run Service で動かす）

常時稼働が必要なため、いずれもインスタンスベースの課金（CPU 常時割り当て）・最小インスタンス数 1 になる（CPU $0.000018/vCPU 秒、メモリ $0.000002/GiB 秒）。

| 項目 | 構成 | 月額（概算） |
| --- | --- | --- |
| Prometheus | 1 vCPU / 2 GiB、最小 1 | 約 $58 |
| Grafana | 1 vCPU / 1 GiB、最小 1 | 約 $53 |
| Collector | 1 vCPU / 0.5 GiB、最小 1 | 約 $50 |
| Prometheus の永続化 | Filestore（Basic HDD、最小 1 TiB） | 約 $200 以上 |
| **合計** | | **約 $160（永続化なし）〜 $360 以上（永続化あり）** |

永続化しない場合、Prometheus はインスタンスの再起動・デプロイのたびに全データを失う。

#### 費用以外の比較

| 観点 | A. Compute Engine | B. Cloud Run |
| --- | --- | --- |
| Prometheus の永続化 | 永続ディスクをそのまま使える | Filestore が必要（高価）。GCS FUSE は TSDB 非対応 |
| 運用の手間 | OS の更新、Docker の管理が必要 | OS 管理は不要 |
| 可用性 | 単一 VM。ゾーン障害・メンテナンスで停止しうる（ライブマイグレーションあり） | マネージド |
| アプリからの到達性 | 内部 IP に Direct VPC egress で送る | Collector を公開するか、内部 ingress + VPC 経由で送る |

### 決定

**A. Compute Engine（e2-small 1 台）を採用する。**

- 費用が B の 1/6 以下で、Prometheus の永続化を素直に実現できる。
- 監視基盤の停止はサービスの停止に直結しない。単一 VM の可用性で許容できる（停止は Cloud Monitoring の稼働時間チェックで検知する。「監視基盤自体の監視」参照）。
- 運用の手間は、コンテナイメージのタグ固定と、OS は Container-Optimized OS 相当の最小構成（下記）にすることで抑える。

#### 不採用とした案

- **Cloud Run の Collector サイドカー**: Google 推奨の構成だが、サイドカーの CPU・メモリがアプリのインスタンスごとに課金され、アプリのスケールに比例して費用が増える。送信先の Collector を VM に 1 つ置けば足りる。
- **Google Cloud Managed Service for Prometheus**: PromQL 互換でサーバー管理が不要。現在の規模なら月数ドルと安いが、費用がサンプル数（系列数 × 送信頻度）に比例し、カーディナリティの増加がそのまま費用に跳ね返る。Prometheus を自前で持つ方針とし、運用負荷が問題になったら移行を検討する（PromQL とダッシュボードはそのまま使える）。
- **トレースを Grafana Tempo に保存**: VM のディスクと運用対象が増える。Cloud Trace は無料枠（月 250 万スパン）に収まる見込みで、既存の Cloud Logging のログと trace ID で自動的に紐づく。

## Cloud SQL の利用

既存のインスタンスを次の 2 つの用途で使う。

### 1. Grafana のバックエンド DB

- 新規 DB `grafana` を作り、Grafana の設定（ダッシュボード・ユーザー・アラートの状態）を保存する。VM のディスクを失っても Grafana の状態は残り、バックアップは既存の Cloud SQL のバックアップに乗る。
- VM 上の Cloud SQL Auth Proxy（`--auto-iam-authn`）経由で、VM のサービスアカウントの IAM ユーザーとして接続する。パスワードは持たない。
- Grafana のコネクションは `max_open_conn = 5` に絞る。アプリ（インスタンスあたり最大 20）と `max_connections` を共有するため。

### 2. 業務 KPI のデータソース（読み取り専用）

- 登録ユーザー数、FCM トークン数、通知の送信待ち・送信済み件数など、DB を集計すれば出る値は Grafana の PostgreSQL データソースで直接参照する。メトリクスとしてアプリから出す必要はない。
- prd を含む各環境の DB に読み取り専用ロール `observability_reader`（NOLOGIN）を作り、対象テーブルへの `SELECT` を付与する。ロールの作成と `GRANT` はマイグレーションで行い（権限付与はマイグレーションに内包する方針のため）、VM の IAM ユーザーへのロールの付与は infra の Terraform（`database_roles`）で行う。
- 本番 DB への負荷を抑えるため、ロールに `statement_timeout = '5s'` を設定し、ダッシュボードの自動更新間隔は 5 分以上にする。

## アプリケーションの計装

### `internal/shared/telemetry`（新規）

OTel の初期化を 1 か所にまとめ、全 `cmd`（API・ジョブ）から呼ぶ。

```go
// shutdown は未送信のテレメトリを送り切ってから返る。プロセス終了前に必ず呼ぶ。
shutdown, err := telemetry.Setup(ctx, "app-api")
```

- **Resource**: `service.name`（`cmd` 名）、`service.version`（Cloud Run のリビジョン名 `K_REVISION`、Job は実行名 `CLOUD_RUN_EXECUTION`。デプロイごとに一意になる）、`service.instance.id`（プロセスの起動時に生成するランダムな ID）。`deployment.environment.name` は標準の環境変数 `OTEL_RESOURCE_ATTRIBUTES` で Cloud Run に設定する（例: `deployment.environment.name=prd`）。
- **Exporter**: OTLP/gRPC。送信先は標準の環境変数 `OTEL_EXPORTER_OTLP_ENDPOINT` で指定する。**未設定の場合は no-op にする**（ローカル開発・テストで何も起動しなくて済むように）。
- **トレース**: `BatchSpanProcessor`。サンプラーは `parentbased_traceidratio` とし、比率は `OTEL_TRACES_SAMPLER_ARG` で環境ごとに設定する（初期値: 全環境 1.0。prd のトラフィックは 1 日 2 万リクエスト未満のため、全件残しても Cloud Trace の無料枠にほぼ収まる。「その他の費用」参照）。
- **プロパゲーター**: W3C Trace Context + Baggage。Cloud Run のフロントエンドが付ける `traceparent` を親にするため、Cloud Run が作るスパンとアプリのスパンが 1 つのトレースになる。エクスポーターを作らない場合もプロパゲーターは設定し、ログを Cloud Run のトレースに紐づける（従来の `X-Cloud-Trace-Context` のパースは廃止する）。
- **メトリクス**: `PeriodicReader`（30 秒間隔）、**累積（cumulative）テンポラリティ**。Prometheus の OTLP 受信は累積を前提とするため。また、`admin-api` / `app-api` はリクエストベース課金で、リクエスト外では CPU が絞られ定期送信が遅れることがあるが、累積値なら遅れても欠損にならない（次の送信で追いつく）。メトリクスの鮮度のためだけにインスタンスベース課金へは切り替えない。
- **ランタイム**: `go.opentelemetry.io/contrib/instrumentation/runtime` で Go のランタイムメトリクス（GC、ゴルーチン数、ヒープ）を出す。

### 計装する箇所

| 対象 | 方法 | 得られるもの |
| --- | --- | --- |
| HTTP（全体） | `otelhttp.NewHandler` で `logging.Middleware` の外側を包む | `http.server.request.duration`、ルートスパン |
| Connect RPC | `connectrpc.com/otelconnect` のインターセプター（connect-go v2 対応版） | `rpc.server.duration`（`rpc.service` / `rpc.method` / `rpc.connect_rpc.error_code`）、RPC スパン |
| DB クエリ | pgx の `ConnConfig.Tracer` に `otelpgx` を設定（`internal/shared/db`） | クエリごとのスパン（SQL 文はパラメータを含めない）、操作（SELECT など）ごとの所要時間 |
| DB コネクションプール | `sql.DBStats` を `otelsql.RegisterDBStatsMetrics` で公開 | 使用中・アイドル・待ち回数・待ち時間 |
| Cloud SQL Connector | 計装しない。`cloudsqlconn` は OTel ではなく組み込みのメトリクス（既定で有効）を Cloud Monitoring に直接送るため、Grafana の Cloud Monitoring データソースで見る | ダイヤル回数・レイテンシ |
| 外部 API（Firebase、microCMS） | `otelhttp.NewTransport` を HTTP クライアントに設定 | 外部呼び出しのスパンとレイテンシ |
| バッチジョブ | 手動の計装（下記） | 実行結果・件数・最終成功時刻 |

GORM の層ではなく pgx の層で計装するのは、GORM を経由しないクエリ（`Raw`・`Exec`）も漏れなく拾うため。

### バッチジョブのメトリクス

ジョブは数秒〜数分で終了するため、終了時に `shutdown` で確実に送信する。**現状の `main` は `log.Fatalf`（`os.Exit`）で終了し `defer` が実行されないため、`run() error` を `main` から呼ぶ形に変え、`shutdown` を必ず通す。**

| メトリクス | 種類 | ラベル | 用途 |
| --- | --- | --- | --- |
| `dotto_job_runs_total` | Counter | `job`、`result`（success / failure） | 失敗の検知 |
| `dotto_job_duration_seconds` | Histogram | `job` | 実行時間の推移 |
| `dotto_job_last_success_timestamp_seconds` | Gauge | `job` | 「一定時間成功していない」の検知 |
| `dotto_notifications_dispatched_total` | Counter | `result`（sent / no_token / failed） | 現状の `dispatch summary` の置き換え |
| `dotto_class_change_notifications_enqueued_total` | Counter | `source_type`（cancelled / makeup / room_change） | 生成件数 |

ジョブのメトリクスは送信後に更新が止まるため、Prometheus では 5 分で stale になる。アラートでは `max_over_time(dotto_job_last_success_timestamp_seconds[26h])` のように範囲で評価する。

### ログとトレースの紐づけ

- `logging.Middleware` の trace ID を、ヘッダーのパース（`parseTrace`）ではなく OTel のスパンコンテキスト（`trace.SpanContextFromContext`）から取る。これにより、ログの `logging.googleapis.com/trace` / `spanId` がアプリで作ったスパンを指すようになる。
- ハンドラー内の `slog.*Context` のログにも trace ID / span ID が付くよう、slog のハンドラーでコンテキストから付与する。
- ジョブのログにも、ジョブ全体のルートスパンの trace ID を付ける。

### カーディナリティ

Prometheus の負荷と Grafana の応答速度を保つため、ラベルの値は有限集合に限る。

- 使ってよい: サービス名、環境、RPC のサービス名・メソッド名（admin-api / app-api 合わせて約 150）、Connect のエラーコード（16 種類）、HTTP のステータスコード、ジョブ名。
- 使わない: ユーザー ID、リソース ID、生の URL パス、SQL 文、エラーメッセージ。これらはトレースとログで追う。
- `service.instance.id` はカウンターの累積値を正しく合算するために残す。Cloud Run のインスタンスの入れ替わりで系列が増えるが、保持期間 30 日で上限がかかる。
- 見積もり: RPC のヒストグラム（約 150 メソッド × バケット 12 × エラーコード数種 × 環境 3）が大半で、同時に存在する系列は 1 万程度に収まる見込み。Prometheus の `prometheus_tsdb_head_series` を監視し、5 万を超えたら見直す。

## 監視基盤（VM）

### 構成

| コンテナ | 役割 | 公開範囲 |
| --- | --- | --- |
| `otel/opentelemetry-collector-contrib` | OTLP を受信し、メトリクスを Prometheus へ、トレースを Cloud Trace へ送る | VPC 内部 IP の 4317 のみ（Cloud Run の Direct VPC egress のサブネットから） |
| `prom/prometheus`（3.x） | `--web.enable-otlp-receiver` で Collector から受信。保持 30 日・最大 20 GB | VM 内のみ |
| `grafana/grafana` | ダッシュボード・アラート | VM 内のみ（cloudflared 経由で公開） |
| `cloud-sql-proxy` | Grafana から Cloud SQL への接続（`--auto-iam-authn`） | VM 内のみ |
| `cloudflared` | Grafana を Cloudflare Tunnel で公開 | 送信のみ |
| `node-exporter` | VM 自体のメトリクス | VM 内のみ |

- OS は Debian 12 の最小構成 + Docker Compose。コンテナイメージはタグをダイジェストで固定し、Renovate で更新する。
- VM のファイアウォールは受信を全拒否し、例外は Direct VPC egress のサブネットから 4317 への通信のみ。SSH は IAP 経由に限る。外部 IP は送信（イメージの取得、cloudflared、Google API）にのみ使う。

### Collector の設定方針

- `memory_limiter` → `batch` の順で処理する。
- メトリクスは `otlphttp` エクスポーターで Prometheus の `/api/v1/otlp` に送る。Prometheus 側で `deployment.environment.name`・`service.version` をラベルに昇格する（`otlp.promote_resource_attributes`）。
- トレースは `googlecloud` エクスポーターで Cloud Trace に送る。VM のサービスアカウントで認証するため、アプリに Cloud Trace の権限は不要。

### Grafana

- `grafana.<既存のドメイン>` のサブドメインを作り、Grafana 専用の Cloudflare Access アプリケーションとポリシーを新設する（app-api の dev / stg の Access とは分ける）。
- 認証は Cloudflare Access に任せ、Grafana は auth proxy モードで `Cf-Access-Authenticated-User-Email` ヘッダーのユーザーとしてログインさせる（Grafana 自体のパスワードは使わない）。
- データソース・ダッシュボード・アラートルールはファイルでプロビジョニングし、UI からは編集させない。変更は PR で行う。
- アラートの通知先は Slack（Incoming Webhook）。Webhook の URL は Secret Manager に置き、VM のサービスアカウントで読み出して Grafana の環境変数に渡す（リポジトリには置かない）。

### サービスアカウント（VM）の権限

| ロール | 用途 |
| --- | --- |
| `roles/cloudtrace.agent` | Collector からトレースを書き込む |
| `roles/cloudtrace.user` | Grafana からトレースを読む |
| `roles/logging.viewer` | Grafana からログを読む |
| `roles/monitoring.viewer` | Grafana から Cloud Run / Cloud SQL のメトリクスを読む |
| `roles/cloudsql.client`、`roles/cloudsql.instanceUser` | Auth Proxy で IAM 認証する |

### バックアップと障害時の扱い

- Grafana の状態は Cloud SQL にあるため、VM を作り直しても失われない。
- Prometheus のデータは永続ディスクの日次スナップショット（7 世代）で保護する。失っても監視の再開は可能で、過去データの欠損として許容する。
- VM の停止中はアプリのメトリクス送信が失敗するが、アプリ側は送信失敗をログに出すだけで処理は継続する（OTel SDK の既定動作）。

### 監視基盤自体の監視

監視基盤が止まるとアラートも止まるため、外側から監視する。

- Cloud Monitoring の稼働時間チェック（Grafana の公開 URL）と、VM の停止を Cloud Monitoring のアラートで通知する（どちらも無料枠内）。
- Grafana のアラートで Collector のエクスポート失敗（`otelcol_exporter_send_failed_*`）と Prometheus のディスク使用率を監視する。

## ネットワーク（Cloud Run → VM）

- `admin-api` / `app-api` / 各ジョブに **Direct VPC egress** を設定し（VPC は既存のものを使い、asia-northeast1 のサブネットに VM と Cloud Run を置く）、`--vpc-egress=private-ranges-only` にする。内部 IP 宛ての通信だけが VPC を通り、Firebase・microCMS・Cloud SQL（Public IP）への通信は従来どおり。
- Direct VPC egress 自体に追加費用はかからない（同一リージョン内のゾーン間転送のみ課金されるが、OTLP の量は月 1 GB 未満の見込み）。
- `OTEL_EXPORTER_OTLP_ENDPOINT=http://<VM の内部 IP>:4317` を各サービス・ジョブの環境変数に設定する。VPC 内の通信のため TLS は使わない。

## その他の費用

| 項目 | 見込み |
| --- | --- |
| Cloud Trace | 月 250 万スパンまで無料、超過分は 100 万スパンあたり $0.20。スパン数 ≒ リクエスト数 × (1 + DB クエリ数 + 外部呼び出し数)。prd は 1 日 2 万リクエスト未満で、1 リクエスト約 4 スパンとすると月 240 万スパン以下（dev / stg は微量）。上限近くでも超過は月 $1 未満。取り込み量を見て、超過が続くなら比率を下げる |
| Cloud Logging | 変化なし（trace のフィールドが付くのみ） |
| Cloud Monitoring | Grafana からの読み取り API 呼び出し。ダッシュボードの更新間隔次第で、無料枠に収まる想定（実装時に確認） |
| Cloud SQL | DB `grafana` の追加分の容量のみ（数十 MB） |
| ネットワーク | Cloud Run → VM の OTLP は月 1 GB 未満 |

**全体で月 $25〜$45 程度**（VM のサイズと Cloud Trace の超過次第）。

## 初期のダッシュボードとアラート

### ダッシュボード

1. **API 概要**（環境で切り替え）: RPC メソッドごとのリクエスト数・エラー率・p50 / p95 / p99 レイテンシ、Connect エラーコードの内訳。
2. **DB**: コネクションプール（使用中 / 最大 20、待ち回数・待ち時間）、遅いクエリのトレースへのリンク、Cloud SQL の CPU・メモリ・接続数・ディスク（Cloud Monitoring）。
3. **バッチジョブ**: 実行結果、実行時間、最終成功時刻、通知の送信件数の推移。
4. **業務 KPI**: 登録ユーザー数、FCM トークン数、通知の送信待ち件数（Cloud SQL）。
5. **監視基盤**: Collector の受信・送信・失敗、Prometheus の系列数・ディスク、VM の CPU・メモリ。

### アラート（prd のみ通知、dev / stg はダッシュボードで確認）

| アラート | 条件（初期値） |
| --- | --- |
| API のエラー率 | `internal` / `unknown` / `unavailable` / `deadline_exceeded` の割合が 5 分間 5% 超 |
| API のレイテンシ | p95 が 10 分間 1 秒超 |
| DB のコネクション待ち | プールの待ち回数が 5 分間増え続ける |
| ジョブの失敗 | `dotto_job_runs_total{result="failure"}` の増加 |
| ジョブの停止 | 最終成功から一定時間経過（閾値はジョブのスケジュールに合わせる） |
| 監視基盤 | Collector のエクスポート失敗、Prometheus のディスク使用率 80% 超 |

閾値は運用しながら調整する。

## 実装の進め方

| フェーズ | 内容 | リポジトリ |
| --- | --- | --- |
| 1 | VM・ファイアウォール・サービスアカウント・Cloudflare Tunnel、Cloud SQL の DB `grafana` と IAM ユーザー、Cloud Run の Direct VPC egress | infra |
| 2 | VM 上の Compose・Collector・Prometheus・Grafana の設定、デプロイ用ワークフロー | server（`observability/`） |
| 3 | `internal/shared/telemetry`、HTTP・Connect・DB の計装、ログとトレースの紐づけ。dev → stg → prd の順に `OTEL_EXPORTER_OTLP_ENDPOINT` を設定して有効化 | server |
| 4 | ジョブの計装（`run() error` への書き換えを含む） | server |
| 5 | `observability_reader` のマイグレーション、ダッシュボードとアラートのプロビジョニング | server |

VM 上の設定（Compose・Collector・Prometheus・Grafana のプロビジョニング）は、メトリクス名やダッシュボードがアプリのコードと一緒に変わるため、このリポジトリの `observability/` に置く。`observability/` への変更を main にマージしたら、GitHub Actions から IAP 経由で VM に反映する（`docker compose up -d`）。GCP リソースは infra の Terraform で管理する。

ローカル開発では、`OTEL_EXPORTER_OTLP_ENDPOINT` を設定しなければ計装は no-op になる。手元で確認したい場合のために、`observability/` の Compose をローカルで起動する mise タスクを用意する（トレースは Cloud Trace の代わりに Collector の `debug` エクスポーターに出す）。

## 決定事項

設計時に未決だった事項は次のとおり決めた。

| 事項 | 決定 |
| --- | --- |
| アラートの通知先 | Slack（Incoming Webhook） |
| Cloud Run の課金モード | リクエストベース（現状のまま）。メトリクスの送信遅れは累積テンポラリティで許容する |
| Direct VPC egress に使う VPC | 既存の VPC を使う |
| prd のトラフィック量 | 1 日 2 万リクエスト未満。トレースのサンプリング比率は全環境 1.0 で始める |
| Grafana の公開 | サブドメインを作り、Grafana 専用の Cloudflare Access アプリケーションを新設する |
