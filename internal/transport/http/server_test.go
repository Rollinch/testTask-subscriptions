package httptransport

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"subscriptions-api/internal/domain"
	repopg "subscriptions-api/internal/repository/postgres"
	"subscriptions-api/internal/service"
)

type stubRepo struct{}

func (s stubRepo) Create(ctx context.Context, sub *domain.Subscription) error { return nil }
func (s stubRepo) GetByID(ctx context.Context, id uint) (domain.Subscription, error) {
	return domain.Subscription{ID: id}, nil
}
func (s stubRepo) List(ctx context.Context, filter repopg.ListFilter) ([]domain.Subscription, error) {
	return []domain.Subscription{}, nil
}
func (s stubRepo) Update(ctx context.Context, sub *domain.Subscription) error { return nil }
func (s stubRepo) Delete(ctx context.Context, id uint) error                  { return nil }
func (s stubRepo) FindForSummary(ctx context.Context, periodStart, periodEnd time.Time, filter repopg.SummaryFilter) ([]domain.Subscription, error) {
	return []domain.Subscription{}, nil
}

func newTestApp() *App {
	return &App{
		svc:    service.New(stubRepo{}),
		mux:    http.NewServeMux(),
		logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

func TestCreateSubscriptionValidation(t *testing.T) {
	app := newTestApp()
	app.routes()

	req := httptest.NewRequest(http.MethodPost, "/subscriptions", bytes.NewBufferString(`{"service_name":"   ","price":400,"user_id":"60601fee-2bf1-4721-ae6f-7636e79a0cba","start_date":"07-2025"}`))
	rec := httptest.NewRecorder()

	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateSubscriptionOk(t *testing.T) {
	app := newTestApp()
	app.routes()

	req := httptest.NewRequest(http.MethodPost, "/subscriptions", bytes.NewBufferString(`{"service_name":"Yandex Plus","price":400,"user_id":"60601fee-2bf1-4721-ae6f-7636e79a0cba","start_date":"07-2025"}`))
	rec := httptest.NewRecorder()

	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
}
