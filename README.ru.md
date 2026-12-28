[EN](README.md) | [RU](README.ru.md)

# OpenCode Initializer v17.0.0

<p align="center">
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/test.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/test.yml?branch=main&label=tests" alt="Tests"></a>
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/shellcheck.yml"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/shellcheck.yml?branch=main&label=shellcheck" alt="ShellCheck"></a>
  <a href="https://alexandernarbaev.github.io/opencode_initializer/"><img src="https://img.shields.io/github/actions/workflow/status/AlexanderNarbaev/opencode_initializer/docs.yml?branch=main&label=docs" alt="Docs"></a>
  <a href="https://alexandernarbaev.github.io/opencode_initializer/"><img src="https://img.shields.io/badge/docs-online-4051b5.svg" alt="Documentation"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
  <a href="https://github.com/AlexanderNarbaev/opencode_initializer"><img src="https://img.shields.io/github/stars/AlexanderNarbaev/opencode_initializer?style=social" alt="GitHub stars"></a>
  <a href="https://gitverse.ru/AlexandrNarbaev/opencode_initializer"><img src="https://img.shields.io/badge/gitverse-mirror-8b5cf6.svg" alt="GitVerse Mirror"></a>
</p>

**OpenCode Initializer готовит рабочую среду для разработки на Linux и WSL2.** Установщик проверяет доступные инструменты, настраивает языки, Docker и OpenCode, сохраняет ход установки и помогает продолжить работу после сбоя.

После установки можно вести задачи в том же проекте. **AIPDLC** (Adaptive AI-native Engineering Lifecycle Platform) хранит требования, попытки, результаты проверок и решения людей. Для локального цикла достаточно Git, ядра на Go и изолированного исполнителя. Подписка на модель и кластер не требуются.

## С чего начать

| Задача | Команда | Что проверить |
|---|---|---|
| Осмотреть установщик | `bash setup.sh --help` | Режимы и параметры для своей системы |
| Подготовить новую машину | `bash setup.sh --dry-run --full` | Список действий до установки |
| Найти причину сбоя | `bash setup.sh --health` | Неисправные компоненты и доступность сервисов |
| Подготовить новый каталог | `bash setup.sh --new ~/Projects/example` | Созданные файлы проекта |
| Посмотреть план работ | `bash dev.sh aipdlc plan --explain` | Порядок, зависимости и основания прогноза |
| Проверить готовность | `bash dev.sh aipdlc readiness` | Источники, область проверки, оставшиеся пробелы |

### Установка

Откройте терминал Linux под своей учётной записью. В WSL2 выберите каталог в файловой системе Linux. Запомните ревизию, чтобы повторить установку с тем же исходным кодом.

```bash
git clone https://github.com/AlexanderNarbaev/opencode_initializer.git
cd opencode_initializer
git rev-parse HEAD
bash -n setup.sh
bash setup.sh --help
bash setup.sh --dry-run --full
```

Проверьте план и локальные настройки. Полная установка может менять системные пакеты, конфигурацию оболочки и сервисы. Выполняйте её только на машине, которую хотите настроить.

```bash
bash setup.sh --full
bash setup.sh --health
bash dev.sh list
```

Для существующего проекта сначала сохраните изменения в Git и сделайте резервную копию локальных настроек, которые Git игнорирует. После сбоя изучите журнал в `~/.cache/opencode-setup/`, устраните причину и повторите исходную команду. Установщик сверяется с файлом `progress`. Перед восстановлением через `--fix-config` сохраните свои настройки OpenCode, поскольку этот режим пересобирает конфигурацию.

### От задачи до результата

Пройдите [автономный пример](docs/guides/aipdlc-usage.ru.md) во временном репозитории. Исполнитель работает без сети в Linux-песочнице. Критерий задаёт проверяемый результат и команду. После успешной проверки задача ждёт решения человека. Подтверждение урока с исполняемой проверкой меняет последующие проверки проекта.

```bash
bash dev.sh aipdlc readiness --profile demo
bash dev.sh aipdlc measure --json
bash dev.sh aipdlc readiness --profile production --require
```

Последняя команда возвращает ненулевой код, пока отсутствуют обязательные подтверждения. Для запуска установленной панели выполните `bash dev.sh gui start` и откройте раздел **Readiness and evidence**. У CLI и панели [единый реестр](knowledge/readiness.json). Прохождение локального профиля или проверки kind не подтверждает развёртывание на внешней площадке. Отчёт об измерениях отдельно показывает ожидание приёмки, переделки и стоимость, если её можно установить.

## Как устроен проект

| Компонент | Ответственность |
|---|---|
| `setup.sh` и `src/lib/` | Установка, повторный запуск, инфраструктура и профили |
| `dev.sh` | Диагностика, управление средой и команды AIPDLC |
| `src/data/` | Каталоги провайдеров, политики, выбор маршрута и проверки |
| `contracts/`, `core/`, `operator/` | Контракты, планирование и исполнение локально или в Kubernetes |
| `knowledge/` | Задачи, инциденты, подтверждения и история проекта |
| `src/gui/` | Представление плана, измерений и доказательств |

