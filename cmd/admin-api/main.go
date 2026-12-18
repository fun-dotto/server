package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/otelconnect"
	"github.com/joho/godotenv"

	"github.com/fun-dotto/server/gen/admin/v1/adminv1connect"
	"github.com/fun-dotto/server/internal/modules/adminapi/handler"
	"github.com/fun-dotto/server/internal/shared/cfaccess"
	"github.com/fun-dotto/server/internal/shared/db"
	"github.com/fun-dotto/server/internal/shared/interceptor"
	"github.com/fun-dotto/server/internal/shared/logging"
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

	// server.Run が SIGTERM で戻った後に未送信のテレメトリを送り切る。Cloud Run の猶予（10 秒）から
	// server の shutdownTimeout（8 秒）を引いた残りに収める。
	shutdownTelemetry, err := telemetry.Setup(context.Background(), "admin-api")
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

	// Cloudflare Access を経由していないリクエストは拒否する。
	cfAccess, err := cfaccess.NewVerifier(os.Getenv("CF_ACCESS_ISSUER"), os.Getenv("CF_ACCESS_AUD"))
	if err != nil {
		log.Fatalf("Failed to initialize Cloudflare Access verifier: %v", err)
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

	mux := http.NewServeMux()
	otelInterceptor, err := otelconnect.NewServerInterceptor()
	if err != nil {
		log.Fatalf("Failed to initialize otelconnect interceptor: %v", err)
	}
	srv := connect.NewServer(otelInterceptor, interceptor.Timeout(handlerTimeout), interceptor.RecordError())
	adminv1connect.RegisterCalendarServiceHandler(srv, handler.NewCalendarHandler(conn))
	adminv1connect.RegisterCalendarDateServiceHandler(srv, handler.NewCalendarDateHandler(conn))
	adminv1connect.RegisterCancelledClassServiceHandler(srv, handler.NewCancelledClassHandler(conn))
	adminv1connect.RegisterCourseRegistrationServiceHandler(srv, handler.NewCourseRegistrationHandler(conn))
	adminv1connect.RegisterFacultyServiceHandler(srv, handler.NewFacultyHandler(conn))
	adminv1connect.RegisterFacultyRoomServiceHandler(srv, handler.NewFacultyRoomHandler(conn))
	adminv1connect.RegisterFareAttributeServiceHandler(srv, handler.NewFareAttributeHandler(conn))
	adminv1connect.RegisterFareRuleServiceHandler(srv, handler.NewFareRuleHandler(conn))
	adminv1connect.RegisterFcmTokenServiceHandler(srv, handler.NewFcmTokenHandler(conn))
	adminv1connect.RegisterMakeupClassServiceHandler(srv, handler.NewMakeupClassHandler(conn))
	adminv1connect.RegisterNotificationServiceHandler(srv, handler.NewNotificationHandler(conn))
	adminv1connect.RegisterNotificationTargetUserServiceHandler(srv, handler.NewNotificationTargetUserHandler(conn))
	adminv1connect.RegisterRoomServiceHandler(srv, handler.NewRoomHandler(conn))
	adminv1connect.RegisterRoomChangeServiceHandler(srv, handler.NewRoomChangeHandler(conn))
	adminv1connect.RegisterRoomReservationServiceHandler(srv, handler.NewRoomReservationHandler(conn))
	adminv1connect.RegisterRouteServiceHandler(srv, handler.NewRouteHandler(conn))
	adminv1connect.RegisterStopServiceHandler(srv, handler.NewStopHandler(conn))
	adminv1connect.RegisterStopTimeServiceHandler(srv, handler.NewStopTimeHandler(conn))
	adminv1connect.RegisterSubjectServiceHandler(srv, handler.NewSubjectHandler(conn))
	adminv1connect.RegisterSyllabusServiceHandler(srv, handler.NewSyllabusHandler(conn))
	adminv1connect.RegisterTimetableItemServiceHandler(srv, handler.NewTimetableItemHandler(conn))
	adminv1connect.RegisterTripServiceHandler(srv, handler.NewTripHandler(conn))
	adminv1connect.RegisterUserServiceHandler(srv, handler.NewUserHandler(conn))
	adminv1connect.RegisterZoneServiceHandler(srv, handler.NewZoneHandler(conn))
	connecthttp.Mount(mux, srv, connecthttp.WithReadMaxBytes(0))

	if err := server.Run(telemetry.Handler(logging.Middleware(cfAccess.Middleware(mux))), server.Addr()); err != nil {
		log.Fatalf("Server exited with error: %v", err)
	}
}
