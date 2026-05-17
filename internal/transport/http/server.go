package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"subscriptions-api/internal/config"
	"subscriptions-api/internal/domain"
	repopg "subscriptions-api/internal/repository/postgres"
	"subscriptions-api/internal/service"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type SubscriptionService interface {
	CreateSubscription(ctx context.Context, req domain.Subscription) (domain.Subscription, error)
	GetSubscription(ctx context.Context, id uint) (domain.Subscription, error)
	ListSubscriptions(ctx context.Context, userID, serviceName string) ([]domain.Subscription, error)
	UpdateSubscription(ctx context.Context, id uint, patch map[string]any) (domain.Subscription, error)
	DeleteSubscription(ctx context.Context, id uint) error
	Summary(ctx context.Context, from, to service.MonthYear, userID, serviceName string) (service.SummaryResult, error)
}

type App struct {
	svc    SubscriptionService
	mux    *http.ServeMux
	logger *slog.Logger
}

type HealthResponse struct {
	Status string `json:"status"`
}

type CreateSubscriptionRequest struct {
	ServiceName string  `json:"service_name" example:"Yandex Plus"`
	Price       int64   `json:"price" example:"400"`
	UserID      string  `json:"user_id" example:"60601fee-2bf1-4721-ae6f-7636e79a0cba"`
	StartDate   string  `json:"start_date" example:"07-2025"`
	EndDate     *string `json:"end_date,omitempty" example:"08-2025"`
}

type UpdateSubscriptionRequest struct {
	ServiceName *string `json:"service_name,omitempty" example:"Yandex Plus"`
	Price       *int64  `json:"price,omitempty" example:"500"`
	UserID      *string `json:"user_id,omitempty" example:"60601fee-2bf1-4721-ae6f-7636e79a0cba"`
	StartDate   *string `json:"start_date,omitempty" example:"07-2025"`
	EndDate     *string `json:"end_date,omitempty" example:"08-2025"`
}

