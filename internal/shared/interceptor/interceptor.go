// Package interceptor は Connect の Unary Interceptor のうち、各 API で共通して使うものを提供する。
package interceptor

import (
	"context"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/fun-dotto/server/internal/shared/logging"
)

// Timeout は 1 リクエストあたりの処理時間の上限を設ける。
func Timeout(d time.Duration) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			ctx, cancel := context.WithTimeout(ctx, d)
			defer cancel()
			return next(ctx, spec, stream)
		}
	}
}

// RecordError は RPC のエラーをアクセスログに記録する。
// アクセスログに含めるには logging.Middleware を通ったリクエストである必要がある。
func RecordError() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			err := next(ctx, spec, stream)
			if err != nil {
				logging.RecordError(ctx, err)
			}
			return err
		}
	}
}
