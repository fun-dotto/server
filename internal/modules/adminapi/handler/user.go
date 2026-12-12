package handler

import (
	"context"

	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"

	adminv1 "github.com/fun-dotto/server/gen/admin/v1"
	"github.com/fun-dotto/server/internal/shared/model"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

type UserHandler struct {
	c crud[model.User]
}

func NewUserHandler(db *gorm.DB) *UserHandler {
	return &UserHandler{c: crud[model.User]{
		name: "user",
		db:   db,
		keys: func(m model.User) []keyField { return []keyField{{"id", m.ID}} },
	}}
}

type userInput interface {
	proto.Message
	GetId() string
	GetEmail() string
	GetGrade() adminv1.Grade
	GetCourse() adminv1.Course
	GetClass() adminv1.Class
}

func userFromProto(in userInput, s fieldSet) (model.User, error) {
	var v rpcerror.Violations
	var m model.User
	if s.has("id") {
		m.ID = requireString(&v, "id", in.GetId())
	}
	if s.has("email") {
		m.Email = requireString(&v, "email", in.GetEmail())
	}
	if s.has("grade") {
		m.Grade = gradeEnum.toOptionalDB(&v, "grade", optional(in, "grade", in.GetGrade()))
	}
	if s.has("course") {
		m.Course = courseEnum.toOptionalDB(&v, "course", optional(in, "course", in.GetCourse()))
	}
	if s.has("class") {
		m.Class = classEnum.toOptionalDB(&v, "class", optional(in, "class", in.GetClass()))
	}
	return m, v.Err(errorDomain)
}

func userToProto(m model.User) *adminv1.User {
	return &adminv1.User{
		Id:     m.ID,
		Email:  m.Email,
		Grade:  gradeEnum.fromOptionalDB(m.Grade),
		Course: courseEnum.fromOptionalDB(m.Course),
		Class:  classEnum.fromOptionalDB(m.Class),
	}
}

func (h *UserHandler) ListUsers(ctx context.Context, req *adminv1.ListUsersRequest) (*adminv1.ListUsersResponse, error) {
	items, next, err := h.c.list(ctx, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	res := &adminv1.ListUsersResponse{NextPageToken: next}
	for _, m := range items {
		res.Users = append(res.Users, userToProto(m))
	}
	return res, nil
}

func (h *UserHandler) GetUser(ctx context.Context, req *adminv1.GetUserRequest) (*adminv1.GetUserResponse, error) {
	id, err := requireKeyString("id", req.GetId())
	if err != nil {
		return nil, err
	}
	m, err := h.c.get(ctx, []keyField{{"id", id}})
	if err != nil {
		return nil, err
	}
	return &adminv1.GetUserResponse{User: userToProto(m)}, nil
}

func (h *UserHandler) CreateUser(ctx context.Context, req *adminv1.CreateUserRequest) (*adminv1.CreateUserResponse, error) {
	m, err := userFromProto(req, nil)
	if err != nil {
		return nil, err
	}
	created, err := h.c.create(ctx, &m)
	if err != nil {
		return nil, err
	}
	return &adminv1.CreateUserResponse{User: userToProto(created)}, nil
}

func (h *UserHandler) UpdateUser(ctx context.Context, req *adminv1.UpdateUserRequest) (*adminv1.UpdateUserResponse, error) {
	id, err := requireKeyString("id", req.GetId())
	if err != nil {
		return nil, err
	}
	s, err := updateFields(req, req.GetUpdateMask(), "id")
	if err != nil {
		return nil, err
	}
	m, err := userFromProto(req, s)
	if err != nil {
		return nil, err
	}
	updated, err := h.c.update(ctx, []keyField{{"id", id}}, &m, s.columns(nil))
	if err != nil {
		return nil, err
	}
	return &adminv1.UpdateUserResponse{User: userToProto(updated)}, nil
}

func (h *UserHandler) DeleteUser(ctx context.Context, req *adminv1.DeleteUserRequest) (*adminv1.DeleteUserResponse, error) {
	id, err := requireKeyString("id", req.GetId())
	if err != nil {
		return nil, err
	}
	if err := h.c.delete(ctx, []keyField{{"id", id}}); err != nil {
		return nil, err
	}
	return &adminv1.DeleteUserResponse{}, nil
}
