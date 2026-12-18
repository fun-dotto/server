package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/otelconnect"
	firebaseAdmin "firebase.google.com/go/v4"
	"github.com/joho/godotenv"

	"github.com/fun-dotto/server/gen/app/v1/appv1connect"
	"github.com/fun-dotto/server/internal/modules/appapi/auth"
	"github.com/fun-dotto/server/internal/modules/appapi/handler"
	"github.com/fun-dotto/server/internal/shared/academiccalendar"
	"github.com/fun-dotto/server/internal/shared/cfaccess"
	"github.com/fun-dotto/server/internal/shared/db"
	"github.com/fun-dotto/server/internal/shared/interceptor"
	"github.com/fun-dotto/server/internal/shared/logging"
	"github.com/fun-dotto/server/internal/shared/microcms"
	"github.com/fun-dotto/server/internal/shared/server"
	"github.com/fun-dotto/server/internal/shared/telemetry"
)

const (
	handlerTimeout           = 15 * time.Second
	telemetryShutdownTimeout = 2 * time.Second
)

func main() {
	logging.Setup()

	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found: %v", err)
	}

	ctx := context.Background()

	// server.Run が SIGTERM で戻った後に未送信のテレメトリを送り切る。Cloud Run の猶予（10 秒）から
	// server の shutdownTimeout（8 秒）を引いた残りに収める。
	shutdownTelemetry, err := telemetry.Setup(ctx, "app-api")
	if err != nil {
		log.Fatalf("Failed to initialize telemetry: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), telemetryShutdownTimeout)
		defer cancel()
		if err := shutdownTelemetry(ctx); err != nil {
			log.Printf("Failed to shut down telemetry: %v", err)
		}
	}()

	firebaseApp, err := firebaseAdmin.NewApp(ctx, nil)
	if err != nil {
		log.Fatalf("Failed to initialize Firebase app: %v", err)
	}
	appCheckClient, err := firebaseApp.AppCheck(ctx)
	if err != nil {
		log.Fatalf("Failed to initialize App Check client: %v", err)
	}
	authClient, err := firebaseApp.Auth(ctx)
	if err != nil {
		log.Fatalf("Failed to initialize Auth client: %v", err)
	}

	// Cloudflare Access を経由したリクエストは App Check の検証を省略する。
	// Access をかけていない環境（prd）では検証しない。
	var cfAccess auth.CFAccessVerifier
	if os.Getenv("CF_ACCESS_ENABLED") == "true" {
		v, err := cfaccess.NewVerifier(os.Getenv("CF_ACCESS_ISSUER"), os.Getenv("CF_ACCESS_AUD"))
		if err != nil {
			log.Fatalf("Failed to initialize Cloudflare Access verifier: %v", err)
		}
		cfAccess = v
	}

	// 許可されたサービス（Web）からの Google ID トークン付きリクエストは App Check の検証を省略する。
	service, err := auth.NewGoogleServiceVerifier(os.Getenv("ID_TOKEN_AUDIENCE"), os.Getenv("ID_TOKEN_ALLOWED_SERVICE_ACCOUNTS"))
	if err != nil {
		log.Fatalf("Failed to initialize service ID token verifier: %v", err)
	}

	conn, err := db.ConnectWithConnectorIAMAuthN()
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer func() {
		if err := db.Close(conn); err != nil {
			log.Printf("Failed to close database: %v", err)
		}
	}()

	calendar, err := academiccalendar.Load()
	if err != nil {
		log.Fatalf("Failed to load academic calendar: %v", err)
	}

	// microCMS が未設定でも App API 全体は起動させ、ListArticles だけ UNAVAILABLE にする。
	var articles handler.ArticleLister
	var articleBaseURL string
	if c, err := microcms.NewClientFromEnv(); err != nil {
		log.Printf("Warning: articles are unavailable: %v", err)
	} else if u, err := microcms.ArticleBaseURLFromEnv(); err != nil {
		log.Printf("Warning: articles are unavailable: %v", err)
	} else {
		articles, articleBaseURL = c, u
	}

	h := handler.New(conn, calendar, articles, articleBaseURL)

	appCheck := auth.FirebaseAppCheckVerifier{Client: appCheckClient, AllowedAppIDs: allowedAppIDs()}
	mux := http.NewServeMux()
	otelInterceptor, err := otelconnect.NewServerInterceptor()
	if err != nil {
		log.Fatalf("Failed to initialize otelconnect interceptor: %v", err)
	}
	srv := connect.NewServer(
		otelInterceptor,
		interceptor.Timeout(handlerTimeout),
		interceptor.RecordError(),
		auth.NewInterceptor(appCheck, cfAccess, service, auth.FirebaseIDTokenVerifier{Client: authClient}),
	)
	appv1connect.RegisterArticleServiceHandler(srv, h)
	appv1connect.RegisterCancelledClassServiceHandler(srv, h)
	appv1connect.RegisterCourseRegistrationServiceHandler(srv, h)
	appv1connect.RegisterMakeupClassServiceHandler(srv, h)
	appv1connect.RegisterPersonalCalendarItemServiceHandler(srv, h)
	appv1connect.RegisterReservationServiceHandler(srv, h)
	appv1connect.RegisterRoomChangeServiceHandler(srv, h)
	appv1connect.RegisterSubjectServiceHandler(srv, h)
	appv1connect.RegisterTimetableItemServiceHandler(srv, h)
	appv1connect.RegisterUserServiceHandler(srv, h)
	appv1connect.RegisterFcmTokenServiceHandler(srv, h)
	// バスの運行情報・学食のメニューは未実装（UNIMPLEMENTED を返す）。
	appv1connect.RegisterBusTripServiceHandler(srv, appv1connect.UnimplementedBusTripServiceHandler{})
	appv1connect.RegisterBusTimetableStopServiceHandler(srv, appv1connect.UnimplementedBusTimetableStopServiceHandler{})
	appv1connect.RegisterMenuItemServiceHandler(srv, appv1connect.UnimplementedMenuItemServiceHandler{})
	connecthttp.Mount(mux, srv, connecthttp.WithReadMaxBytes(0))

	if err := server.Run(telemetry.Handler(logging.Middleware(mux)), server.Addr()); err != nil {
		log.Fatalf("Server exited with error: %v", err)
	}
}

// allowedAppIDs は APP_CHECK_ALLOWED_APP_IDS のカンマ区切りの Firebase アプリ ID を集合にして返す。
// 未設定の場合はアプリ ID の制限をかけない。
func allowedAppIDs() map[string]bool {
	var ids map[string]bool
	for id := range strings.SplitSeq(os.Getenv("APP_CHECK_ALLOWED_APP_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			if ids == nil {
				ids = map[string]bool{}
			}
			ids[id] = true
		}
	}
	return ids
}
