package handler

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"
	"gorm.io/gorm"

	adminv1 "github.com/fun-dotto/server/gen/admin/v1"
	"github.com/fun-dotto/server/internal/shared/model"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

type NotificationTargetUserHandler struct {
	c crud[model.NotificationTargetUser]
}

func NewNotificationTargetUserHandler(db *gorm.DB) *NotificationTargetUserHandler {
	return &NotificationTargetUserHandler{c: crud[model.NotificationTargetUser]{
		name: "notification_target_user",
		db:   db,
		keys: func(m model.NotificationTargetUser) []keyField {
			return []keyField{{"notification_id", m.NotificationID.String()}, {"user_id", m.UserID}}
		},
	}}
}

type notificationTargetUserInput interface {
	GetNotificationId() string
	GetUserId() string
	GetNotifiedAt() *timestamppb.Timestamp
}

func notificationTargetUserFromProto(in notificationTargetUserInput, s fieldSet) (model.NotificationTargetUser, error) {
	var v rpcerror.Violations
	var m model.NotificationTargetUser
	if s.has("notification_id") {
		m.NotificationID = parseUUID(&v, "notification_id", in.GetNotificationId())
	}
	if s.has("user_id") {
		m.UserID = requireString(&v, "user_id", in.GetUserId())
	}
	if s.has("notified_at") {
		m.NotifiedAt = optionalTimestamp(&v, "notified_at", in.GetNotifiedAt())
	}
	return m, v.Err(errorDomain)
}

func notificationTargetUserToProto(m model.NotificationTargetUser) *adminv1.NotificationTargetUser {
	return &adminv1.NotificationTargetUser{
		NotificationId: m.NotificationID.String(),
		UserId:         m.UserID,
		NotifiedAt:     toOptionalTimestamp(m.NotifiedAt),
	}
}

func (h *NotificationTargetUserHandler) ListNotificationTargetUsers(ctx context.Context, req *adminv1.ListNotificationTargetUsersRequest) (*adminv1.ListNotificationTargetUsersResponse, error) {
	items, next, err := h.c.list(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	res := &adminv1.ListNotificationTargetUsersResponse{NextPageToken: next}
	for _, m := range items {
		res.NotificationTargetUsers = append(res.NotificationTargetUsers, notificationTargetUserToProto(m))
	}
	return res, nil
}

func (h *NotificationTargetUserHandler) GetNotificationTargetUser(ctx context.Context, req *adminv1.GetNotificationTargetUserRequest) (*adminv1.GetNotificationTargetUserResponse, error) {
	notificationID, err := parseIDField("notification_id", req.GetNotificationId())
	if err != nil {
		return nil, err
	}
	userID, err := requireKeyString("user_id", req.GetUserId())
	if err != nil {
		return nil, err
	}
	m, err := h.c.get(ctx, []keyField{{"notification_id", notificationID}, {"user_id", userID}})
	if err != nil {
		return nil, err
	}
	return &adminv1.GetNotificationTargetUserResponse{NotificationTargetUser: notificationTargetUserToProto(m)}, nil
}

func (h *NotificationTargetUserHandler) CreateNotificationTargetUser(ctx context.Context, req *adminv1.CreateNotificationTargetUserRequest) (*adminv1.CreateNotificationTargetUserResponse, error) {
	m, err := notificationTargetUserFromProto(req, nil)
	if err != nil {
		return nil, err
	}
	created, err := h.c.create(ctx, &m)
	if err != nil {
		return nil, err
	}
	return &adminv1.CreateNotificationTargetUserResponse{NotificationTargetUser: notificationTargetUserToProto(created)}, nil
}

func (h *NotificationTargetUserHandler) UpdateNotificationTargetUser(ctx context.Context, req *adminv1.UpdateNotificationTargetUserRequest) (*adminv1.UpdateNotificationTargetUserResponse, error) {
	notificationID, err := parseIDField("notification_id", req.GetNotificationId())
	if err != nil {
		return nil, err
	}
	userID, err := requireKeyString("user_id", req.GetUserId())
	if err != nil {
		return nil, err
	}
	s, err := updateFields(req, req.GetUpdateMask(), "notification_id", "user_id")
	if err != nil {
		return nil, err
	}
	m, err := notificationTargetUserFromProto(req, s)
	if err != nil {
		return nil, err
	}
	updated, err := h.c.update(ctx, []keyField{{"notification_id", notificationID}, {"user_id", userID}}, &m, s.columns(nil))
	if err != nil {
		return nil, err
	}
	return &adminv1.UpdateNotificationTargetUserResponse{NotificationTargetUser: notificationTargetUserToProto(updated)}, nil
}

func (h *NotificationTargetUserHandler) DeleteNotificationTargetUser(ctx context.Context, req *adminv1.DeleteNotificationTargetUserRequest) (*adminv1.DeleteNotificationTargetUserResponse, error) {
	notificationID, err := parseIDField("notification_id", req.GetNotificationId())
	if err != nil {
		return nil, err
	}
	userID, err := requireKeyString("user_id", req.GetUserId())
	if err != nil {
		return nil, err
	}
	if err := h.c.delete(ctx, []keyField{{"notification_id", notificationID}, {"user_id", userID}}); err != nil {
		return nil, err
	}
	return &adminv1.DeleteNotificationTargetUserResponse{}, nil
}
