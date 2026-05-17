package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"subscriptions-api/internal/domain"
	repopg "subscriptions-api/internal/repository/postgres"
)

var (
	ErrNotFound   = errors.New("subscription not found")
	ErrConflict   = errors.New("conflict")
	ErrBadRequest = errors.New("bad request")
)

type Repository interface {
	Create(ctx context.Context, sub *domain.Subscription) error
	GetByID(ctx context.Context, id uint) (domain.Subscription, error)
	List(ctx context.Context, filter repopg.ListFilter) ([]domain.Subscription, error)
	Update(ctx context.Context, sub *domain.Subscription) error
	Delete(ctx context.Context, id uint) error
	FindForSummary(ctx context.Context, periodStart, periodEnd time.Time, filter repopg.SummaryFilter) ([]domain.Subscription, error)
}

type Service struct {
	repo Repository
}

type SummaryResult struct {
	TotalPrice int64 `json:"total_price"`
}

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func New(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreateSubscription(ctx context.Context, req domain.Subscription) (domain.Subscription, error) {
	req.ServiceName = strings.TrimSpace(req.ServiceName)
	req.UserID = normalizeUUID(req.UserID)

	if err := validateCreate(req); err != nil {
		return domain.Subscription{}, err
	}

	req.StartDate = monthStart(req.StartDate)
	if req.EndDate != nil {
		end := monthStart(*req.EndDate)
		req.EndDate = &end
		if end.Before(req.StartDate) {
			return domain.Subscription{}, fmt.Errorf("%w: end_date cannot be before start_date", ErrBadRequest)
		}
	}

	slog.Info("creating subscription", "service_name", req.ServiceName, "user_id", req.UserID, "price", req.Price)

	if err := s.repo.Create(ctx, &req); err != nil {
		return domain.Subscription{}, err
	}
	return req, nil
}

func (s *Service) GetSubscription(ctx context.Context, id uint) (domain.Subscription, error) {
	sub, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Subscription{}, ErrNotFound
	}
	return sub, nil
}

func (s *Service) ListSubscriptions(ctx context.Context, userID, serviceName string) ([]domain.Subscription, error) {
	userID = normalizeUUID(userID)
	serviceName = strings.TrimSpace(serviceName)
	if userID != "" && !uuidRe.MatchString(userID) {
		return nil, fmt.Errorf("%w: invalid user_id", ErrBadRequest)
	}
	return s.repo.List(ctx, repopg.ListFilter{UserID: userID, ServiceName: serviceName})
}

func (s *Service) UpdateSubscription(ctx context.Context, id uint, patch map[string]any) (domain.Subscription, error) {
	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.Subscription{}, ErrNotFound
	}

	if v, ok := patch["service_name"]; ok {
		if v == nil {
			return domain.Subscription{}, fmt.Errorf("%w: service_name cannot be null", ErrBadRequest)
		}
		name, ok := v.(string)
		if !ok {
			return domain.Subscription{}, fmt.Errorf("%w: invalid service_name", ErrBadRequest)
		}
		current.ServiceName = strings.TrimSpace(name)
	}

	if v, ok := patch["price"]; ok {
		switch x := v.(type) {
		case float64:
			current.Price = int64(x)
		case int64:
			current.Price = x
		case int:
			current.Price = int64(x)
		default:
			return domain.Subscription{}, fmt.Errorf("%w: invalid price", ErrBadRequest)
		}
	}

	if v, ok := patch["user_id"]; ok {
		if v == nil {
			return domain.Subscription{}, fmt.Errorf("%w: user_id cannot be null", ErrBadRequest)
		}
		userID, ok := v.(string)
		if !ok {
			return domain.Subscription{}, fmt.Errorf("%w: invalid user_id", ErrBadRequest)
		}
		current.UserID = normalizeUUID(userID)
	}

	if v, ok := patch["start_date"]; ok {
		if v == nil {
			return domain.Subscription{}, fmt.Errorf("%w: start_date cannot be null", ErrBadRequest)
		}
		m, ok := v.(MonthYear)
		if !ok {
			return domain.Subscription{}, fmt.Errorf("%w: invalid start_date", ErrBadRequest)
		}
		current.StartDate = monthStart(m.Time)
	}

	if v, ok := patch["end_date"]; ok {
		if v == nil {
			current.EndDate = nil
		} else {
			m, ok := v.(MonthYear)
			if !ok {
				return domain.Subscription{}, fmt.Errorf("%w: invalid end_date", ErrBadRequest)
			}
			end := monthStart(m.Time)
			current.EndDate = &end
		}
	}

	current.ServiceName = strings.TrimSpace(current.ServiceName)
	current.UserID = normalizeUUID(current.UserID)

	if err := validateCreate(current); err != nil {
		return domain.Subscription{}, err
	}
	if current.EndDate != nil && current.EndDate.Before(current.StartDate) {
		return domain.Subscription{}, fmt.Errorf("%w: end_date cannot be before start_date", ErrBadRequest)
	}

	slog.Info("updating subscription", "id", id)
	if err := s.repo.Update(ctx, &current); err != nil {
		return domain.Subscription{}, err
	}
	return current, nil
}

