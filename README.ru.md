[EN](README.md) | [RU](README.ru.md)

# OpenCode Initializer v17.1.0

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

Вести инженерные задачи можно независимо от установки среды. **AIPDLC** (Adaptive AI-native Engineering Lifecycle Platform) хранит требования, попытки, результаты проверок и решения людей. Для локального цикла достаточно Git, ядра на Go и изолированного исполнителя. Подписка на модель и кластер не требуются.

## Как опробовать систему в команде

**Выберите одно изменение, которое команда уже умеет проверять.** [Корпоративный пилот](docs/guides/corporate-pilot.ru.md) работает в отдельном каталоге. Полная установка, облачная учётная запись и ключ модели не требуются. Отдельно оцените результат проверки, решение человека и пользу для проекта.
[Скачать комплект W10 для Linux x86-64](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip) · [SHA-256](https://github.com/AlexanderNarbaev/opencode_initializer/releases/download/v17.1.0/aipdlc-w10-linux-amd64.zip.sha256) · После распаковки откройте `README.ru.md`.

| Моя задача | С чего начать | Что оценивать |
|---|---|---|
| Опробовать процесс | [Автономный пример](docs/guides/aipdlc-usage.ru.md) | Что получает проверяющий |
| Сравнить помощников | [Затраты и качество](docs/guides/ai-evaluation.ru.md) · [Польза для команды](docs/guides/outcomes.ru.md) | Переделки и стоимость принятого результата |
| Работать вместе | [Реестр PostgreSQL](docs/guides/aipdlc-team.ru.md) · [Интеграции](docs/guides/integrations.ru.md) | Кто публикует изменения и как разрешаются конфликты |
| Проверить восстановление | [Изолированный выпуск](docs/guides/aipdlc-release.ru.md) | Какая сборка работает и как её откатить |
| Выбрать инструменты | [Альтернативы и сочетания](docs/comparison.ru.md) | Какие средства уже решают задачу |

## Как подготовить рабочее место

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
bash dev.sh aipdlc readiness --profile pilot --require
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

[Архитектура AIPDLC](docs/architecture/aipdlc.ru.md) · [Приёмка W9](docs/requirements/aipdlc-w9.ru.md) · [Проверка W10](docs/requirements/aipdlc-w10.ru.md) · [История решений](docs/guides/project-origins.ru.md) · [Автономная установка](docs/guides/airgap-offline.ru.md) · [Документация](https://alexandernarbaev.github.io/opencode_initializer/ru/)

## Режимы

| Режим | Флаг | Описание |
|--------|------|-----------|
| Full | `--full` (по умолч.) | Установка выбранных инструментов и сервисов |
| Reinit | `--reinit` | Переустановка инструментов, данные сохраняются |
| New Project | `--new <dir>` | Только инициализация нового проекта |
| CI/CD | `--ci` | OpenCode CLI, основные серверы MCP и плагины из реестра. Без загрузки моделей и дополнительных инструментов рабочей станции. |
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

## Повседневная работа

Параметры перечислены в [справочнике CLI](docs/reference/index.ru.md), работа с сервисами описана в [руководстве пользователя](docs/user-guide/index.ru.md), восстановление — в [инструкции эксплуатации](docs/runbook/operations-runbook.md). Основные системы — Linux и WSL2. Поддержка macOS ограничена. Для песочницы на Windows нужна среда Linux.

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
