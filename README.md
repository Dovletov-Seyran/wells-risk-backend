# Оценка риска тромбоэмболических осложнений по шкале Уэллса

Учебный проект по курсу «Разработка интернет-приложений (РИП)»
Кафедра ИУ5, МГТУ им. Н.Э. Баумана, 2026

**Тема №13** (раздел «Медицина»)
**Группа:** ИУ5-55Б

## Предметная область

Справочник клинических критериев шкалы Уэллса для оценки риска тромбоза глубоких вен (ТГВ)
и тромбоэмболии лёгочной артерии (ТЭЛА).

## Репозитории

* Бэкенд: [wells-risk-backend](https://github.com/Dovletov-Seyran/wells-risk-backend)
* Фронтенд: [wells-risk-frontend](https://github.com/Dovletov-Seyran/wells-risk-frontend)

## Лабораторные работы

| № | Тема | Репозиторий | Ветка |
|---|---|---|---|
| 1 | Дизайн в Figma, шаблонизация, MinIO | бэкенд | [`criteria-templating-minio`](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-templating-minio) |
| 2 | База данных PostgreSQL, gORM | бэкенд | [`criteria-postgres-gorm`](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-postgres-gorm) |
| 3 | Веб-сервис, REST API | бэкенд | [`criteria-rest-api`](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-rest-api) |
| 4 | Авторизация JWT, Redis, Swagger | бэкенд | [`criteria-jwt-auth`](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-jwt-auth) |
| 5 | SPA на React для гостя | фронтенд | [`criteria-react-mock`](https://github.com/Dovletov-Seyran/wells-risk-frontend/tree/criteria-react-mock) |

## Продолжение проекта

| Разработка | Бэкенд | Фронтенд |
|---|---|---|
| Подключение React к API | [CORS](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-frontend-api), [публикация черновика](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-draft-publication) | [React и API](https://github.com/Dovletov-Seyran/wells-risk-frontend/tree/criteria-react-api) |
| Liquid Glass | | [Интерфейс](https://github.com/Dovletov-Seyran/wells-risk-frontend/tree/criteria-liquid-glass) |
| Индексы, пагинация и лента в Redis | [Индекс и лента](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-index-pagination) | [Плитка и лента](https://github.com/Dovletov-Seyran/wells-risk-frontend/tree/criteria-index-pagination) |
| Нативный справочник и поиск по изображению | [Английские описания и каталог](https://github.com/Dovletov-Seyran/wells-risk-backend/tree/criteria-tauri-clip) | [Tauri и SigLIP](https://github.com/Dovletov-Seyran/wells-risk-frontend/tree/criteria-tauri-clip) |
| GitHub Pages и PWA | | [Демонстрационная сборка](https://github.com/Dovletov-Seyran/wells-risk-frontend/tree/criteria-github-pages) |

Адрес гостевой версии после публикации — [Шкала Уэллса](https://dovletov-seyran.github.io/wells-risk-frontend/).
