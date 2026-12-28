# Где полезен AIPDLC

Начните с проблемы, которую команда может воспроизвести. Если время уходит на настройку рабочего места, попробуйте отдельно установщик. Если трудно решить, можно ли выпускать изменение, проследите одно требование от проверки и согласования до развёртывания и отката. Сохраните действующие инструменты там, где они уже решают задачу.

Источники проверены 2026-12-28. В таблице собраны продукты, протоколы и методы со смежными функциями. Последний столбец предлагает совместное испытание. Наличие строки не подтверждает готовый адаптер или место в рейтинге. Каталог можно дополнять.

| Задача | Официальные источники | Пересечение | Что проверить |
|---|---|---|---|
| Среды разработки | [Devbox](https://www.jetify.com/docs/devbox), [Nix](https://nixos.org/), [devenv](https://devenv.sh/), [mise](https://mise.jdx.dev/), [chezmoi](https://www.chezmoi.io/), [Bazel](https://bazel.build/) | Воспроизводят набор инструментов, настройки или сборку. | Сохранить проектный файл версий. Сравнить чистую сборку с продолжением установки. |
| Удалённые рабочие места | [Dev Containers](https://containers.dev/), [DevPod](https://devpod.sh/docs/what-is-devpod), [Coder](https://coder.com/docs), [Codespaces](https://docs.github.com/en/codespaces/about-codespaces/what-are-codespaces) | Предоставляют окружение разработчику. | Запустить ту же задачу на имеющемся рабочем месте. Сначала проверить поддержку пространств имён. |
| Агенты разработки | [OpenCode](https://opencode.ai/docs/), [DeepSeek Harness](https://github.com/deepseek-ai/DeepSeek-Harness), [Claude Code](https://code.claude.com/docs/en/overview), [Codex](https://github.com/openai/codex), [Gemini CLI](https://geminicli.com/docs/), [Aider](https://aider.chat/docs/), [Goose](https://github.com/aaif-goose/goose) | Получают задачу через терминал или расширяемую среду. | Сравнить по одному исполнителю за раз. Зафиксировать проверки, запрос и лимиты. |
| Помощники в редакторе | [Cursor](https://github.com/cursor/cursor), [Zed](https://zed.dev/docs/ai/overview), [Continue](https://docs.continue.dev/), [Cline](https://github.com/cline/cline), [Roo Code](https://github.com/RooCodeInc/Roo-Code), [Tabby](https://github.com/TabbyML/tabby), [Amazon Q Developer](https://docs.aws.amazon.com/amazonq/latest/qdeveloper-ug/what-is.html), [Cascade (legacy)](https://docs.devin.ai/desktop/cascade) | Помогают читать и менять код. До внедрения проверить клиент и статус поддержки. | Оставить просмотр изменений в привычной IDE. Считать переделки и пропущенные дефекты. |
| От задачи к изменению | [GitHub Copilot](https://docs.github.com/en/copilot/concepts/copilot-surfaces/copilot-on-github), [GitLab Duo](https://docs.gitlab.com/user/duo_agent_platform/), [OpenHands](https://docs.openhands.dev/overview/introduction), [Devin](https://docs.devin.ai/get-started/devin-intro), [SWE agent](https://github.com/SWE-agent/SWE-agent), [Kilo](https://github.com/Kilo-Org/kilocode) | Пересекаются с делегированием, подготовкой или проверкой изменений. | Сопоставить импорт задачи, границы согласования и прослеживаемость до запущенной версии. |
| Спецификации | [Kiro](https://kiro.dev/docs/specs/), [Spec Kit](https://github.com/github/spec-kit), [OpenSpec](https://github.com/Fission-AI/OpenSpec), [AGENTS.md](https://agents.md/) | Структурируют требования или инструкции. | Связать требование с исполняемой проверкой и воспроизвести отрицательный пример. |
| Инфраструктура агентов | [AutoGen](https://github.com/microsoft/autogen), [LangGraph](https://github.com/langchain-ai/langgraph), [CrewAI](https://github.com/crewAIInc/crewAI), [MCP](https://modelcontextprotocol.io/docs/2026-07-28/getting-started/intro) | Организуют взаимодействие агентов или предоставляют инструменты. | Проверить адаптер чтения и отказ при неподдерживаемой операции. |
| Платформа и учёт работы | [Backstage](https://backstage.io/docs/overview/what-is-backstage/), [Port](https://docs.port.io/), [Jira](https://www.atlassian.com/software/jira), [Linear](https://linear.app/docs) | Ведут каталог ПО или организуют работу команды. | Сохранить исходный идентификатор. Дважды импортировать предложения и проверить дубликаты. |
| Поставка и качество | [Jenkins](https://www.jenkins.io/doc/), [Argo CD](https://argo-cd.readthedocs.io/en/stable/), [SonarQube](https://docs.sonarsource.com/sonarqube-server), [Codacy](https://docs.codacy.com/), [Snyk](https://docs.snyk.io/), [Renovate](https://docs.renovatebot.com/), [OpenRewrite](https://docs.openrewrite.org/) | Собирают, развёртывают, анализируют или обновляют ПО. | Использовать существующие проверки и идентификаторы выпусков. Испытать отказ до принятия результата. |
| Наблюдение и результаты | [OpenTelemetry](https://opentelemetry.io/docs/), [DORA](https://dora.dev/guides/dora-metrics/), [Harness SEI](https://developer.harness.io/engineering-insights-classic) | Определяют телеметрию или измеряют результаты поставки. | Связать инциденты с выпусками. Сравнить срок поставки, расходы и стабильность. |

## Ожидают проверки источника

- [GigaCode Desktop](https://gitverse.ru/features/gigacode/) (HTTPS timeout)
- [JetBrains Junie](https://junie.jetbrains.com/docs/junie-cli-jetbrains-ide-integration.html) (HTTPS timeout)
- [Qoder](https://docs.qoder.com/qoder/overview) (HTTPS timeout)
- [Sourcecraft Code Assistant](https://sourcecraft.dev/portal/code-assistant/) (HTTPS timeout)

Еженедельный отчёт отмечает изменения названий страниц, описаний и заголовков, новые репозитории и недоступные страницы. Сопровождающий проверяет источник, описывает эксперимент и обновляет обе страницы. Запускайте команды из корня репозитория. Сеть использует только последняя команда.

```bash
python3 scripts/landscape.py --render
python3 scripts/landscape.py --check
python3 scripts/landscape.py --observe
```
