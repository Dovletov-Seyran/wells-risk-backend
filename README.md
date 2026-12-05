# wells-risk-backend

Веб-сервис справочника критериев шкалы Уэллса для оценки риска тромбоза глубоких вен.
Лабораторная работа №4 и дополнительное задание «Индексы в БД». `Go` + `gin-gonic` + `gORM` + `PostgreSQL` + `MinIO` + `Redis` + `JWT` + `Swagger`.

## Запуск

```bash
docker compose up -d --wait   # PostgreSQL, Silo, Redis, Adminer
go run ./cmd/migrate          # миграции и врач по умолчанию
go run ./cmd/wells            # веб-сервис на http://localhost:18080
```

Swagger: http://localhost:18080/swagger/index.html. Документация генерируется из комментариев к методам:

```bash
swag init -g cmd/wells/main.go --parseInternal
```

Порты: веб-сервис 18080, PostgreSQL 15432, объектное хранилище 19000 (консоль 19001), Adminer 18081, Redis 6379.

Для объектного хранилища используется образ Silo, совместимый с S3 API и форматом данных MinIO.

Разрешённые источники запросов для CORS задаются списком `CORSAllowedOrigins` в `config/config.toml`.
В список входят локальные адреса React и адреса WebView Tauri.

Настройки сервиса (адрес и порт), JWT и таймауты Redis — в `config/config.toml`, переменные окружения — в `.env`:

