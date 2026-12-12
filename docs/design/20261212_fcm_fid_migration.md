# FCM の Registration Token から FID への移行

## 背景

Firebase Cloud Messaging（FCM）は、端末を識別する手段を Registration Token から Firebase Installation ID（FID）へ切り替えている。

- クライアント SDK（Android の firebase-messaging 25.1.0 以降など）は `getToken` / `onNewToken` を非推奨とし、代わりに `register()` / `onRegistered()` で FID を返す
- HTTP v1 API の `Message` に送信先を表す `fid` フィールドが追加された。移行期間中は `token` フィールドでも FID を受け付けるが、`token` は非推奨で、将来削除される（削除日は未定）
- Registration Token による登録・送信は当面はこれまでどおり動く。期限が決まっていないので、段階的に移行する

参考: [Send a message using Firebase Admin SDK](https://firebase.google.com/docs/cloud-messaging/send/admin-sdk)、[Best practices for FCM registration management](https://firebase.google.com/docs/cloud-messaging/manage-tokens)

## 現状

| 項目 | 実装 |
| --- | --- |
| DB | `fcm_tokens(token PK, user_id FK, created_at, updated_at)`（`internal/shared/model/fcm_token.go`） |
| App API | `FcmTokenService.RegisterFcmToken(token)`（`proto/app/v1/fcm_token.proto`）。ログイン中のユーザーにトークンを登録する |
| Admin API | `FcmTokenService` の CRUD（`proto/admin/v1/fcm_token.proto`）。識別子は `token` |
| 送信 | `NotificationService.sendToTokens`（`internal/modules/user/service/notification_dispatch.go`）。`messaging.MulticastMessage.Tokens` に 500 件ずつ詰めて `SendEachForMulticast` |
| 無効トークンの削除 | 未実装。送信に失敗しても `fcm_tokens` から消していない |

## 方針

1. Registration Token と FID は **同じテーブルに、種別の列を付けて保存する**。古いバージョンのアプリは移行後もしばらく Token を送ってくるので、両方を扱える状態を保つ
2. App API には FID 用の RPC を **追加** し、既存の `RegisterFcmToken` は残す（AIP-180 の後方互換性）
3. 送信時は種別に応じて `token` / `fid` を使い分ける
4. Token の受け付けを止めるのは、Token を送るアプリのバージョンが利用されなくなってから（または FCM が `token` を削除する日が決まってから）

### 採らなかった案

| 案 | 採らない理由 |
| --- | --- |
| FID も既存の `token` 列・`RegisterFcmToken` にそのまま入れる | 移行期間中は `token` フィールドで FID を送れるが、`token` 自体が削除予定。また、どちらの値か区別できないと、Token の廃止時に掃除できない |
| FID 用に別テーブル（`fcm_installations` など）を作る | 送信・管理のコードが 2 系統になる。1 端末が Token から FID に移ると両テーブルに行が残り、重複送信の制御が複雑になる |
| 一度に FID へ切り替える | ストアの更新に追従しない利用者に通知が届かなくなる |

## 変更点

### 1. DB

`fcm_tokens` に種別の列を追加する。既存の行はすべて Token なので、既定値で埋める。

```sql
ALTER TABLE "public"."fcm_tokens"
  ADD COLUMN "type" text NOT NULL DEFAULT 'REGISTRATION_TOKEN';
```

- 値は `REGISTRATION_TOKEN` / `INSTALLATION_ID`
- 主キーは `token` のまま。Token と FID は形式が違い衝突しないため、複合キーにしない
- テーブル名・列名（`fcm_tokens.token`）の変更は互換性の影響に見合わないため行わない。「FCM の宛先」を表す名前として扱う

### 2. App API

FID 用の RPC を追加する。

```proto
service FcmTokenService {
  rpc RegisterFcmToken(RegisterFcmTokenRequest) returns (RegisterFcmTokenResponse); // 既存（Token 用）
  // FID を登録する。存在しない場合は作成し、存在する場合は更新日時を更新する。
  // 他のユーザーに登録済みの FID の場合は PERMISSION_DENIED を返す。
  rpc RegisterFcmInstallation(RegisterFcmInstallationRequest) returns (RegisterFcmInstallationResponse);
  // FID の登録を解除する（ログアウト時など）。
  rpc UnregisterFcmInstallation(...) returns (...);
}
```

- RPC 名・リソース名は実装時に AIP-190 と照らして確定する
- アプリは FID に移行した時点で、同じ端末で以前に登録した Token を `old_token` として一緒に送り、サーバーはその Token の行を削除する。これにより、同じ端末に Token と FID の両方で二重に届くのを防ぐ（クライアントが旧 Token を取得できない場合は、下記の無効宛先の削除で自然に消えるのを待つ）
- 既存の `RegisterFcmToken` は `type = REGISTRATION_TOKEN` で保存する

### 3. Admin API

- `FcmToken` に `type`（enum `FcmTokenType`）を追加する。Create では必須、既存クライアントのために未指定（`FCM_TOKEN_TYPE_UNSPECIFIED`）は `REGISTRATION_TOKEN` として扱う
- List に種別で絞り込む手段は、移行状況の確認に必要になった時点で追加する

### 4. 送信

`sendToTokens` で宛先を種別ごとに分ける。

- `REGISTRATION_TOKEN`: これまでどおり `MulticastMessage.Tokens`
- `INSTALLATION_ID`: `Message.FID`（Go Admin SDK が対応していれば）を使い、`SendEach` で 500 件ずつ送る
- 1 ユーザーに Token と FID の両方がある場合も両方に送る（重複は上記の旧 Token 削除で抑える）

**要確認**: 現在の `firebase.google.com/go/v4` v4.19.0 が `fid` フィールドに対応しているか。未対応なら、

1. 対応版がリリースされるまで、移行期間の仕様に従い FID を `Tokens` に入れて送る（`type` は保存しておき、対応版で切り替える）
2. 上記が動かない場合は HTTP v1 API を直接呼ぶ

の順で検討する。どちらを採るかは実機で送信を確認してから決める。

### 5. 無効な宛先の削除

FID は再発行されることがあり（アプリの再インストール、データ消去など）、古い FID が残り続ける。これを機に、送信結果で無効と判定された宛先を削除する。

- `messaging.IsUnregistered(err)`（HTTP 404 `UNREGISTERED`）および `IsInvalidArgument` のうち宛先不正のものを削除対象とする
- Token にも同じ処理を適用する
- `updated_at` が一定期間（例: 270 日。FCM が非アクティブとみなす期間）更新されていない行を削除するバッチは、件数を見てから判断する

## 移行手順

| フェーズ | サーバー | アプリ |
| --- | --- | --- |
| 1 | DB に `type` を追加。無効宛先の削除を実装 | — |
| 2 | FID 登録 RPC、種別ごとの送信を実装・リリース | — |
| 3 | — | FID 登録に切り替えたバージョンをリリース（旧 Token を `old_token` で送る） |
| 4 | `type` ごとの件数・送信成功率を監視 | 強制アップデートの下限バージョンを上げる |
| 5 | Token の行が十分減ったら `RegisterFcmToken` を非推奨にし、Token 用の送信経路を削除 | — |

フェーズ 5 は FCM 側の `token` 削除日が発表された場合はそれに合わせて前倒しする。

## 未決事項

- Go Admin SDK の `fid` 対応状況（上記「送信」）
- iOS（APNs 経由）・Flutter プラグインでの FID 登録 API の提供状況と、アプリ側の移行時期
- `old_token` をクライアントから取得できるか（取得できない場合の二重送信をどこまで許容するか）
