// Package db は Cloud SQL Connector + IAM 認証で *gorm.DB を構築するための
// モジュラーモノリス共通の DB 接続ヘルパ。shared-go から取り込んだ実装を
// そのまま流用しており、コネクションプール設定 (MaxOpen=20 等) も踏襲する。
package db

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"os"
	"time"

	"cloud.google.com/go/cloudsqlconn"
	"github.com/XSAM/otelsql"
	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/fun-dotto/server/internal/shared/logging"
)

// TODO(server): ctx を引数で受け取って cloudsqlconn.NewDialer に渡す形に
// 直すか検討する (Notion 計画 §7-B)。現状 shared-go の互換性を優先して
// context.Background() を内部生成している。
func ConnectWithConnectorIAMAuthN() (*gorm.DB, error) {
	mustGetenv := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			log.Fatalf("Warning: %s environment variable not set.", k)
		}
		return v
	}

	var (
		dbUser                 = mustGetenv("DB_IAM_USER")
		dbName                 = mustGetenv("DB_NAME")
		instanceConnectionName = mustGetenv("INSTANCE_CONNECTION_NAME")
	)

	d, err := cloudsqlconn.NewDialer(
		context.Background(),
		cloudsqlconn.WithIAMAuthN(),
		cloudsqlconn.WithLazyRefresh(),
	)
	if err != nil {
		return nil, fmt.Errorf("cloudsqlconn.NewDialer: %w", err)
	}
	var opts []cloudsqlconn.DialOption
	dsn := fmt.Sprintf("user=%s database=%s", dbUser, dbName)
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}

	// GORM ではなく pgx の層で計装し、Raw / Exec を含むすべてのクエリを拾う。
	// クエリのパラメータは個人情報を含みうるため、スパンには載せない（otelpgx の既定）。
	config.Tracer = otelpgx.NewTracer(
		otelpgx.WithMetricOperationName(otelpgx.SQLOperationName),
		otelpgx.WithTracerAttributes(dbAttrs(dbName)...),
		otelpgx.WithMeterAttributes(dbAttrs(dbName)...),
	)

	config.DialFunc = func(ctx context.Context, network, instance string) (net.Conn, error) {
		return d.Dial(ctx, instanceConnectionName, opts...)
	}
	dbURI := stdlib.RegisterConnConfig(config)
	sqlDB, err := sql.Open("pgx", dbURI)
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}

	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	// プールの使用状況（MaxOpenConns に張り付いていないか、待ちが発生していないか）を見るため。
	if _, err := otelsql.RegisterDBStatsMetrics(sqlDB, otelsql.WithAttributes(dbAttrs(dbName)...)); err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("otelsql.RegisterDBStatsMetrics: %w", err)
	}

	db, err := gorm.Open(postgres.New(postgres.Config{
		Conn: sqlDB,
	}), &gorm.Config{
		Logger: logging.GormLogger(),
	})
	if err != nil {
		sqlDB.Close()
		return nil, fmt.Errorf("gorm.Open: %w", err)
	}
	return db, nil
}

func dbAttrs(dbName string) []attribute.KeyValue {
	return []attribute.KeyValue{
		semconv.DBSystemNamePostgreSQL,
		semconv.DBNamespace(dbName),
	}
}

func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}

	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("failed to get database instance: %w", err)
	}

	if err := sqlDB.Close(); err != nil {
		return fmt.Errorf("failed to close database: %w", err)
	}

	return nil
}
