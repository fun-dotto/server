package handler

import (
	"context"

	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"

	adminv1 "github.com/fun-dotto/server/gen/admin/v1"
	"github.com/fun-dotto/server/internal/shared/model"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

type FareRuleHandler struct {
	c crud[model.FareRule]
}

func NewFareRuleHandler(db *gorm.DB) *FareRuleHandler {
	return &FareRuleHandler{c: crud[model.FareRule]{
		name: "fare_rule",
		db:   db,
		keys: func(m model.FareRule) []keyField { return []keyField{{"id", m.ID.String()}} },
	}}
}

type fareRuleInput interface {
	proto.Message
	GetFareId() string
	GetRouteId() string
	GetOriginId() string
	GetDestinationId() string
}

func fareRuleFromProto(in fareRuleInput, s fieldSet) (model.FareRule, error) {
	var v rpcerror.Violations
	var m model.FareRule
	if s.has("fare_id") {
		m.FareID = requireString(&v, "fare_id", in.GetFareId())
	}
	if s.has("route_id") {
		m.RouteID = optional(in, "route_id", in.GetRouteId())
	}
	if s.has("origin_id") {
		m.OriginID = optional(in, "origin_id", in.GetOriginId())
	}
	if s.has("destination_id") {
		m.DestinationID = optional(in, "destination_id", in.GetDestinationId())
	}
	return m, v.Err(errorDomain)
}

func fareRuleToProto(m model.FareRule) *adminv1.FareRule {
	return &adminv1.FareRule{
		Id:            m.ID.String(),
		FareId:        m.FareID,
		RouteId:       m.RouteID,
		OriginId:      m.OriginID,
		DestinationId: m.DestinationID,
	}
}

func (h *FareRuleHandler) ListFareRules(ctx context.Context, req *adminv1.ListFareRulesRequest) (*adminv1.ListFareRulesResponse, error) {
	items, next, err := h.c.list(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	res := &adminv1.ListFareRulesResponse{NextPageToken: next}
	for _, m := range items {
		res.FareRules = append(res.FareRules, fareRuleToProto(m))
	}
	return res, nil
}

func (h *FareRuleHandler) GetFareRule(ctx context.Context, req *adminv1.GetFareRuleRequest) (*adminv1.GetFareRuleResponse, error) {
	id, err := parseIDField("id", req.GetId())
	if err != nil {
		return nil, err
	}
	m, err := h.c.get(ctx, []keyField{{"id", id}})
	if err != nil {
		return nil, err
	}
	return &adminv1.GetFareRuleResponse{FareRule: fareRuleToProto(m)}, nil
}

func (h *FareRuleHandler) CreateFareRule(ctx context.Context, req *adminv1.CreateFareRuleRequest) (*adminv1.CreateFareRuleResponse, error) {
	m, err := fareRuleFromProto(req, nil)
	if err != nil {
		return nil, err
	}
	created, err := h.c.create(ctx, &m)
	if err != nil {
		return nil, err
	}
	return &adminv1.CreateFareRuleResponse{FareRule: fareRuleToProto(created)}, nil
}

func (h *FareRuleHandler) UpdateFareRule(ctx context.Context, req *adminv1.UpdateFareRuleRequest) (*adminv1.UpdateFareRuleResponse, error) {
	id, err := parseIDField("id", req.GetId())
	if err != nil {
		return nil, err
	}
	s, err := updateFields(req, req.GetUpdateMask(), "id")
	if err != nil {
		return nil, err
	}
	m, err := fareRuleFromProto(req, s)
	if err != nil {
		return nil, err
	}
	updated, err := h.c.update(ctx, []keyField{{"id", id}}, &m, s.columns(nil))
	if err != nil {
		return nil, err
	}
	return &adminv1.UpdateFareRuleResponse{FareRule: fareRuleToProto(updated)}, nil
}

func (h *FareRuleHandler) DeleteFareRule(ctx context.Context, req *adminv1.DeleteFareRuleRequest) (*adminv1.DeleteFareRuleResponse, error) {
	id, err := parseIDField("id", req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.c.delete(ctx, []keyField{{"id", id}}); err != nil {
		return nil, err
	}
	return &adminv1.DeleteFareRuleResponse{}, nil
}
