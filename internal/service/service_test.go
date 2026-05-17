package service

import (
	"context"
	"testing"
	"time"

	"subscriptions-api/internal/domain"
	repopg "subscriptions-api/internal/repository/postgres"
)

type stubRepo struct {
	createFn      func(context.Context, *domain.Subscription) error
	getFn         func(context.Context, uint) (domain.Subscription, error)
	listFn        func(context.Context, repopg.ListFilter) ([]domain.Subscription, error)
	updateFn      func(context.Context, *domain.Subscription) error
	deleteFn      func(context.Context, uint) error
	findSummaryFn func(context.Context, time.Time, time.Time, repopg.SummaryFilter) ([]domain.Subscription, error)
}

func (s stubRepo) Create(ctx context.Context, sub *domain.Subscription) error {
	return s.createFn(ctx, sub)
}
func (s stubRepo) GetByID(ctx context.Context, id uint) (domain.Subscription, error) {
	return s.getFn(ctx, id)
}
func (s stubRepo) List(ctx context.Context, filter repopg.ListFilter) ([]domain.Subscription, error) {
	return s.listFn(ctx, filter)
}
func (s stubRepo) Update(ctx context.Context, sub *domain.Subscription) error {
	return s.updateFn(ctx, sub)
}
func (s stubRepo) Delete(ctx context.Context, id uint) error { return s.deleteFn(ctx, id) }
func (s stubRepo) FindForSummary(ctx context.Context, periodStart, periodEnd time.Time, filter repopg.SummaryFilter) ([]domain.Subscription, error) {
	return s.findSummaryFn(ctx, periodStart, periodEnd, filter)
}

func TestParseMonthYear(t *testing.T) {
	m, err := ParseMonthYear("07-2025")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := m.String(); got != "07-2025" {
		t.Fatalf("unexpected month-year: %s", got)
	}
}

func TestOverlapMonths(t *testing.T) {
	start := time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2025, 8, 1, 0, 0, 0, 0, time.UTC)
	pStart := time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC)
	pEnd := time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)

	got := overlapMonths(start, &end, pStart, pEnd)
	if got != 2 {
		t.Fatalf("expected 2, got %d", got)
	}
}

func TestSummary(t *testing.T) {
	repo := stubRepo{
		findSummaryFn: func(ctx context.Context, periodStart, periodEnd time.Time, filter repopg.SummaryFilter) ([]domain.Subscription, error) {
			return []domain.Subscription{
				{
					ServiceName: "Yandex Plus",
					Price:       400,
					UserID:      "60601fee-2bf1-4721-ae6f-7636e79a0cba",
					StartDate:   time.Date(2025, 7, 1, 0, 0, 0, 0, time.UTC),
				},
			}, nil
		},
		getFn:    func(context.Context, uint) (domain.Subscription, error) { return domain.Subscription{}, nil },
		createFn: func(context.Context, *domain.Subscription) error { return nil },
		listFn:   func(context.Context, repopg.ListFilter) ([]domain.Subscription, error) { return nil, nil },
		updateFn: func(context.Context, *domain.Subscription) error { return nil },
		deleteFn: func(context.Context, uint) error { return nil },
	}
	svc := New(repo)

	from, _ := ParseMonthYear("07-2025")
	to, _ := ParseMonthYear("09-2025")
	res, err := svc.Summary(context.Background(), from, to, "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.TotalPrice != 1200 {
		t.Fatalf("expected 1200, got %d", res.TotalPrice)
	}
}
