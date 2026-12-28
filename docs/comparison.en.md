# Where AIPDLC fits

Start with a problem your team can reproduce. If the bottleneck is setting up a workstation, try the installer on its own. If it is deciding whether a change is safe to release, follow one requirement through verification, approval, deployment and rollback. Keep existing tools when they already answer the question.

Sources reviewed on 2026-12-28. The sources describe products, protocols and methods with overlapping roles. The last column proposes a joint trial. A listing does not imply a working connector or a measured ranking. The inventory is open-ended.

| Need | Official sources | Overlap | Trial |
|---|---|---|---|
| Developer environments | [Devbox](https://www.jetify.com/docs/devbox), [Nix](https://nixos.org/), [devenv](https://devenv.sh/), [mise](https://mise.jdx.dev/), [chezmoi](https://www.chezmoi.io/), [Bazel](https://bazel.build/) | Reproduce tools, configuration or builds. | Keep the project lockfile. Compare a clean build with a resumed install. |
| Remote workspaces | [Dev Containers](https://containers.dev/), [DevPod](https://devpod.sh/docs/what-is-devpod), [Coder](https://coder.com/docs), [Codespaces](https://docs.github.com/en/codespaces/about-codespaces/what-are-codespaces) | Provision a development environment. | Run the same task in the existing workspace. Confirm namespace support first. |
| Local coding agents | [OpenCode](https://opencode.ai/docs/), [DeepSeek Harness](https://github.com/deepseek-ai/DeepSeek-Harness), [Claude Code](https://code.claude.com/docs/en/overview), [Codex](https://github.com/openai/codex), [Gemini CLI](https://geminicli.com/docs/), [Aider](https://aider.chat/docs/), [Goose](https://github.com/aaif-goose/goose) | Take a code task through a CLI or extensible runtime. | Test one harness at a time. Preserve checks, prompt and cost limits. |
| Editor assistants | [Cursor](https://github.com/cursor/cursor), [Zed](https://zed.dev/docs/ai/overview), [Continue](https://docs.continue.dev/), [Cline](https://github.com/cline/cline), [Roo Code](https://github.com/RooCodeInc/Roo-Code), [Tabby](https://github.com/TabbyML/tabby), [Amazon Q Developer](https://docs.aws.amazon.com/amazonq/latest/qdeveloper-ug/what-is.html), [Cascade (legacy)](https://docs.devin.ai/desktop/cascade) | Help edit or inspect code. Check the supported client and lifecycle before adoption. | Let developers review the diff in their IDE. Measure rework and escaped defects. |
| Issue to change | [GitHub Copilot](https://docs.github.com/en/copilot/concepts/copilot-surfaces/copilot-on-github), [GitLab Duo](https://docs.gitlab.com/user/duo_agent_platform/), [OpenHands](https://docs.openhands.dev/overview/introduction), [Devin](https://docs.devin.ai/get-started/devin-intro), [SWE agent](https://github.com/SWE-agent/SWE-agent), [Kilo](https://github.com/Kilo-Org/kilocode) | Overlap with delegation, code changes or review. | Compare issue intake, approval boundaries and traceability to a deployed version. |
| Specifications | [Kiro](https://kiro.dev/docs/specs/), [Spec Kit](https://github.com/github/spec-kit), [OpenSpec](https://github.com/Fission-AI/OpenSpec), [AGENTS.md](https://agents.md/) | Structure requirements or instructions. | Turn a requirement into an executable criterion and test a failing example. |
| Agent infrastructure | [AutoGen](https://github.com/microsoft/autogen), [LangGraph](https://github.com/langchain-ai/langgraph), [CrewAI](https://github.com/crewAIInc/crewAI), [MCP](https://modelcontextprotocol.io/docs/2026-07-28/getting-started/intro) | Compose agent workflows or expose tools. | Exercise a read-only adapter. Reject unsupported capabilities. |
| Platform and work intake | [Backstage](https://backstage.io/docs/overview/what-is-backstage/), [Port](https://docs.port.io/), [Jira](https://www.atlassian.com/software/jira), [Linear](https://linear.app/docs) | Catalog software or organize team work. | Keep the upstream ID. Import proposals twice and check for duplicates. |
| Delivery and quality | [Jenkins](https://www.jenkins.io/doc/), [Argo CD](https://argo-cd.readthedocs.io/en/stable/), [SonarQube](https://docs.sonarsource.com/sonarqube-server), [Codacy](https://docs.codacy.com/), [Snyk](https://docs.snyk.io/), [Renovate](https://docs.renovatebot.com/), [OpenRewrite](https://docs.openrewrite.org/) | Build, deploy, inspect or update software. | Reuse existing checks and release identifiers. Inject a failure before trusting the verdict. |
| Observation and outcomes | [OpenTelemetry](https://opentelemetry.io/docs/), [DORA](https://dora.dev/guides/dora-metrics/), [Harness SEI](https://developer.harness.io/engineering-insights-classic) | Define telemetry or measure delivery performance. | Join incidents with releases. Review lead time together with cost and stability. |

## Pending source review

- [GigaCode Desktop](https://gitverse.ru/features/gigacode/) (HTTPS timeout)
- [JetBrains Junie](https://junie.jetbrains.com/docs/junie-cli-jetbrains-ide-integration.html) (HTTPS timeout)
- [Qoder](https://docs.qoder.com/qoder/overview) (HTTPS timeout)
- [Sourcecraft Code Assistant](https://sourcecraft.dev/portal/code-assistant/) (HTTPS timeout)

The weekly report flags changes to page titles, descriptions and headings, new candidate repositories and unavailable pages. A maintainer reviews the source, records the proposed experiment and regenerates both pages. Use the following commands from the repository root. Only the last command accesses the network.

```bash
python3 scripts/landscape.py --render
python3 scripts/landscape.py --check
python3 scripts/landscape.py --observe
```
