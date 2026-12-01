package service

import (
	"context"
	"time"

	"github.com/fun-dotto/server/internal/modules/academic/domain"
)

type timetableItemRepository interface {
	List(ctx context.Context, filter domain.TimetableItemListFilter) ([]domain.TimetableItem, error)
	Create(ctx context.Context, item domain.TimetableItem) (domain.TimetableItem, error)
	Delete(ctx context.Context, id string) error
}

type TimetableItemService struct {
	repo  timetableItemRepository
	terms []domain.Term
	now   func() time.Time
}

func NewTimetableItemService(repo timetableItemRepository, terms []domain.Term) *TimetableItemService {
	return &TimetableItemService{repo: repo, terms: terms, now: time.Now}
}

func (s *TimetableItemService) List(ctx context.Context, filter domain.TimetableItemListFilter, sort *domain.SubjectListSort) ([]domain.TimetableItem, error) {
	items, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	if sort != nil {
		sortTimetableItems(items, newSubjectSortKey(sort, s.terms, s.now()))
	}
	return items, nil
}

func (s *TimetableItemService) Create(ctx context.Context, item domain.TimetableItem) (domain.TimetableItem, error) {
	return s.repo.Create(ctx, item)
}

func (s *TimetableItemService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}
