package postgres

import (
	"context"
	"time"

	"subscriptions-api/internal/domain"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

type ListFilter struct {
	UserID      string
	ServiceName string
}

type SummaryFilter struct {
	UserID      string
	ServiceName string
}

func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, sub *domain.Subscription) error {
	return r.db.WithContext(ctx).Create(sub).Error
}

func (r *Repository) GetByID(ctx context.Context, id uint) (domain.Subscription, error) {
	var sub domain.Subscription
	err := r.db.WithContext(ctx).First(&sub, id).Error
	return sub, err
}

func (r *Repository) List(ctx context.Context, filter ListFilter) ([]domain.Subscription, error) {
	var subs []domain.Subscription
	tx := r.db.WithContext(ctx).Model(&domain.Subscription{})
	if filter.UserID != "" {
		tx = tx.Where("user_id = ?", filter.UserID)
	}
	if filter.ServiceName != "" {
		tx = tx.Where("service_name = ?", filter.ServiceName)
	}
	err := tx.Order("created_at DESC, id DESC").Find(&subs).Error
	return subs, err
}

func (r *Repository) Update(ctx context.Context, sub *domain.Subscription) error {
	return r.db.WithContext(ctx).Save(sub).Error
}

func (r *Repository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&domain.Subscription{}, id).Error
}

func (r *Repository) FindForSummary(ctx context.Context, periodStart, periodEnd time.Time, filter SummaryFilter) ([]domain.Subscription, error) {
	var subs []domain.Subscription
	tx := r.db.WithContext(ctx).Model(&domain.Subscription{}).
		Where("start_date <= ? AND (end_date IS NULL OR end_date >= ?)", periodEnd, periodStart)
	if filter.UserID != "" {
		tx = tx.Where("user_id = ?", filter.UserID)
	}
	if filter.ServiceName != "" {
		tx = tx.Where("service_name = ?", filter.ServiceName)
	}
	err := tx.Find(&subs).Error
	return subs, err
}
