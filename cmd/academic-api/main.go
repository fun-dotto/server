package main

import (
	"log"
	"time"

	api "github.com/fun-dotto/server/gen/academic"
	"github.com/fun-dotto/server/internal/modules/academic/assets"
	"github.com/fun-dotto/server/internal/modules/academic/event"
	"github.com/fun-dotto/server/internal/modules/academic/handler"
	"github.com/fun-dotto/server/internal/modules/academic/middleware"
	"github.com/fun-dotto/server/internal/modules/academic/openapispec"
	"github.com/fun-dotto/server/internal/modules/academic/repository"
	"github.com/fun-dotto/server/internal/modules/academic/service"
	"github.com/fun-dotto/server/internal/shared/db"
	"github.com/fun-dotto/server/internal/shared/logging"
	"github.com/fun-dotto/server/internal/shared/server"
	"github.com/fun-dotto/server/internal/shared/strictgin"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	oapimw "github.com/oapi-codegen/gin-middleware"
)

const handlerTimeout = 15 * time.Second

func main() {
	logging.Setup()

	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found: %v", err)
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

	// マイグレーションは Atlas 専用 Cloud Run Job (cmd/migrate-job) で適用するため
	// API プロセス起動時の AutoMigrate 呼び出しは廃止する (Notion 計画 §3 / §7-C)。

	spec, err := openapi3.NewLoader().LoadFromData(openapispec.Spec)
	if err != nil {
		log.Fatalf("Failed to load OpenAPI spec: %v", err)
	}

	spec.Servers = nil

	router := gin.New()

	router.Use(middleware.Timeout(handlerTimeout))
	router.Use(oapimw.OapiRequestValidator(spec))

	// Repositories
	subjectRepo := repository.NewSubjectRepository(conn)
	syllabusRepo := repository.NewSyllabusRepository(conn)
	facultyRepo := repository.NewFacultyRepository(conn)
	roomRepo := repository.NewRoomRepository(conn)
	timetableItemRepo := repository.NewTimetableItemRepository(conn)
	courseRegistrationRepo := repository.NewCourseRegistrationRepository(conn)
	cancelledClassRepo := repository.NewCancelledClassRepository(conn)
	makeupClassRepo := repository.NewMakeupClassRepository(conn)
	roomChangeRepo := repository.NewRoomChangeRepository(conn)
	facultyRoomRepo := repository.NewFacultyRoomRepository(conn)
	userRepo := repository.NewUserRepository(conn)
	// Events
	substituteDayMap, err := event.LoadSubstituteDayMap(assets.EventsJSON)
	if err != nil {
		log.Fatalf("Failed to load substitute day map: %v", err)
	}

	holidaySet, err := event.LoadHolidaySet(assets.HolidaysJSON)
	if err != nil {
		log.Fatalf("Failed to load holiday set: %v", err)
	}

	terms, err := event.LoadTerms(assets.TermsJSON)
	if err != nil {
		log.Fatalf("Failed to load terms: %v", err)
	}

	// Services
	subjectSvc := service.NewSubjectService(subjectRepo, syllabusRepo, terms)
	facultySvc := service.NewFacultyService(facultyRepo)
	roomSvc := service.NewRoomService(roomRepo)
	timetableItemSvc := service.NewTimetableItemService(timetableItemRepo, terms)
	courseRegistrationSvc := service.NewCourseRegistrationService(courseRegistrationRepo)
	personalCalendarItemSvc := service.NewPersonalCalendarItemService(courseRegistrationRepo, timetableItemRepo, cancelledClassRepo, makeupClassRepo, roomChangeRepo, substituteDayMap, holidaySet, terms)
	cancelledClassSvc := service.NewCancelledClassService(cancelledClassRepo)
	makeupClassSvc := service.NewMakeupClassService(makeupClassRepo)
	roomChangeSvc := service.NewRoomChangeService(roomChangeRepo)
	facultyRoomSvc := service.NewFacultyRoomService(facultyRoomRepo)
	userSvc := service.NewUserService(userRepo)

	// Handler + Router
	h := handler.NewHandler(subjectSvc, facultySvc, roomSvc, timetableItemSvc, courseRegistrationSvc, personalCalendarItemSvc, cancelledClassSvc, makeupClassSvc, roomChangeSvc, facultyRoomSvc, userSvc)
	strictHandler := api.NewStrictHandlerWithOptions(h, []api.StrictMiddlewareFunc{
		middleware.DeadlineErrorMapper(),
	}, api.StrictGinServerOptions{
		RequestErrorHandlerFunc:  strictgin.RequestErrorHandler,
		HandlerErrorFunc:         strictgin.HandlerErrorHandler,
		ResponseErrorHandlerFunc: strictgin.ResponseErrorHandler,
	})
	api.RegisterHandlers(router, strictHandler)

	if err := server.Run(logging.Middleware(router), server.Addr()); err != nil {
		log.Fatalf("Server exited with error: %v", err)
	}
}
