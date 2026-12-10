# OpenCode Initializer v16.1.0

[![GitHub stars](https://img.shields.io/github/stars/AlexanderNarbaev/opencode_initializer?style=social)](https://github.com/AlexanderNarbaev/opencode_initializer)
[![License](https://img.shields.io/github/license/AlexanderNarbaev/opencode_initializer)](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/LICENSE)
[![ShellCheck](https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/shellcheck.yml/badge.svg)](https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/shellcheck.yml)
[![Docs](https://github.com/AlexanderNarbaev/opencode_initializer/actions/workflows/docs.yml/badge.svg)](https://alexandernarbaev.github.io/opencode_initializer/)

**Универсальный Dev Machine Bootstrap** — одна команда для настройки полного AI-усиленного окружения разработчика.

[Установить](#_2){ .md-button .md-button--primary }
[GitHub :fontawesome-brands-github:](https://github.com/AlexanderNarbaev/opencode_initializer){ .md-button }

---

## :fontawesome-solid-chart-simple: Быстрая статистика

| Метрика | Значение |
|---------|----------|
| Модулей | см. `dev list` |
| Новое в v3.2 | Lynis CIS-сканер + auditd kernel-правила + AI Gateway proxy + pre-commit hook |
| Оркестратор | `setup.sh` |
| Режимов CLI | full, health, interactive, ci, airgap и другие |
| Языков |
| MCP-серверов | см. `dev list` |
| LSP-серверов | см. `dev list` |
| Плагинов OpenCode | см. `dev list` |
| AI-провайдеров | облачные и локальные, см. `src/data/providers.json` |
| Model Router | профили (coding, reasoning, fast, agentic, budget, vision, isolated, ru_cn, testing) |
| Инфраструктура | PostgreSQL, Qdrant, Redis, Prometheus, Grafana, Node Exporter, MemoryLayer |
| Web GUI | панель управления (порт 4200) |
| Тестов | unit + integration + e2e, запуск `bash tests/run_tests.sh` |
| Пакетных менеджеров | apt, dnf, pacman, apk, zypper, brew |
| Архитектур | amd64, arm64 |

## :fontawesome-solid-bolt: Что это?

Один скрипт, который превращает свежую машину на Linux/WSL2 в готовое к работе окружение:

- :fontawesome-solid-code: **Языки программирования** — Java 25, Node.js 24, Python 3.14, Go 1.26, Rust (stable), .NET 10
- :fontawesome-solid-robot: **MCP-серверы** — sequential-thinking, memory, context7, chrome-devtools, git, time, grep, codegraph, qdrant, postgres (часть зарегистрирована, но отключена)
- :fontawesome-solid-puzzle-piece: **Плагины OpenCode** — @tarquinen/opencode-dcp, opencode-token-tracker, opencode-auto-fallback, opencode-supermemory, opencode-swarm, opencode-goal-plugin, opencode-orchestrator
- :fontawesome-solid-gears: **LSP-серверы** — typescript, pyright, gopls, bash, yaml, json, css, html, dockerfile, markdown (все ставит `install-agentic-stack.sh`)
- :fontawesome-solid-box: **Infrastructure as Code** — PostgreSQL, Qdrant, Redis, Prometheus, Grafana, Node Exporter, MemoryLayer через Docker Compose
- :fontawesome-solid-display: **Cockpit TUI** — терминальный UI для управления сервером
- :fontawesome-solid-shield-halved: **Isolated Circuit Mode** — air-gapped LLM с локальными бэкендами
- :fontawesome-solid-cloud: **AI-провайдеры** — DeepSeek, z.ai GLM-5.2, OpenRouter, OpenAI, Anthropic, Google, xAI, MiniMax M3, Moonshot Kimi, Alibaba Qwen3 и другие
- :fontawesome-solid-microchip: **GPU/LLM** — Ollama, vLLM, SGLang, Open WebUI, WasmEdge (автоопределение GPU)
- :fontawesome-solid-terminal: **ZSH** — Oh My Zsh + Powerlevel10k со стандартным набором плагинов
- :fontawesome-solid-globe: **Chrome** — Google Chrome + ChromeDriver (оптимизирован для WSL2)
- :fontawesome-solid-clock-rotate-left: **Автообновление** — systemd weekly timer + topgrade

## :fontawesome-solid-star: Новое в v15.0.0

| Возможность | Описание |
|-------------|----------|
| Окружения Daytona | `61-daytona.sh` + `daytona-env`: актуальный CLI платформы, декларативный реестр окружений, настройка командами И конфиг-файлами |
| Аудит skills | `dev skills`: дрейф установленных и зарегистрированных, поиск устаревших/избыточных, свидетельства использования из свежих логов |
| Контекстный бюджет | `dev context`: лимиты контекста моделей из routing.json, использование против максимума модели сессии, WARN 77% / ACT 90% |
| IA документации | Гейт i18n-паритета в CI, ноль сирот в навигации, разделы Operations и Working Documents |

## :fontawesome-solid-star: Новое в v3.0.0

| Возможность | Описание |
|-------------|----------|
| SDD-native AI Harness | Полный SDD-цикл: constitution → specify → clarify → plan → tasks → implement → verify |
| Model Governance | `model-policy.json` — allowlist/blocklist провайдеров и моделей, 3 режима, аудит |
| PII Sanitizer | детекторы email, phone, INN, SNILS, паспорт, карта, IP и API key — pre-LLM gate |
| Audit Trail | типы WAL-событий, SHA-256 hash-chain, ротация → gzip+Qdrant |
| Air-Gap Completeness | `--airgap` режим, `dev bundle create\|list\|verify`, SHA-256 манифест |
| Supply-Chain Hardening | `curl\|sh` заменены на download→verify SHA256 |
| Deployment Profiles | personal, corporate, airgapped, hybrid — enforced правила на каждый |
| 7 новых модулей | 41-constitution, 42-hooks, 43-governance, 44-audit, 45-pii-guard, 46-offline-bundle, pii-guard.py |

## :fontawesome-solid-star: Новое в v2.0.0

| Возможность | Описание |
|-------------|----------|
| Infrastructure as Code | PostgreSQL + Qdrant + Redis + Prometheus + Grafana + Node Exporter + MemoryLayer через Docker Compose |
| Cockpit TUI | вкладочный терминальный UI — Services, Plugins, GPU/Models, Sessions, Tasks, Logs, Infra, Grafana |
| Isolated Circuit Mode | Air-gapped LLM с Ollama, vLLM, SGLang |
| Model Routing Intelligence | профили: coding, reasoning, fast, agentic, budget, vision, isolated, ru_cn, testing |
| Web GUI | интерфейс управления: провайдеры, модели, MCP/LSP, инфраструктура, backup, логи |
| z.ai GLM-5.2 | Основной провайдер для RU/CN рынков, OpenAI-совместимый, free tier |
| OpenRouter | Агрегатор доступа к 100+ моделям через один API-ключ |
| Alibaba Qwen3.7 | Нативный SDK, последняя модель Qwen |
| DeepInfra | Быстрый инференс, конкурентные цены |
| MemoryLayer | AI-память с Ollama embed proxy (mxbai-embed-large) |
| Observability | Prometheus + Grafana с авто-провиженингом дашбордов |
| Corporate Proxy | Поддержка HTTP_PROXY, HTTPS_PROXY, CURL_CA_BUNDLE |
| Config Backup | `dev backup create\|list\|restore` для disaster recovery |
| Model Download | `dev models install <model>` для локальных Ollama моделей |
| Каталог провайдеров | Облачные и локальные, источник правды — `src/data/providers.json` |
| Модули | Пронумерованные shell-модули в `src/lib/`, живой состав печатает `dev list` |

## :fontawesome-solid-download: Быстрая установка

```bash
curl -fsSL https://raw.githubusercontent.com/AlexanderNarbaev/opencode_initializer/main/setup.sh | bash
```

Или клонировать и запустить:

```bash
git clone https://github.com/AlexanderNarbaev/opencode_initializer.git ~/opencode_initializer
cd ~/opencode_initializer && bash setup.sh
```

!!! tip "Просмотрите перед запуском"
    Всегда проверяйте скрипты перед выполнением. Весь код открыт и документирован.

### С API-ключами

```bash
bash setup.sh --full \
  --deepseek-key "sk-..." \
  --zai-key "..." \
  --openrouter-key "sk-or-..." \
  --github-token "ghp_..." \
  --gitlab-token "glpat-..." \
  --google-maps-key "..."
```

### Режим Isolated Circuit (Air-Gapped)

```bash
bash setup.sh --full --isolated    # Только локальные LLM-бэкенды
dev isolated on                     # Включить после установки
dev isolated status                 # Проверить текущее состояние
```

## :fontawesome-solid-list-check: Что устанавливается

| Категория | Инструменты |
|-----------|-------------|
| **Языки** | Java 25, Node.js 24, Python 3.14 + uv, Go 1.26, Rust (stable), .NET 10 |
| **Оболочка** | Zsh 5.8+, Oh My Zsh, Powerlevel10k, набор плагинов |
| **Браузер** | Google Chrome, ChromeDriver (оптимизирован для WSL2) |
| **Контейнеры** | Docker Engine |
| **Инфраструктура** | PostgreSQL, Qdrant, Redis, Prometheus, Grafana, Node Exporter, MemoryLayer |
| **AI/ML** | Ollama, vLLM, SGLang, Open WebUI, ChromaDB, WasmEdge, ONNX |
| **Веб-поиск** | SearXNG self-hosted поиск + sanitizer proxy |
| **MCP-серверы** | набор MCP-серверов для AI-ассистированной разработки |
| **LSP-серверы** | набор языковых серверов |
| **Плагины** | плагины продуктивности OpenCode |
| **Безопасность** | Trivy, Qodana |
| **Утилиты** | bat, btm, fd, ripgrep, sd, typos, topgrade, just, mise |
| **Dotfiles** | chezmoi для командного шеринга конфигов |
| **Dev-окружения** | Devbox — изолированные Nix-окружения |
| **Cockpit** | вкладочный TUI для управления сервером |
| **Agent Harness** | DeepSeek Harness (dsh) — плагинный agent-харнесс |
| **Песочницы агентов** | Sandcastle — изолированные AI-агенты (Docker/Podman/Vercel) |
| **Десктоп-приложение** | OpenCode Desktop — нативный GUI (.deb/.rpm/AppImage) |

## :fontawesome-solid-globe: Поддерживаемые платформы

| ОС | Статус | Пакетный менеджер |
|----|--------|-------------------|
| Ubuntu 22.04/24.04 | :fontawesome-solid-check: Полностью | apt |
| Debian 12 | :fontawesome-solid-check: Полностью | apt |
| Fedora 40+ | :fontawesome-solid-check: Полностью | dnf |
| Arch Linux | :fontawesome-solid-check: Полностью | pacman |
| Alpine Linux | :fontawesome-solid-check: Полностью | apk |
| openSUSE | :fontawesome-solid-check: Полностью | zypper |
| macOS | :fontawesome-solid-check: Полностью | brew |
| WSL2 | :fontawesome-solid-check: Оптимизирован (DNS fix, лимиты памяти) | apt |

## :fontawesome-solid-sliders: Режимы

| Режим | Флаг | Применение |
|-------|------|-----------|
| Полный | `--full` | Полная установка (по умолчанию) |
| Переустановка | `--reinit` | Переустановить инструменты, сохранить данные |
| Новый проект | `--new <dir>` | Только инициализация проекта |
| CI/CD | `--ci` | Headless установка для пайплайнов |
| Диагностика | `--health` | Полная диагностика (128+ проверок) |
| Обновление | `--update` | Обновить установленные инструменты |
| Апгрейд | `--upgrade` | Полная цепочка обновления системы |
| Интерактивный | `--interactive` | Выбор компонентов по одному |
| Fix Config | `--fix-config` | Пересоздать opencode.json |
| Fix ZSH | `--fix-zshrc` | Восстановить конфигурацию оболочки |
| Dry Run | `--dry-run` | Предпросмотр без изменений |

## :fontawesome-solid-book: Документация

- [Начало работы](getting-started/index.md) — установка для начинающих
- [Руководство](user-guide/index.md) — повседневное использование
- [Продвинутое](advanced/index.md) — кастомизация, WSL2, GPU
- [Архитектура](architecture/index.md) — C4-диаграммы, модули
- [Справочник](reference/index.md) — CLI, opencode.json, MCP/LSP каталог
- [Участие](contributing/index.md) — как помочь
- [FAQ](faq/index.md) — частые вопросы
- [Командная установка](guides/team-setup.md) — гайд для онбординга команд

## :fontawesome-solid-heart: Сообщество

- :fontawesome-brands-github: [GitHub](https://github.com/AlexanderNarbaev/opencode_initializer)
- :fontawesome-brands-git: [Зеркало на GitVerse](https://gitverse.ru/AlexandrNarbaev/opencode_initializer)
- :fontawesome-solid-bug: [Сообщить об ошибке](https://github.com/AlexanderNarbaev/opencode_initializer/issues/new?template=bug_report.md)
- :fontawesome-solid-lightbulb: [Предложить фичу](https://github.com/AlexanderNarbaev/opencode_initializer/issues/new?template=feature_request.md)
- :fontawesome-solid-book: [Руководство контрибьютора](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/CONTRIBUTING.md)

## :fontawesome-solid-scale-balanced: Лицензия

MIT — см. [LICENSE](https://github.com/AlexanderNarbaev/opencode_initializer/blob/main/LICENSE).
