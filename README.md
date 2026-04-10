# Job Intel

Платформа для сбора и анализа вакансий с Habr Career и HeadHunter. Извлекает навыки из описаний вакансий и предоставляет результаты через CLI или HTTP-сервер с веб-интерфейсом.

## Возможности

- Парсинг вакансий с **Habr Career** (HTML, параллельный обход страниц деталей) и **HeadHunter** (JSON API)
- Извлечение навыков из описаний вакансий по словарю ключевых слов
- Дедупликация вакансий по отпечатку (`SHA-256` от `title|company|url`)
- Вывод топ навыков и списка вакансий через CLI
- HTTP-сервер с REST API и веб-интерфейсом
- Потокобезопасное хранилище в памяти

## Требования

- Go 1.25.5+

## Установка

```bash
git clone git@github.com:NodeLie/job_intel.git
cd job_intel
go mod download
```

## Сборка

```bash
go build ./cmd/app      # CLI-бинарник
go build ./cmd/server   # HTTP-сервер
```

## Использование

### CLI

```bash
# Запуск с параметрами по умолчанию (Habr Career, ключевое слово: Go)
go run ./cmd/app

# Поиск на HeadHunter
go run ./cmd/app -source hh -keyword "Go разработчик" -pages 2

# Доступные флаги
go run ./cmd/app \
  -source habr|hh          # источник вакансий (по умолчанию: habr)
  -keyword "Go"            # ключевое слово поиска
  -pages 2                 # количество страниц (только для hh, 20 вакансий/страница)
  -experience junior|...   # уровень опыта
  -work-format remote|...  # формат работы
  -salary 150000           # минимальная зарплата
  -currency RUR            # валюта зарплаты
  -only-with-salary        # только вакансии с указанной зарплатой
  -search-period 7         # период поиска в днях
  -order-by relevance|...  # сортировка
```

Результат — топ-10 навыков и список вакансий с кратким описанием.

### HTTP-сервер

```bash
# Запуск (по умолчанию :8080)
go run ./cmd/server

# Указать другой порт
ADDR=:9090 go run ./cmd/server
```

#### Эндпоинты

| Метод | Путь | Описание |
|-------|------|----------|
| `GET` | `/` | Веб-интерфейс (`web/index.html`) |
| `GET` | `/jobs` | Все сохранённые вакансии (JSON) |
| `GET` | `/stats?top=N` | Топ N навыков по частоте (по умолчанию 20) |
| `POST` | `/fetch` | Запустить асинхронный сбор вакансий |
| `GET` | `/fetch/status` | Статус сбора: `idle` или `busy` |

Тело запроса для `POST /fetch`:
```json
{
  "keyword": "Go",
  "source": "hh",
  "pages": 2
}
```

Одновременные запросы `/fetch` сериализуются; повторный вызов во время выполнения возвращает HTTP 409.

## Архитектура

Два точки входа используют общие внутренние пакеты:

```
cmd/app        — CLI: fetch → вывод статистики и списка вакансий
cmd/server     — HTTP-сервер + веб-интерфейс (web/index.html)
```

Внутренние слои (чистая архитектура — domain без внешних зависимостей):

```
internal/domain      — типы Job, Salary, Level, Source
internal/repository  — интерфейс JobRepository + потокобезопасная реализация в памяти
internal/parser      — интерфейс JobParser + HabrParser (goquery) + HHParser (JSON API)
internal/service     — JobService: оркестрация parse → дедупликация → сохранение
internal/analyzer    — SkillExtractor (поиск по подстроке) + CountSkills/TopSkills
```

**Поток данных**: точка входа → `JobService.FetchAndStoreJobs()` → парсер → извлечение навыков → дедупликация по `Fingerprint` → `MemoryJobRepository.Save()`.

## Разработка

```bash
go test ./...             # все тесты
go test ./internal/...    # тесты конкретного пакета
go vet ./...              # статический анализ
```
