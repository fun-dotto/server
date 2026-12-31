package main

import (
	"fmt"
	"io"
	"os"

	"ariga.io/atlas-provider-gorm/gormschema"

	"github.com/fun-dotto/server/internal/shared/model"
)

func main() {
	stmts, err := gormschema.New("postgres").Load(
		&model.Calendar{},
		&model.CalendarDate{},
		&model.CancelledClass{},
		&model.CourseRegistration{},
		&model.FCMToken{},
		&model.FareAttribute{},
		&model.FareRule{},
		&model.Faculty{},
		&model.FacultyRoom{},
		&model.MakeupClass{},
		&model.Notification{},
		&model.NotificationTargetUser{},
		&model.Room{},
		&model.RoomChange{},
		&model.RoomReservation{},
		&model.Route{},
		&model.Stop{},
		&model.StopTime{},
		&model.Subject{},
		&model.SubjectEligibleAttribute{},
		&model.SubjectFaculty{},
		&model.SubjectRequirement{},
		&model.Syllabus{},
		&model.TimetableItem{},
		&model.TimetableItemRoom{},
		&model.Trip{},
		&model.User{},
		&model.Zone{},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load gorm schema: %v\n", err)
		os.Exit(1)
	}
	if _, err := io.WriteString(os.Stdout, stmts); err != nil {
		fmt.Fprintf(os.Stderr, "failed to write schema: %v\n", err)
		os.Exit(1)
	}
}
