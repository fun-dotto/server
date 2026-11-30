package handler

import (
	"context"
	"log/slog"
	"uuid"

	"connectrpc.com/connect"

	appv1 "github.com/fun-dotto/server/gen/app/v1"
	"github.com/fun-dotto/server/internal/shared/model"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

// timetableOrder は曜日・時限・シラバスIDの順に並べる。
const timetableOrder = "CASE timetable_items.day_of_week " +
	"WHEN 'Monday' THEN 1 WHEN 'Tuesday' THEN 2 WHEN 'Wednesday' THEN 3 WHEN 'Thursday' THEN 4 " +
	"WHEN 'Friday' THEN 5 WHEN 'Saturday' THEN 6 WHEN 'Sunday' THEN 7 ELSE 8 END ASC, " +
	"timetable_items.period ASC, " + model.SubjectOrderByLessonID

// findTimetableItems は年度・開講時期で時間割を取得する。year が nil の場合は年度で絞り込まない。
func (h *Handler) findTimetableItems(ctx context.Context, year *int, semesters []string) ([]model.TimetableItem, error) {
	query := preload(h.db.WithContext(ctx), append(subjectPreloads("Subject."), "Rooms.Room")...).
		Joins("JOIN subjects ON subjects.id = timetable_items.subject_id").
		Where("subjects.semester IN ?", semesters)
	if year != nil {
		query = query.Where("subjects.year = ?", *year)
	}
	var records []model.TimetableItem
	if err := query.Order(timetableOrder).Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// requiredSemesters は必須の semesters を DB の文字列に変換する。
func requiredSemesters(values []appv1.SubjectSemester, v *rpcerror.Violations) []string {
	if len(values) == 0 {
		v.Add("semesters", "is required")
		return nil
	}
	return semesterMap.fromProtoList(values, "semesters", v)
}

// ListTimetableItems は時間割の一覧を返す。
// X-Flags で subject_sort_by_user_attributes が有効かつログイン中のユーザーが存在する場合は、同じ枠の中をユーザー属性順に並べる。
func (h *Handler) ListTimetableItems(ctx context.Context, req *connect.Request[appv1.ListTimetableItemsRequest]) (*connect.Response[appv1.ListTimetableItemsResponse], error) {
	var v rpcerror.Violations
	semesters := requiredSemesters(req.Msg.GetSemesters(), &v)
	if err := v.Err(errorDomain); err != nil {
		return nil, err
	}
	sortKey, sortByUser := h.userSubjectSortKey(ctx, req.Header())
	year := h.defaultYear(req.Msg.Year)
	records, err := h.findTimetableItems(ctx, &year, semesters)
	if err != nil {
		return nil, internalError(ctx, "ListTimetableItems", err)
	}
	if sortByUser {
		// 並び順が変わるだけなので、読み込みに失敗しても一覧は返し、従来の並び順にする。
		if err := h.loadSubjectSortAttributes(ctx, records); err != nil {
			slog.WarnContext(ctx, "failed to load subject attributes for sort; using default order", "error", err)
		} else {
			sortTimetableItems(records, sortKey)
		}
	}
	items := mapSlice(records, toProtoTimetableItem)
	var rooms []*appv1.Room
	for _, item := range items {
		rooms = append(rooms, item.GetRooms()...)
	}
	if err := h.attachRoomFaculties(ctx, rooms...); err != nil {
		return nil, internalError(ctx, "ListTimetableItems", err)
	}
	return connect.NewResponse(&appv1.ListTimetableItemsResponse{TimetableItems: items}), nil
}

// loadSubjectSortAttributes は並べ替えに使う科目の対象学年とコースを読み込む。
// findTimetableItems は個人カレンダーと共用で、そちらでは不要なため、ここで必要なときだけ追加で読み込む。
func (h *Handler) loadSubjectSortAttributes(ctx context.Context, items []model.TimetableItem) error {
	idSet := make(map[uuid.UUID]struct{}, len(items))
	for _, item := range items {
		if item.Subject != nil {
			idSet[item.Subject.ID] = struct{}{}
		}
	}
	if len(idSet) == 0 {
		return nil
	}
	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id.String())
	}
	db := h.db.WithContext(ctx)
	var attrs []model.SubjectEligibleAttribute
	if err := db.Where("subject_id IN ?", ids).Find(&attrs).Error; err != nil {
		return err
	}
	var reqs []model.SubjectRequirement
	if err := db.Where("subject_id IN ?", ids).Find(&reqs).Error; err != nil {
		return err
	}
	attachSubjectSortAttributes(items, attrs, reqs)
	return nil
}

// attachSubjectSortAttributes は対象学年とコースを各時間割の科目に設定する。
// 同じ科目の項目が同じ *Subject を共有するかは GORM の実装次第なので、共有に頼らず項目ごとに設定する。
func attachSubjectSortAttributes(items []model.TimetableItem, attrs []model.SubjectEligibleAttribute, reqs []model.SubjectRequirement) {
	attrsBySubject := make(map[uuid.UUID][]model.SubjectEligibleAttribute)
	for _, a := range attrs {
		attrsBySubject[a.SubjectID] = append(attrsBySubject[a.SubjectID], a)
	}
	reqsBySubject := make(map[uuid.UUID][]model.SubjectRequirement)
	for _, r := range reqs {
		reqsBySubject[r.SubjectID] = append(reqsBySubject[r.SubjectID], r)
	}
	for _, item := range items {
		if item.Subject != nil {
			item.Subject.EligibleAttributes = attrsBySubject[item.Subject.ID]
			item.Subject.Requirements = reqsBySubject[item.Subject.ID]
		}
	}
}

func toProtoTimetableItem(item model.TimetableItem) *appv1.TimetableItem {
	p := &appv1.TimetableItem{
		Id:      item.ID.String(),
		Subject: toProtoSubject(item.Subject),
		Rooms:   timetableRooms(item),
	}
	if item.DayOfWeek != nil && item.Period != nil {
		p.Slot = &appv1.TimetableItemSlot{
			DayOfWeek: dayOfWeekMap.toProto[*item.DayOfWeek],
			Period:    periodMap.toProto[*item.Period],
		}
	}
	return p
}

func timetableRooms(item model.TimetableItem) []*appv1.Room {
	rooms := make([]*appv1.Room, 0, len(item.Rooms))
	for _, r := range item.Rooms {
		if r.Room != nil {
			rooms = append(rooms, toProtoRoom(r.Room))
		}
	}
	return rooms
}
