package handler

import (
	"context"

	"gorm.io/gorm"

	adminv1 "github.com/fun-dotto/server/gen/admin/v1"
	"github.com/fun-dotto/server/internal/shared/model"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

type RouteHandler struct {
	c crud[model.Route]
}

func NewRouteHandler(db *gorm.DB) *RouteHandler {
	return &RouteHandler{c: crud[model.Route]{
		name: "route",
		db:   db,
		keys: func(m model.Route) []keyField { return []keyField{{"route_id", m.RouteID}} },
	}}
}

type routeInput interface {
	GetRouteId() string
	GetRouteShortName() string
}

func routeFromProto(in routeInput, s fieldSet) (model.Route, error) {
	var v rpcerror.Violations
	var m model.Route
	if s.has("route_id") {
		m.RouteID = requireString(&v, "route_id", in.GetRouteId())
	}
	if s.has("route_short_name") {
		m.RouteShortName = requireString(&v, "route_short_name", in.GetRouteShortName())
	}
	return m, v.Err(errorDomain)
}

func routeToProto(m model.Route) *adminv1.Route {
	return &adminv1.Route{RouteId: m.RouteID, RouteShortName: m.RouteShortName}
}

func (h *RouteHandler) ListRoutes(ctx context.Context, req *adminv1.ListRoutesRequest) (*adminv1.ListRoutesResponse, error) {
	items, next, err := h.c.list(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	res := &adminv1.ListRoutesResponse{NextPageToken: next}
	for _, m := range items {
		res.Routes = append(res.Routes, routeToProto(m))
	}
	return res, nil
}

func (h *RouteHandler) GetRoute(ctx context.Context, req *adminv1.GetRouteRequest) (*adminv1.GetRouteResponse, error) {
	routeID, err := requireKeyString("route_id", req.GetRouteId())
	if err != nil {
		return nil, err
	}
	m, err := h.c.get(ctx, []keyField{{"route_id", routeID}})
	if err != nil {
		return nil, err
	}
	return &adminv1.GetRouteResponse{Route: routeToProto(m)}, nil
}

func (h *RouteHandler) CreateRoute(ctx context.Context, req *adminv1.CreateRouteRequest) (*adminv1.CreateRouteResponse, error) {
	m, err := routeFromProto(req, nil)
	if err != nil {
		return nil, err
	}
	created, err := h.c.create(ctx, &m)
	if err != nil {
		return nil, err
	}
	return &adminv1.CreateRouteResponse{Route: routeToProto(created)}, nil
}

func (h *RouteHandler) UpdateRoute(ctx context.Context, req *adminv1.UpdateRouteRequest) (*adminv1.UpdateRouteResponse, error) {
	routeID, err := requireKeyString("route_id", req.GetRouteId())
	if err != nil {
		return nil, err
	}
	s, err := updateFields(req, req.GetUpdateMask(), "route_id")
	if err != nil {
		return nil, err
	}
	m, err := routeFromProto(req, s)
	if err != nil {
		return nil, err
	}
	updated, err := h.c.update(ctx, []keyField{{"route_id", routeID}}, &m, s.columns(nil))
	if err != nil {
		return nil, err
	}
	return &adminv1.UpdateRouteResponse{Route: routeToProto(updated)}, nil
}

func (h *RouteHandler) DeleteRoute(ctx context.Context, req *adminv1.DeleteRouteRequest) (*adminv1.DeleteRouteResponse, error) {
	routeID, err := requireKeyString("route_id", req.GetRouteId())
	if err != nil {
		return nil, err
	}
	if err := h.c.delete(ctx, []keyField{{"route_id", routeID}}); err != nil {
		return nil, err
	}
	return &adminv1.DeleteRouteResponse{}, nil
}
