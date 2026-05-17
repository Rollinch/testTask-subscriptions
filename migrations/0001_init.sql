-- +goose Up
CREATE TABLE subscriptions (
    id BIGSERIAL PRIMARY KEY,
    service_name VARCHAR(200) NOT NULL,
    price BIGINT NOT NULL CHECK (price >= 0),
    user_id VARCHAR(36) NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_subscriptions_service_name_not_blank
        CHECK (char_length(btrim(service_name)) BETWEEN 1 AND 200),
    CONSTRAINT chk_subscriptions_user_uuid
        CHECK (user_id ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'),
    CONSTRAINT chk_subscriptions_start_date_month_start
        CHECK (extract(day from start_date) = 1),
    CONSTRAINT chk_subscriptions_end_date_month_start
        CHECK (end_date IS NULL OR extract(day from end_date) = 1),
    CONSTRAINT chk_subscriptions_end_after_start
        CHECK (end_date IS NULL OR end_date >= start_date)
);

CREATE INDEX idx_subscriptions_user_id ON subscriptions(user_id);
CREATE INDEX idx_subscriptions_service_name ON subscriptions(service_name);
CREATE INDEX idx_subscriptions_period ON subscriptions(start_date, end_date);
CREATE INDEX idx_subscriptions_filter ON subscriptions(user_id, service_name, start_date, end_date);

-- +goose Down
DROP TABLE IF EXISTS subscriptions;
