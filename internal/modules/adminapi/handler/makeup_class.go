package handler

import (
	"context"

	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"

	adminv1 "github.com/fun-dotto/server/gen/admin/v1"
	"github.com/fun-dotto/server/internal/shared/model"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

type MakeupClassHandler struct {
	c crud[model.MakeupClass]
}

func NewMakeupClassHandler(db *gorm.DB) *MakeupClassHandler {
	return &MakeupClassHandler{c: crud[model.MakeupClass]{
		name: "makeup_class",
		db:   db,
		keys: func(m model.MakeupClass) []keyField { return []keyField{{"id", m.ID.String()}} },
	}}
}

type makeupClassInput interface {
	proto.Message
	GetSubjectId() string
	GetDate() *date.Date
	GetPeriod() adminv1.Period
	GetComment() string
}

func makeupClassFromProto(in makeupClassInput, s fieldSet) (model.MakeupClass, error) {
	var v rpcerror.Violations
	var m model.MakeupClass
	if s.has("subject_id") {
		m.SubjectID = parseUUID(&v, "subject_id", in.GetSubjectId())
	}
	if s.has("date") {
		m.Date = requireDate(&v, "date", in.GetDate())
	}
	if s.has("period") {
		m.Period = periodEnum.toDB(&v, "period", in.GetPeriod(), true)
	}
	if s.has("comment") {
		m.Comment = optional(in, "comment", in.GetComment())
	}
	return m, v.Err(errorDomain)
}

func makeupClassToProto(m model.MakeupClass) *adminv1.MakeupClass {
	return &adminv1.MakeupClass{
		Id:        m.ID.String(),
		SubjectId: m.SubjectID.String(),
		Date:      toDate(m.Date),
		Period:    periodEnum.fromDB(m.Period),
		Comment:   m.Comment,
		CreatedAt: toTimestamp(m.CreatedAt),
		UpdatedAt: toTimestamp(m.UpdatedAt),
	}
}

func (h *MakeupClassHandler) ListMakeupClasses(ctx context.Context, req *adminv1.ListMakeupClassesRequest) (*adminv1.ListMakeupClassesResponse, error) {
	items, next, err := h.c.list(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	res := &adminv1.ListMakeupClassesResponse{NextPageToken: next}
	for _, m := range items {
		res.MakeupClasses = append(res.MakeupClasses, makeupClassToProto(m))
	}
	return res, nil
}

func (h *MakeupClassHandler) GetMakeupClass(ctx context.Context, req *adminv1.GetMakeupClassRequest) (*adminv1.GetMakeupClassResponse, error) {
	id, err := parseIDField("id", req.GetId())
	if err != nil {
		return nil, err
	}
	m, err := h.c.get(ctx, []keyField{{"id", id}})
	if err != nil {
		return nil, err
	}
	return &adminv1.GetMakeupClassResponse{MakeupClass: makeupClassToProto(m)}, nil
}

func (h *MakeupClassHandler) CreateMakeupClass(ctx context.Context, req *adminv1.CreateMakeupClassRequest) (*adminv1.CreateMakeupClassResponse, error) {
	m, err := makeupClassFromProto(req, nil)
	if err != nil {
		return nil, err
	}
	created, err := h.c.create(ctx, &m)
	if err != nil {
		return nil, err
	}
	return &adminv1.CreateMakeupClassResponse{MakeupClass: makeupClassToProto(created)}, nil
}

func (h *MakeupClassHandler) UpdateMakeupClass(ctx context.Context, req *adminv1.UpdateMakeupClassRequest) (*adminv1.UpdateMakeupClassResponse, error) {
	id, err := parseIDField("id", req.GetId())
	if err != nil {
		return nil, err
	}
	s, err := updateFields(req, req.GetUpdateMask(), "id")
	if err != nil {
		return nil, err
	}
	m, err := makeupClassFromProto(req, s)
	if err != nil {
		return nil, err
	}
	updated, err := h.c.update(ctx, []keyField{{"id", id}}, &m, s.columns(nil))
	if err != nil {
		return nil, err
	}
	return &adminv1.UpdateMakeupClassResponse{MakeupClass: makeupClassToProto(updated)}, nil
}

func (h *MakeupClassHandler) DeleteMakeupClass(ctx context.Context, req *adminv1.DeleteMakeupClassRequest) (*adminv1.DeleteMakeupClassResponse, error) {
	id, err := parseIDField("id", req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.c.delete(ctx, []keyField{{"id", id}}); err != nil {
		return nil, err
	}
	return &adminv1.DeleteMakeupClassResponse{}, nil
}