func (s *Service) DeleteSubscription(ctx context.Context, id uint) error {
	_, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return ErrNotFound
	}
	slog.Info("deleting subscription", "id", id)
	return s.repo.Delete(ctx, id)
}

func (s *Service) Summary(ctx context.Context, from, to MonthYear, userID, serviceName string) (SummaryResult, error) {
	userID = normalizeUUID(userID)
	serviceName = strings.TrimSpace(serviceName)
	if userID != "" && !uuidRe.MatchString(userID) {
		return SummaryResult{}, fmt.Errorf("%w: invalid user_id", ErrBadRequest)
	}
	if from.Time.After(to.Time) {
		return SummaryResult{}, fmt.Errorf("%w: from cannot be after to", ErrBadRequest)
	}

	subs, err := s.repo.FindForSummary(ctx, monthStart(from.Time), monthStart(to.Time), repopg.SummaryFilter{
		UserID:      userID,
		ServiceName: serviceName,
	})
	if err != nil {
		return SummaryResult{}, err
	}

	var total int64
	for _, sub := range subs {
		total += sub.Price * overlapMonths(sub.StartDate, sub.EndDate, monthStart(from.Time), monthStart(to.Time))
	}
	return SummaryResult{TotalPrice: total}, nil
}

func validateCreate(sub domain.Subscription) error {
	if strings.TrimSpace(sub.ServiceName) == "" || len(strings.TrimSpace(sub.ServiceName)) > 200 {
		return fmt.Errorf("%w: service_name must be 1..200 characters", ErrBadRequest)
	}
	if sub.Price < 0 {
		return fmt.Errorf("%w: price must be non-negative", ErrBadRequest)
	}
	if !uuidRe.MatchString(sub.UserID) {
		return fmt.Errorf("%w: invalid user_id", ErrBadRequest)
	}
	if sub.StartDate.IsZero() {
		return fmt.Errorf("%w: start_date is required", ErrBadRequest)
	}
	return nil
}

func normalizeUUID(v string) string {
	return strings.ToLower(strings.TrimSpace(v))
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func overlapMonths(start time.Time, end *time.Time, periodStart, periodEnd time.Time) int64 {
	actualEnd := periodEnd
	if end != nil {
		actualEnd = *end
	}
	start = monthStart(start)
	actualEnd = monthStart(actualEnd)
	periodStart = monthStart(periodStart)
	periodEnd = monthStart(periodEnd)

	if start.Before(periodStart) {
		start = periodStart
	}
	if actualEnd.After(periodEnd) {
		actualEnd = periodEnd
	}
	if actualEnd.Before(start) {
		return 0
	}
	return int64((actualEnd.Year()-start.Year())*12 + int(actualEnd.Month()-start.Month()) + 1)
}