type SubscriptionResponse struct {
	ID          uint      `json:"id"`
	ServiceName string    `json:"service_name"`
	Price       int64     `json:"price"`
	UserID      string    `json:"user_id"`
	StartDate   string    `json:"start_date"`
	EndDate     *string   `json:"end_date"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type SubscriptionListResponse struct {
	Items []SubscriptionResponse `json:"items"`
}

func NewApp(cfg config.Config, logger *slog.Logger) (*App, error) {
	db, err := gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	repo := repopg.New(db)
	svc := service.New(repo)

	app := &App{
		svc:    svc,
		mux:    http.NewServeMux(),
		logger: logger,
	}
	app.routes()
	return app, nil
}

func (a *App) Handler() http.Handler {
	return a.withMiddleware(a.mux)
}

func (a *App) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lrw := &loggingResponseWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(lrw, r)
		a.logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", lrw.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"remote_addr", r.RemoteAddr,
		)
	})
}

func (a *App) routes() {
	a.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			notFound(w)
			return
		}
		http.Redirect(w, r, "/swagger/", http.StatusFound)
	})
	a.mux.HandleFunc("/healthz", a.healthz)
	a.mux.HandleFunc("/swagger/", a.serveSwaggerUI)
	a.mux.HandleFunc("/swagger.yaml", a.serveSwagger)
	a.mux.HandleFunc("/subscriptions", a.subscriptionsRoot)
	a.mux.HandleFunc("/subscriptions/", a.subscriptionsSub)
}

func (a *App) serveSwaggerUI(w http.ResponseWriter, r *http.Request) {
	const page = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Subscriptions API Swagger</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
  <style>html,body{margin:0;padding:0;height:100%%}#swagger-ui{height:100%%}</style>
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = () => {
      window.ui = SwaggerUIBundle({
        url: '/swagger.yaml',
        dom_id: '#swagger-ui',
        deepLinking: true,
        presets: [SwaggerUIBundle.presets.apis],
        layout: 'BaseLayout'
      });
    };
  </script>
</body>
</html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, page)
}

func (a *App) serveSwagger(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/x-yaml; charset=utf-8")
	http.ServeFile(w, r, "docs/swagger.yaml")
}

// healthz godoc
// @Summary Health check
// @Tags system
// @Produce json
// @Success 200 {object} HealthResponse
// @Router /healthz [get]
func (a *App) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}

func (a *App) subscriptionsRoot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/subscriptions" && r.URL.Path != "/subscriptions/" {
		notFound(w)
		return
	}
	switch r.Method {
	case http.MethodPost:
		a.createSubscription(w, r)
	case http.MethodGet:
		a.listSubscriptions(w, r)
	default:
		methodNotAllowed(w)
	}
}

func (a *App) subscriptionsSub(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/subscriptions/")
	if path == "" {
		methodNotAllowed(w)
		return
	}

	if strings.Trim(path, "/") == "summary" {
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		a.summary(w, r)
		return
	}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	id, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil || id == 0 {
		badRequest(w, fmt.Errorf("invalid subscription id"))
		return
	}

	if len(parts) != 1 {
		notFound(w)
		return
	}

	switch r.Method {
	case http.MethodGet:
		a.getSubscription(w, r, uint(id))
	case http.MethodPatch:
		a.updateSubscription(w, r, uint(id))
	case http.MethodDelete:
		a.deleteSubscription(w, r, uint(id))
	default:
		methodNotAllowed(w)
	}
}

// createSubscription godoc
// @Summary Create subscription
// @Tags subscriptions
// @Accept json
// @Produce json
// @Param request body CreateSubscriptionRequest true "Create subscription"
// @Success 201 {object} SubscriptionResponse
// @Failure 400 {object} map[string]string
// @Router /subscriptions [post]
func (a *App) createSubscription(w http.ResponseWriter, r *http.Request) {
	var req CreateSubscriptionRequest
	if err := decodeJSON(r.Body, &req); err != nil {
		badRequest(w, err)
		return
	}

	start, err := service.ParseMonthYear(req.StartDate)
	if err != nil {
		badRequest(w, err)
		return
	}

	var end *time.Time
	if req.EndDate != nil {
		parsed, err := service.ParseMonthYear(*req.EndDate)
		if err != nil {
			badRequest(w, err)
			return
		}
		t := parsed.Time
		end = &t
	}

	sub, err := a.svc.CreateSubscription(r.Context(), domain.Subscription{
		ServiceName: req.ServiceName,
		Price:       req.Price,
		UserID:      req.UserID,
		StartDate:   start.Time,
		EndDate:     end,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, subscriptionResponse(sub))
}

// getSubscription godoc
// @Summary Get subscription by id
// @Tags subscriptions
// @Produce json
// @Param id path int true "Subscription ID"
// @Success 200 {object} SubscriptionResponse
// @Failure 404 {object} map[string]string
// @Router /subscriptions/{id} [get]
func (a *App) getSubscription(w http.ResponseWriter, r *http.Request, id uint) {
	sub, err := a.svc.GetSubscription(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, subscriptionResponse(sub))
}

// listSubscriptions godoc
// @Summary List subscriptions
// @Tags subscriptions
// @Produce json
// @Param user_id query string false "Filter by user id"
// @Param service_name query string false "Filter by service name"
// @Success 200 {object} SubscriptionListResponse
// @Failure 400 {object} map[string]string
// @Router /subscriptions [get]
func (a *App) listSubscriptions(w http.ResponseWriter, r *http.Request) {
	items, err := a.svc.ListSubscriptions(r.Context(), r.URL.Query().Get("user_id"), r.URL.Query().Get("service_name"))
	if err != nil {
		writeServiceError(w, err)
		return
	}

	res := make([]SubscriptionResponse, 0, len(items))
	for _, item := range items {
		res = append(res, subscriptionResponse(item))
	}
	writeJSON(w, http.StatusOK, SubscriptionListResponse{Items: res})
}

// updateSubscription godoc
// @Summary Update subscription
// @Tags subscriptions
// @Accept json
// @Produce json
// @Param id path int true "Subscription ID"
// @Param body body UpdateSubscriptionRequest true "Patch subscription"
// @Success 200 {object} SubscriptionResponse
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /subscriptions/{id} [patch]
func (a *App) updateSubscription(w http.ResponseWriter, r *http.Request, id uint) {
	var raw map[string]json.RawMessage
	if err := decodeJSON(r.Body, &raw); err != nil {
		if errors.Is(err, io.EOF) {
			badRequest(w, fmt.Errorf("request body is required"))
			return
		}
		badRequest(w, err)
		return
	}

	patch := map[string]any{}

	if v, ok := raw["service_name"]; ok {
		if string(v) == "null" {
			badRequest(w, fmt.Errorf("service_name cannot be null"))
			return
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			badRequest(w, fmt.Errorf("invalid service_name"))
			return
		}
		patch["service_name"] = s
	}

	if v, ok := raw["price"]; ok {
		var n int64
		if err := json.Unmarshal(v, &n); err != nil {
			badRequest(w, fmt.Errorf("invalid price"))
			return
		}
		patch["price"] = n
	}

	if v, ok := raw["user_id"]; ok {
		if string(v) == "null" {
			badRequest(w, fmt.Errorf("user_id cannot be null"))
			return
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			badRequest(w, fmt.Errorf("invalid user_id"))
			return
		}
		patch["user_id"] = s
	}

	if v, ok := raw["start_date"]; ok {
		if string(v) == "null" {
			badRequest(w, fmt.Errorf("start_date cannot be null"))
			return
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			badRequest(w, err)
			return
		}
		m, err := service.ParseMonthYear(s)
		if err != nil {
			badRequest(w, err)
			return
		}
		patch["start_date"] = m
	}

	if v, ok := raw["end_date"]; ok {
		if string(v) == "null" {
			patch["end_date"] = nil
		} else {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				badRequest(w, err)
				return
			}
			m, err := service.ParseMonthYear(s)
			if err != nil {
				badRequest(w, err)
				return
			}
			patch["end_date"] = m
		}
	}

	sub, err := a.svc.UpdateSubscription(r.Context(), id, patch)
	if err != nil {
		writeServiceError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, subscriptionResponse(sub))
}

// deleteSubscription godoc
// @Summary Delete subscription
// @Tags subscriptions
// @Param id path int true "Subscription ID"
// @Success 204
// @Failure 404 {object} map[string]string
// @Router /subscriptions/{id} [delete]
func (a *App) deleteSubscription(w http.ResponseWriter, r *http.Request, id uint) {
	if err := a.svc.DeleteSubscription(r.Context(), id); err != nil {
		writeServiceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// summary godoc
// @Summary Calculate total price for a period
// @Tags subscriptions
// @Produce json
// @Param from query string true "Start month-year in MM-YYYY format"
// @Param to query string true "End month-year in MM-YYYY format"
// @Param user_id query string false "Filter by user id"
// @Param service_name query string false "Filter by service name"
// @Success 200 {object} service.SummaryResult
// @Failure 400 {object} map[string]string
// @Router /subscriptions/summary [get]
func (a *App) summary(w http.ResponseWriter, r *http.Request) {
	fromRaw := r.URL.Query().Get("from")
	toRaw := r.URL.Query().Get("to")
	if fromRaw == "" || toRaw == "" {
		badRequest(w, fmt.Errorf("from and to are required"))
		return
	}

	from, err := service.ParseMonthYear(fromRaw)
	if err != nil {
		badRequest(w, err)
		return
	}
	to, err := service.ParseMonthYear(toRaw)
	if err != nil {
		badRequest(w, err)
		return
	}

	result, err := a.svc.Summary(r.Context(), from, to, r.URL.Query().Get("user_id"), r.URL.Query().Get("service_name"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func subscriptionResponse(sub domain.Subscription) SubscriptionResponse {
	var endDate *string
	if sub.EndDate != nil {
		s := sub.EndDate.Format("01-2006")
		endDate = &s
	}
	return SubscriptionResponse{
		ID:          sub.ID,
		ServiceName: sub.ServiceName,
		Price:       sub.Price,
		UserID:      sub.UserID,
		StartDate:   sub.StartDate.Format("01-2006"),
		EndDate:     endDate,
		CreatedAt:   sub.CreatedAt,
		UpdatedAt:   sub.UpdatedAt,
	}
}

func decodeJSON(body io.ReadCloser, dst any) error {
	defer body.Close()
	dec := json.NewDecoder(io.LimitReader(body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrNotFound):
		notFound(w)
	case errors.Is(err, service.ErrBadRequest):
		badRequest(w, err)
	case errors.Is(err, service.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}

func notFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
}

func badRequest(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
}

func methodNotAllowed(w http.ResponseWriter) {
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *loggingResponseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
