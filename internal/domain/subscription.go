package domain

import "time"

type Subscription struct {
	ID          uint       `gorm:"primaryKey" json:"id"`
	ServiceName string     `gorm:"column:service_name;type:varchar(200);not null" json:"service_name"`
	Price       int64      `gorm:"column:price;not null" json:"price"`
	UserID      string     `gorm:"column:user_id;type:varchar(36);not null;index" json:"user_id"`
	StartDate   time.Time  `gorm:"column:start_date;type:date;not null;index" json:"-"`
	EndDate     *time.Time `gorm:"column:end_date;type:date;index" json:"-"`
	CreatedAt   time.Time  `gorm:"column:created_at;autoCreateTime" json:"created_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updated_at"`
}

func (Subscription) TableName() string { return "subscriptions" }