[Архитектура AIPDLC](docs/architecture/aipdlc.ru.md) · [Критерии W8](docs/requirements/aipdlc-w8.ru.md) · [История решений](docs/guides/project-origins.ru.md) · [Автономная установка](docs/guides/airgap-offline.ru.md) · [Документация](https://alexandernarbaev.github.io/opencode_initializer/ru/)

## Режимы

| Режим | Флаг | Описание |
|--------|------|-----------|
| Full | `--full` (по умолч.) | Установка выбранных инструментов и сервисов |
| Reinit | `--reinit` | Переустановка инструментов, данные сохраняются |
| New Project | `--new <dir>` | Только инициализация нового проекта |
| CI/CD | `--ci` | Headless CI: OpenCode CLI + основные MCP |
| Health | `--health` | Полная диагностика |
| Update | `--update` | Обновление установленных инструментов |
| Upgrade | `--upgrade` | Полный цикл обновления системы |
| Interactive | `--interactive` | Покомпонентный выбор |
| Fix Config | `--fix-config` | Только перегенерация opencode.json |
| Fix ZSH | `--fix-zshrc` | Восстановление .zshrc |
| Dry Run | `--dry-run` | Режим предпросмотра, без изменений |
| Air Gap | `--airgap` | Полностью автономная установка из локального пакета |

## Ключи и релизы

Параметр `--keys-file` принимает путь к файлу вне репозитория. Ограничьте доступ владельцем командой `chmod 600`. Храните ключи отдельно от истории команд, журналов и конфигурации проекта. Перед подключением внешнего маршрута проверьте политику провайдеров.

Для установки из архива откройте [релизы](https://github.com/AlexanderNarbaev/opencode_initializer/releases). До распаковки проверьте контрольную сумму и сверьте удостоверение подписанта с [процессом выпуска](.github/workflows/release.yml).

### Профили развёртывания

```bash
# Корпоративная среда — подключение к существующей инфраструктуре
DEPLOYMENT_PROFILE=corporate \
  POSTGRES_MODE=external POSTGRES_EXTERNAL_URL=pg.internal:5432 \
  GRAFANA_MODE=external EXTERNAL_GRAFANA_URL=https://grafana.company.com \
  PROMETHEUS_MODE=external EXTERNAL_PROMETHEUS_URL=https://prom.internal:9090 \
  OTEL_EXPORTER_ENABLED=true OTEL_EXPORTER_ENDPOINT=otel-collector:4317 \
  bash setup.sh --full

# Автономный режим — только локальные LLM
bash setup.sh --isolated --full
```

### Интерактивный режим

```bash
bash setup.sh --interactive     # Выбор компонентов для установки
bash setup.sh --dry-run --full  # Предпросмотр без изменений
```

### CLI после установки

```bash
dev health              # Полная диагностика
dev list                # Список установленных компонентов
dev update              # Обновление всего + миграции
dev self-update         # Обновление самого установщика
dev version-check       # Сравнение установленных и актуальных версий
dev config              # Редактирование файла конфигурации
dev provider-check      # Проверка связи с AI-провайдерами
dev autoupdate          # Запуск полного обновления системы через topgrade
# dev remove java       # Удаление компонента по выбору
dev plugins list        # Показать установленные плагины
dev stability           # Диагностика зависаний: GPU, egress контейнеров, хранилище
dev credentials         # Проверка ключей провайдеров во всех хранилищах

# Наблюдаемость
dev observability status    # Статус Prometheus + Grafana
dev observability reload    # Перегенерация prometheus.yml + перезапуск
dev metrics start           # Запуск экспортёра метрик
dev metrics status          # Просмотр метрик в реальном времени

# Инфраструктура
dev infra up                # Запуск всех Docker-сервисов
dev infra status            # Обзор состояния контейнеров
dev infra down              # Остановка всех сервисов

# Isolated Circuit (автономный LLM)
dev isolated on              # Включение режима только локальных моделей
dev isolated status          # Проверка текущего состояния

# Управление моделями
dev models coding            # Получить рекомендацию модели для программирования
dev models install qwen3:32b # Загрузить локальную модель
dev models list-local        # Список установленных локальных моделей

# GUI и Cockpit
dev gui start                # Запуск Web GUI (http://localhost:4200)
cockpit                      # Запуск TUI (или 'dev install cockpit')

# Бэкап
dev backup create            # Бэкап всех конфигов
dev backup list              # Список доступных бэкапов
dev backup restore <file>    # Восстановление из бэкапа

# Добавление компонентов позже
dev install llm              # Добавить поддержку GPU/LLM
dev install docker           # Установить Docker Engine
```

## Стек наблюдаемости

### Компоненты

| Компонент | Порт | Описание | Автозапуск |
|-----------|------|----------|------------|
| **Prometheus** | 9090 | Сбор и хранение метрик | systemd `opencode-infra.service` |
| **Grafana** | 3001 | Дашборды (инфраструктура + производительность агентов) | systemd `opencode-infra.service` |
| **Node Exporter** | 9100 | Системные метрики (CPU, RAM, диск, uptime) | Docker `unless-stopped` |
| **OpenCode Metrics** | 9464 | Сессии, WAL, контейнеры, модели, конфигурация | systemd `opencode-metrics.service` |

### Дашборды

- **Обзор инфраструктуры** (`/d/opencode-infra`): Состояние контейнеров, подключения PostgreSQL, память Redis, коллекции Qdrant, uptime сервисов
- **Производительность агентов** (`/d/opencode-tokens`): Использование токенов, оценка стоимости, активные сессии, распределение моделей, затраты провайдеров

### Доступ

```bash
# Вкладка Metrics в Web GUI
http://localhost:4200  →  Вкладка Metrics (Grafana iframe)

# Cockpit TUI
cockpit → Вкладка 8 (Grafana) → Нажмите 'o' для открытия в браузере

# Прямой доступ
http://localhost:3001  →  Grafana (admin/admin)
http://localhost:9090  →  Prometheus
http://localhost:9464/metrics  →  Метрики OpenCode
```

## Управление портами

Все порты сервисов настраиваются через переменные окружения или `~/.config/opencode-setup/setup.conf`:

```bash
# Переопределение портов по умолчанию
POSTGRES_PORT=5433
GRAFANA_PORT=3002
METRICS_EXPORTER_PORT=9465

# Или авто-определение (установите 0)
POSTGRES_PORT=0   # Находит первый свободный порт ≥ 5432

# Режимы сервисов
POSTGRES_MODE=external  POSTGRES_EXTERNAL_URL=pg.internal:5432
REDIS_MODE=disabled
```

## Опции

| Флаг | Описание |
|------|----------|
| `-k, --api-key <key>` | API-ключ OpenCode Go |
| `--deepseek-key <key>` | API-ключ DeepSeek |
| `--isolated` | Включить Isolated Circuit Mode (только локальные LLM) |
| `--zai-key <key>` | API-ключ z.ai GLM |
| `--openrouter-key <key>` | API-ключ OpenRouter |
| `--alibaba-key <key>` | API-ключ Alibaba Qwen |
| `--deepinfra-key <key>` | API-ключ DeepInfra |
| `--with-observability` | Включить Prometheus + Grafana |
| `--with-grafana` | Включить дашборды Grafana |
| `--with-prometheus` | Включить мониторинг Prometheus |
| `--with-all-infra` | Включить все инфраструктурные сервисы |
| `--github-token <token>` | Персональный токен GitHub |
| `--gitlab-token <token>` | Персональный токен GitLab |
| `--google-maps-key <key>` | API-ключ Google Maps |
| `-s, --sudo-pass <pass>` | **[УСТАРЕЛО]** Используйте `SUDO_PASS` или интерактивный `read -s` |
| `-p, --project-dir <dir>` | Директория проектов (по умолчанию: ~/Projects) |
| `-n, --git-name <name>` | Имя пользователя Git |
| `-e, --git-email <email>` | Email пользователя Git |

## Поддержка платформ

| Пакетный менеджер | Дистрибутивы | Архитектура |
|-------------------|-------------|-------------|
| apt | Ubuntu, Debian, Mint, Pop!_OS | amd64, arm64 |
| dnf | Fedora, RHEL, CentOS Stream | amd64, arm64 |
| pacman | Arch, Manjaro, EndeavourOS | amd64 |
| apk | Alpine Linux | amd64, arm64 |
| zypper | openSUSE | amd64 |
| brew | macOS, Linuxbrew | amd64, arm64 |

## Документация

- [Полное руководство](https://alexandernarbaev.github.io/opencode_initializer/) — Сайт MkDocs Material (EN/RU)
- [Руководство по командной настройке](docs/guides/team-setup.ru.md) — онбординг коллег
- [Архитектура](https://alexandernarbaev.github.io/opencode_initializer/architecture/) — C4 диаграммы, справочник модулей
- [AGENTS.md](AGENTS.md) — Документация для AI-агентов
- [Руководство по участию](CONTRIBUTING.md)
- [Политика безопасности](SECURITY.md)
- [Кодекс поведения](CODE_OF_CONDUCT.md)
- [Список изменений](CHANGELOG.md)

## Сообщество

- [GitHub Issues](https://github.com/AlexanderNarbaev/opencode_initializer/issues)
- [Зеркало GitVerse](https://gitverse.ru/AlexandrNarbaev/opencode_initializer)

## Лицензия

MIT (c) 2025-2026 [Alexander Narbaev](https://github.com/AlexanderNarbaev)