| Переменная | Назначение |
|---|---|
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME` | подключение к PostgreSQL |
| `MINIO_ENDPOINT` | адрес MinIO для загрузки файлов |
| `MINIO_ACCESS_KEY`, `MINIO_SECRET_KEY` | ключи доступа MinIO |
| `MINIO_BUCKET_NAME` | бакет с файлами критериев |
| `MINIO_PUBLIC_URL` | публичный адрес MinIO для ссылок в ответах |
| `REDIS_HOST`, `REDIS_PORT`, `REDIS_USER`, `REDIS_PASSWORD` | подключение к Redis |
| `JWT_TOKEN` | секрет для подписи JWT |

## Авторизация

* Аутентификация `POST /api/physicians/login` возвращает JWT (`access_token`), подписанный HS256, срок действия 1 час.
* Токен передаётся в заголовке `Authorization: Bearer <access_token>`.
* Деавторизация `POST /api/physicians/logout` записывает токен в blacklist Redis
  (ключ `wells_service.jwt.<токен>`) до истечения его срока, после этого токен не принимается.
* Роли: `0` — врач (создатель критериев), `1` — модератор. Роль передаётся в JWT.
* Гостю доступно только чтение: список критериев и лента. Методы создателя без токена возвращают 403.
* Создатель критерия при добавлении берётся из JWT.

## Методы веб-сервиса

Авторизация: «—» — доступно гостю, «JWT» — только с токеном врача или модератора.

### Домен критериев Уэллса

| Метод | URL | Авторизация | Параметры | Ответ | Коды |
|---|---|---|---|---|---|
| GET | `/api/criteria` | — | `min_points` — минимальный вес, `page` — номер страницы с 1, `limit` — размер страницы от 1 до 100. По умолчанию страница 1 по 10 критериев | `{total, page, limit, data}`, где `total` — число опубликованных критериев после фильтрации, `is_mine` = 1 для своих критериев | 200, 400, 500 |
| GET | `/api/criteria/feed` | — | `feed_session_id` — сессия ленты, `feed_batch` — номер сотни, `criterion_id` — текущий критерий, `next=true` — запрос следующего | критерий с полями `feed_session_id`, `feed_batch` и `feed_position`. Позиция 0 означает, что карточка открыта из плитки и отсутствует в текущей сотне | 200, 400, 404, 500 |
| GET | `/api/criteria/catalog` | — | — | массив опубликованных критериев с заполненным `description_en` | 200, 500 |
| GET | `/api/criteria/draft` | JWT | — | черновик текущего врача, ид не указывается | 200, 403, 404 |
| POST | `/api/criteria` | JWT | форма: `criterion_name`, `short_description`, `criterion_group`, `wells_points`, файлы `image`, `video` | созданный критерий в статусе черновик | 201, 400, 403, 409, 500 |
| PUT | `/api/criteria/:id/publish` | JWT | необязательный JSON: `short_description`, `criterion_group`, `wells_points`. Без тела сохраняются поля черновика | опубликованный критерий | 200, 400, 403, 404 |
| DELETE | `/api/criteria/:id` | JWT | — | пустое тело, логическое удаление | 204, 400, 403, 404 |
| POST | `/api/criteria/:id/like` | JWT | JSON: `{"value": 1}` ставит лайк, `{"value": 0}` отменяет | критерий с пересчитанными лайками | 200, 400, 403, 404, 500 |

### Домен врачей

| Метод | URL | Авторизация | Параметры | Ответ | Коды |
|---|---|---|---|---|---|
| POST | `/api/physicians/register` | — | JSON: `login`, `password`, `full_name` | `{"ok": true}` | 200, 400, 409, 500 |
| POST | `/api/physicians/login` | — | JSON: `login`, `password` | `{"expires_in", "access_token", "token_type": "Bearer"}`; неверный логин или пароль — 403 | 200, 400, 403, 500 |
| POST | `/api/physicians/logout` | JWT | заголовок `Authorization` | пустое тело, токен в blacklist Redis | 200, 400, 403, 500 |

### Правила

* Записи в статусе `удалён` на клиент не передаются.
* Статусы меняются только вперёд: `черновик` → `опубликован` → `удалён`, вернуть в черновик нельзя.
* Публиковать и удалять можно только свои критерии, у врача не более одного черновика.
* Системные поля (ид, статус, создатель, даты создания и формирования) с клиента не принимаются,
  они вычисляются на бэкенде через авторизацию и бизнес-логику.
* Изображение и видео передаются файлами, имена объектов генерируются на латинице
  (`criterion_<ид>_image_<время>.jpg`), в БД хранятся только ключи объектов.

## Пагинация, индекс и лента

После миграции выполните `go run ./cmd/seed`. Скрипт добавляет 100 001 опубликованный учебный критерий с Go Faker от имени врача по умолчанию. Повторный запуск добавляет только недостающее число учебных записей. Значение +3 встречается редко, чтобы показать селективную фильтрацию по индексу.

1. На плитке задайте минимальный вес и переключите страницу. В Network у запроса `GET /api/criteria` видны параметры `min_points`, `page` и `limit`.
2. В PostgreSQL сравните план и строку `Execution Time` для запроса подсчёта критериев с включённым и отключённым индексом. Миграция создаёт индекс, последний запрос ниже восстанавливает его после проверки.

   ```sql
   CREATE INDEX IF NOT EXISTS idx_wells_criteria_wells_points ON wells_criteria (wells_points);
   ANALYZE wells_criteria;
   EXPLAIN (ANALYZE, BUFFERS)
   SELECT count(*) FROM wells_criteria
   WHERE criterion_status = 'опубликован' AND wells_points >= 3;

   DROP INDEX idx_wells_criteria_wells_points;
   EXPLAIN (ANALYZE, BUFFERS)
   SELECT count(*) FROM wells_criteria
   WHERE criterion_status = 'опубликован' AND wells_points >= 3;

   CREATE INDEX idx_wells_criteria_wells_points ON wells_criteria (wells_points);
   ```

3. Возьмите `feed_session_id` из ответа `GET /api/criteria/feed`. Посмотрите запись в Redis, подставив выданный UUID вместо `<UUID>`.

   ```bash
   docker compose exec redis redis-cli --askpass GET 'wells_service.feed.<UUID>'
   ```

Сессия ленты создаётся при открытии React-приложения и живёт один час после создания или смены сотни. В Redis хранится номер сотни и список из 100 пар `position` и `criterion_id`. После последней позиции запрос с `next=true` заменяет набор. Пока опубликованных критериев меньше 100, используются все доступные.

## Таблицы базы данных

### `wells_criteria` — критерии шкалы Уэллса (услуги)

| Столбец | Тип | Описание |
|---|---|---|
| `criterion_id` | serial, PK | идентификатор критерия |
| `criterion_name` | varchar(150), not null | название критерия |
| `short_description` | varchar(500) | клиническое описание критерия |
| `description_en` | varchar(100), not null | английское описание для поиска по изображению, 50–100 символов для новых карточек |
| `criterion_status` | varchar(20), not null | статус: черновик, опубликован, удалён |
| `image_key` | varchar(255), not null | ключ изображения в MinIO |
| `video_key` | varchar(255), not null | ключ короткого видео в MinIO |
| `wells_points` | numeric(3,1) | вес критерия в баллах Уэллса |
| `criterion_group` | varchar(50) | группа критерия |
| `created_at` | timestamp, not null | дата создания черновика |
| `formed_at` | timestamp | дата публикации |
| `creator_id` | integer, not null, FK → `physicians` | врач-создатель критерия |

### `physicians` — врачи

| Столбец | Тип | Описание |
|---|---|---|
| `physician_id` | serial, PK | идентификатор врача |
| `physician_uuid` | uuid, not null, unique | uuid врача, передаётся в JWT |
| `login` | varchar(50), not null, unique | логин |
| `password` | varchar(100), not null | sha1-хеш пароля |
| `full_name` | varchar(150) | ФИО врача |
| `role` | bigint, not null, default 0 | роль: 0 — врач, 1 — модератор |

### `criterion_likes` — лайки врачей

| Столбец | Тип | Описание |
|---|---|---|
| `like_id` | serial, PK | идентификатор лайка |
| `criterion_id` | integer, not null, FK → `wells_criteria` | критерий |
| `physician_id` | integer, not null, FK → `physicians` | врач |

Уникальный индекс `idx_like_criterion_physician` по паре `criterion_id` + `physician_id`:
один врач не может поставить лайк критерию дважды.

## Структура проекта

```
cmd/wells                 точка входа веб-сервиса, общее описание Swagger
cmd/migrate               миграции схемы и врач по умолчанию
config/config.toml        настройки сервиса, JWT и Redis
docs                      документация Swagger, генерируется swag
internal/pkg/app          приложение: запуск сервера, эндпоинты, аутентификация, middleware
internal/app/config       чтение конфигурации
internal/app/ds           модели, сериализаторы, JWT claims
internal/app/dsn          строка подключения к PostgreSQL
internal/app/handler      обработчики методов критериев
internal/app/redis        клиент Redis и blacklist JWT
internal/app/repository   работа с PostgreSQL и MinIO
internal/app/role         роли врачей
```
