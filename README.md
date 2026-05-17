# Subscriptions API

REST API для агрегации данных об онлайн-подписках пользователей.

## Запуск

```bash
docker-compose up --build
```

Сервис поднимется на `http://localhost:8080`.

## Переменные окружения

Параметры берутся из `.env` файла или из окружения:

- `HTTP_ADDR` — адрес HTTP-сервера
- `DATABASE_URL` — строка подключения к PostgreSQL
- `LOG_LEVEL` — уровень логирования

Пример лежит в `.env.example`.

## Миграции

Миграции применяются автоматически при старте контейнера API.

## Проверка

```bash
curl http://localhost:8080/healthz
```

## Основные эндпоинты

### Создать подписку

`POST /subscriptions`

Body:

```json
{
  "service_name": "Yandex Plus",
  "price": 400,
  "user_id": "60601fee-2bf1-4721-ae6f-7636e79a0cba",
  "start_date": "07-2025",
  "end_date": "08-2025"
}
```

### Получить список подписок

`GET /subscriptions?user_id=...&service_name=...`

### Получить подписку по id

`GET /subscriptions/{id}`

### Обновить подписку

`PATCH /subscriptions/{id}`

### Удалить подписку

`DELETE /subscriptions/{id}`

### Подсчитать сумму за период

`GET /subscriptions/summary?from=07-2025&to=12-2025&user_id=...&service_name=...`

Сумма считается по месяцам внутри выбранного периода, с учётом подписок, активных в эти месяцы.



