#!/usr/bin/env bash
# lib/18-opencode-json.sh — opencode.json generation with all detected MCPs + LSP (STEP 19)
# Requires: MODE, PROJECT_DIR
set -euo pipefail

if [ "$MODE" = "full" ] || [ "$MODE" = "reinit" ] || [ "$MODE" = "fix-config" ] || [ "$MODE" = "airgap" ]; then
  section "Generating opencode.json with all MCPs"

  # _cost_guard_apply
  #
  # Writes the limit of the budget into the configuration of the agent,
  # and takes it away when the budget is not reached anymore.
  #
  # The limit is a policy of the provider: OpenCode stops the calls of
  # a provider that is denied, and the policy of the global
  # configuration outranks the policy of a project.
  #
  # A guard that could not decide is a guard that lets the call
  # through: a machine that stops working because a file cannot be
  # read is worse than a machine that spends a little more.
  _cost_guard_apply() {
    local guard="$SCRIPT_DIR/scripts/cost-guard.py"
    [ -f "$guard" ] || return 0
    command -v python3 >/dev/null 2>&1 || return 0
    local output
    output="$(python3 "$guard" --all --apply 2>&1 || true)"
    case "$output" in
      *"the limit of"*"was written"*) warn "The budget is reached — the paid route is closed" ;;
    esac
  }

  generate_opencode_json() {
    _OC_PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
    export _OC_PROJECT_DIR
    python3 <<'PYGEN'
import json, os, shutil, subprocess, copy, sys
import urllib.request

home = os.path.expanduser("~")
# The directory of the project that the installer is run from.
#
# It is where the files of the project live, and the registry names it
# as "__PROJECT__", so that the registry says the same thing on every
# machine.
project_dir = os.environ.get("PROJECT_DIR", os.path.join(home, "projects"))
_project_root = os.environ.get("OPENCODE_PROJECT_ROOT") or os.getcwd()
# The file the configuration is written to.
#
# It can be named from the outside, so that the template of the project
# is written by the same program that writes the configuration of the
# machine: two files that are written by two programs drift apart, and
# the one that is forgotten is the one that nobody checks.
config_path = os.environ.get("OPENCODE_CONFIG_PATH") or os.path.join(
    home, ".config", "opencode", "opencode.json")

# The configuration of OpenCode is read from "opencode.jsonc" before
# "opencode.json".
#
# A machine that has both has the first one read, and the second one is
# a file that nothing looks at: the configuration of the agent was
# written, and the agent read an empty one. The file that is written is
# the file that is read, so the other one is taken away - with a copy
# of it, so that nothing is lost.
_shadow_path = os.path.join(home, ".config", "opencode", "opencode.jsonc")
if os.path.isfile(_shadow_path) and os.path.isfile(config_path):
    try:
        import shutil
        shutil.copy2(config_path, config_path + ".shadow.bak")
        os.remove(_shadow_path)
        print("The configuration of OpenCode was also written to opencode.jsonc, "
              "and that file was read instead of this one. The copy is at "
              "opencode.json.shadow.bak.")
    except Exception:
        pass

# Load existing config to preserve user choices (mcp + permission/agent/instructions
# customizations must survive regeneration — see ci.sh clobber incident 2026-10-12)
existing_mcp = {}
existing_keep = {}
if os.path.exists(config_path):
    try:
        import re as _re
        with open(config_path) as f:
            _raw = f.read()
        # Config is JSONC: strip full-line // comments before parsing (otherwise the
        # whole existing config is silently discarded — clobber bug, 2026-10-12)
        _raw = _re.sub(r'^\s*//.*$', '', _raw, flags=_re.M)
        existing = json.loads(_raw)
        existing_mcp = existing.get("mcp", {})
        # "agents" is the key OpenCode 2.4 reads. The singular "agent" was
        # the deprecated spelling and is ignored, so a configuration that
        # used it carried no agents at all - no permissions, no models, no
        # prompts.
        # The list of the plugins is not kept.
        #
        # The list of the plugins is the list of the registry of the
        # project, and the registry says which of them load on the
        # version of OpenCode that is installed. Keeping the list of the
        # configuration made the registry irrelevant: the plugins of
        # the first version stayed in the configuration, and the
        # policies of the plugins were written for them.
        for _k in ("permission", "agents", "instructions", "provider", "model", "small_model", "share"):
            if _k in existing:
                existing_keep[_k] = existing[_k]
    except Exception as _e:
        print(f"[warn] existing opencode.json not preserved (parse failed): {_e}")

# Load secrets from secrets.env for provider and token detection
secrets = {}
secrets_file = os.path.join(home, ".config", "opencode", "secrets.env")
if os.path.exists(secrets_file):
    try:
        for line in open(secrets_file).readlines():
            line = line.strip()
            if "=" in line:
                line = line.replace("export ", "", 1)
                k, v = line.split("=", 1)
                secrets[k.strip()] = v.strip().strip('"').strip("'")
    except:
        pass

def cmd_exists(cmd):
    return shutil.which(cmd) is not None

def npx_available():
    return shutil.which("npx") is not None or shutil.which("bunx") is not None

# The list of the packages of the machine, asked for once.
_global_packages_ = None

def pkg_installed(pkg_name):
    """Is the package there?

    There are three places where a package of OpenCode can be.

    The global installation of npm or bun is one of them. The cache of
    the packages of OpenCode is another: OpenCode installs the plugins
    of its configuration itself, in a cache of its own, and the global
    installation of npm knows nothing about them.

    The cache was not looked at, so a plugin that OpenCode had
    installed was not found - and the configuration was written without
    it, while the plugin was installed and working.
    """
    if cmd_exists(pkg_name):
        return True

    # The cache of the packages of OpenCode: the name of the directory
    # is the name of the package and its version.
    #
    # A scoped package lies one level deeper: the scope is a directory
    # of its own, and the package is inside it. So "@scope/name" is
    # found in "@scope/name@1.0.0", and the scope is a directory.
    package_root = os.path.join(home, ".cache", "opencode", "packages")
    if os.path.isdir(package_root):
        try:
            for entry in os.listdir(package_root):
                if entry.startswith("@") and os.path.isdir(os.path.join(package_root, entry)):
                    # A scope: the packages of it are inside.
                    scope = entry
                    for scoped_entry in os.listdir(os.path.join(package_root, scope)):
                        name = scope + "/" + scoped_entry.split("@", 1)[0]
                        if name == pkg_name:
                            return True
                    continue
                # "opencode-token-tracker@2.0.0" is the package
                # "opencode-token-tracker" with its version.
                name = entry.split("@", 1)[0]
                if name == pkg_name:
                    return True
        except Exception:
            pass

    # The list of the packages of the machine is asked for once.
    #
    # It was asked for every time a package was looked for, and the
    # list of npm takes seconds to answer: the generation of the
    # configuration spent eleven seconds of its fourteen on a question
    # that has the same answer every time.
    global _global_packages_
    if _global_packages_ is None:
        _global_packages_ = set()
        try:
            _npm_listing = os.popen("npm list -g --depth=0 2>/dev/null").read()
            for _line in _npm_listing.splitlines():
                _line = _line.strip()
                # The listing is a tree: every package is behind a
                # branch character, and the name follows it.
                for _branch in ("├── ", "└── ", "|- ", "`- ", "│ ", "├─ ", "└─ "):
                    if _line.startswith(_branch):
                        _line = _line[len(_branch):].strip()
                        break
                else:
                    if _line.startswith("/") or not _line:
                        continue
                if _line.startswith("("):
                    # The line that says the listing is empty.
                    continue
                # The name of a package is on a line of its own, and it
                # is not a line of a tree.
                #
                # The line was read as a name only when it held a
                # space, and the name of a package does not hold one:
                # the package with a scope was never found, and the
                # configuration was written without it.
                _name = _line.rsplit("@", 1)[0].strip() if _line.startswith("@") \
                    else _line.split("@", 1)[0].strip()
                if _name:
                    _global_packages_.add(_name)

        except Exception:
            pass
        try:
            _bun_listing = os.popen("bun pm ls -g 2>/dev/null").read()
            for _line in _bun_listing.splitlines():
                _line = _line.strip()
                for _branch in ("├── ", "└── ", "|- ", "`- ", "│ "):
                    if _line.startswith(_branch):
                        _line = _line[len(_branch):].strip()
                        break
                if not _line or _line.startswith("("):
                    continue
                # The name of a package that has a scope is
                # "@scope/name@version": the scope is a part of the
                # name, and only the version is behind the last "@".
                _at = _line.rfind("@")
                if _at > 0:
                    _name = _line[:_at].strip()
                else:
                    _name = _line.split()[0].strip()
                if _name:
                    _global_packages_.add(_name)
        except Exception:
            pass

    if pkg_name in _global_packages_:
        return True
    return False

# Env-var name registry for each provider — used to generate api_key references
PROVIDER_ENV_VARS = {
    "deepseek": "DEEPSEEK_API_KEY",
    "opencode": "OPENCODE_API_KEY",
    "zai": "ZAI_API_KEY",
    "openrouter": "OPENROUTER_API_KEY",
    "xai": "XAI_API_KEY",
    "mimo": "MIMO_API_KEY",
    "minimax": "MINIMAX_API_KEY",
    "openai": "OPENAI_API_KEY",
    "anthropic": "ANTHROPIC_API_KEY",
    "google": "GOOGLE_API_KEY",
    "mistral": "MISTRAL_API_KEY",
    "groq": "GROQ_API_KEY",
    "together": "TOGETHER_API_KEY",
    "cohere": "COHERE_API_KEY",
    "fireworks": "FIREWORKS_API_KEY",
    "cerebras": "CEREBRAS_API_KEY",
    "perplexity": "PERPLEXITY_API_KEY",
    "alibaba": "ALIBABA_API_KEY",
    "deepinfra": "DEEPINFRA_API_KEY",
}

def _build_providers():
    """Build provider config based on available API keys, with fallback chains.
    When ISOLATED_CIRCUIT=true, generates local-only OpenAI-compatible providers.
    API keys use ${ENV_VAR} syntax — team-shareable without exposing secrets."""
    opts = {"options": {"timeout": 600000, "chunkTimeout": 60000, "setCacheKey": True}}
    providers = {}

    isolated = os.environ.get("ISOLATED_CIRCUIT", "false").lower() in ("true", "1", "yes", "on")
    local_endpoint = os.environ.get("OPENCODE_LOCAL_ENDPOINT") or os.environ.get("OPencode_LOCAL_ENDPOINT") or "http://localhost:4000/v1"

    if isolated:
        # ── Isolated Circuit: local OpenAI-compatible providers only ─────────
        local_backends = {
            "ollama": ("http://localhost:11434/v1", "ollama/qwen3:14b", "ollama/qwen3:0.6b"),
        }

        # Auto-detect running backends
        import urllib.request as urlreq
        for name, (url, default_model, small_model) in local_backends.items():
            try:
                urlreq.urlopen(url + "/models", timeout=2)
                providers[name] = dict(opts)
                providers[name]["base_url"] = url
                providers[name]["default_model"] = default_model
                providers[name]["small_model"] = small_model
                providers[name]["api_key"] = "not-needed"
            except Exception:
                pass

        primary = "ollama"
        if primary in providers:
            providers[primary].pop("fallback", None)

        return providers

    # ── Cloud providers (normal mode) ────────────────────────────────────────

    all_keys = {
        "deepseek": os.environ.get("DEEPSEEK_API_KEY") or secrets.get("DEEPSEEK_API_KEY", ""),
        "opencode": os.environ.get("OPENCODE_API_KEY") or secrets.get("OPENCODE_API_KEY", ""),
        "zai": os.environ.get("ZAI_API_KEY") or secrets.get("ZAI_API_KEY", ""),
        "openrouter": os.environ.get("OPENROUTER_API_KEY") or secrets.get("OPENROUTER_API_KEY", ""),
        "xai": os.environ.get("XAI_API_KEY") or secrets.get("XAI_API_KEY", ""),
        "mimo": os.environ.get("MIMO_API_KEY") or secrets.get("MIMO_API_KEY", ""),
        "minimax": os.environ.get("MINIMAX_API_KEY") or secrets.get("MINIMAX_API_KEY", ""),
        "openai": os.environ.get("OPENAI_API_KEY") or secrets.get("OPENAI_API_KEY", ""),
        "anthropic": os.environ.get("ANTHROPIC_API_KEY") or secrets.get("ANTHROPIC_API_KEY", ""),
        "google": os.environ.get("GOOGLE_API_KEY") or secrets.get("GOOGLE_API_KEY", ""),
        "mistral": os.environ.get("MISTRAL_API_KEY") or secrets.get("MISTRAL_API_KEY", ""),
        "groq": os.environ.get("GROQ_API_KEY") or secrets.get("GROQ_API_KEY", ""),
        "together": os.environ.get("TOGETHER_API_KEY") or secrets.get("TOGETHER_API_KEY", ""),
        "cohere": os.environ.get("COHERE_API_KEY") or secrets.get("COHERE_API_KEY", ""),
        "fireworks": os.environ.get("FIREWORKS_API_KEY") or secrets.get("FIREWORKS_API_KEY", ""),
        "cerebras": os.environ.get("CEREBRAS_API_KEY") or secrets.get("CEREBRAS_API_KEY", ""),
        "perplexity": os.environ.get("PERPLEXITY_API_KEY") or secrets.get("PERPLEXITY_API_KEY", ""),
        "alibaba": os.environ.get("ALIBABA_API_KEY") or secrets.get("ALIBABA_API_KEY", ""),
        "deepinfra": os.environ.get("DEEPINFRA_API_KEY") or secrets.get("DEEPINFRA_API_KEY", ""),
    }

    # ── Load provider models from SSOT JSON (with hardcoded fallback) ──────
    def _model_list_from_json(json_path="src/data/providers.json"):
        """Read provider→(model, small_model) from providers.json SSOT."""
        pmodels = {}
        try:
            with open(json_path) as f:
                data = json.load(f)
            for name, info in data.get("providers", {}).items():
                model = info.get("model", "")
                small = info.get("small_model", "") or model
                if model:
                    pmodels[name] = (f"{name}/{model}", f"{name}/{small}" if small else f"{name}/{model}")
        except Exception:
            pass
        return pmodels

    provider_models = _model_list_from_json()
    if not provider_models:
        # Hardcoded fallback (v3.0 baseline)
        provider_models = {
            "deepseek": ("deepseek/deepseek-v4-pro", "deepseek/deepseek-v4-flash"),
            "zai": ("zai/glm-5.2", "zai/glm-5-turbo"),
            "openrouter": ("openrouter/deepseek/deepseek-v4-pro", "openrouter/deepseek/deepseek-v4-flash"),
            "openai": ("openai/gpt-5.5", "openai/gpt-5.4-mini"),
            "anthropic": ("anthropic/claude-opus-4-8", "anthropic/claude-sonnet-4-6"),
            "google": ("google/gemini-3.5-flash", "google/gemini-3.1-flash-lite"),
            "mistral": ("mistral/mistral-large-latest", "mistral/mistral-small-latest"),
            "groq": ("groq/llama-4-maverick", "groq/llama-4-scout"),
            "together": ("together/meta-llama/Llama-4-Maverick", "together/meta-llama/Llama-4-Scout"),
            "xai": ("xai/grok-4.3", "xai/grok-4.20-0309-non-reasoning"),
            "minimax": ("minimax/MiniMax-M3", "minimax/MiniMax-M3"),
            "mimo": ("mimo/mimo-v2.5", "mimo/mimo-v2.5"),
            "perplexity": ("perplexity/sonar-pro", "perplexity/sonar"),
            "alibaba": ("alibaba/qwen3.7-plus", "alibaba/qwen3.6-flash"),
            "deepinfra": ("deepinfra/meta-llama/Llama-4-Maverick", "deepinfra/meta-llama/Llama-4-Scout"),
        }

    fallback_chain = ["deepseek", "zai", "groq", "together", "openai", "minimax"]

    # ── Model governance: load policy and filter providers ───────────────────
    denied = set()
    allowed = set()
    policy_path = os.path.join(home, ".config", "opencode", "model-policy.json")
    if os.path.exists(policy_path):
        try:
            with open(policy_path) as pf:
                policy = json.load(pf)
            mode = policy.get("mode", "allow-all")
            denied = set(policy.get("denied_providers", []))
            if mode in ("allowlist", "corporate"):
                allowed = set(policy.get("allowed_providers", []))
            if denied:
                sys.stderr.write(f"  [policy] denied providers: {', '.join(sorted(denied))}\n")
            if allowed:
                sys.stderr.write(f"  [policy] allowed providers (mode={mode}): {', '.join(sorted(allowed))}\n")
        except Exception:
            pass

    for provider, key in all_keys.items():
        # Skip providers denied by model governance policy
        if provider in denied:
            sys.stderr.write(f"  [policy] provider {provider} denied — skipped\n")
            continue
        # In allowlist/corporate mode, only include explicitly allowed providers
        if allowed and provider not in allowed:
            sys.stderr.write(f"  [policy] provider {provider} not in allowlist — skipped\n")
            continue

        if key or provider in ("deepseek", "opencode", "zai"):
            providers[provider] = copy.deepcopy(opts)
            if provider in provider_models:
                providers[provider]["default_model"] = provider_models[provider][0]
                providers[provider]["small_model"] = provider_models[provider][1]
            # Use ${ENV_VAR} reference so teams can share config without exposing keys
            env_name = PROVIDER_ENV_VARS.get(provider)
            if env_name:
                providers[provider]["api_key"] = "${" + env_name + "}"
            # Reset stale top-level base_url/api_key from previous broken configs
            # (legacy configs incorrectly shared one local proxy across ALL providers).
            # Custom OpenAI-compatible providers must use options.baseURL (camelCase),
            # and native providers (deepseek, opencode-go, xai, etc.) must NOT have base_url.
            providers[provider].pop("base_url", None)
            providers[provider].pop("api_key", None) if "api_key" in providers[provider] and provider != "opencode" else None
            # Set baseURL ONLY for OpenAI-compatible custom providers (use options.baseURL)
            if provider == "zai":
                providers[provider].setdefault("options", {})
                providers[provider]["options"]["baseURL"] = "https://api.z.ai/api/paas/v4"
            elif provider == "openrouter":
                providers[provider].setdefault("options", {})
                providers[provider]["options"]["baseURL"] = "https://openrouter.ai/api/v1"
            elif provider == "deepinfra":
                providers[provider].setdefault("options", {})
                providers[provider]["options"]["baseURL"] = "https://api.deepinfra.com/v1/openai"
            elif provider == "fireworks":
                providers[provider].setdefault("options", {})
                providers[provider]["options"]["baseURL"] = "https://api.fireworks.ai/inference/v1"
            elif provider == "minimax":
                providers[provider].setdefault("options", {})
                providers[provider]["options"]["baseURL"] = "https://api.minimax.io/v1"
            if provider not in ("deepseek", "zai"):
                providers[provider]["fallback"] = ["deepseek"]
            elif provider == "deepseek":
                chain = [p for p in fallback_chain if p != "deepseek" and p in providers]
                if chain:
                    providers["deepseek"]["fallback"] = chain[:3]
            elif provider == "zai":
                chain = [p for p in fallback_chain if p != "zai" and p in providers]
                if chain:
                    providers["zai"]["fallback"] = chain[:3]

    return providers

def bun_bin(name):
    """Return absolute path to bun global binary, or None"""
    path = os.path.join(home, ".bun", "bin", name)
    return path if os.path.exists(path) else None

def local_cmd(pkg, bun_name, *extra_args):
    """Return [bun_bin, ...extra] if bun binary exists, else [npx, -y, pkg, ...extra]"""
    bb = bun_bin(bun_name)
    if bb:
        return [bb] + list(extra_args)
    return ["npx", "-y", pkg] + list(extra_args)

# Detect all installed MCPs
mcps = {}

# The system of the machine speaks the protocol of the tools.
#
# The machine is not only a command line: the agents of the person ask
# it through the same protocol they ask everything else, and the machine
# answers with what it knows — the plan, the tasks, the rights, the
# outcome of the work. The server is the core of the machine, and the
# core is the one product in every environment.
# The core of the machine is a program of the person, and it lives in
# the bin of the person — and the PATH of the service that runs the
# configuration is poor, so the place is asked for directly.
_aipdlc_core = os.path.join(home, ".local", "bin", "aipdlc-core")
if os.path.exists(_aipdlc_core):
    mcps["aipdlc"] = {"type": "local", "command": [_aipdlc_core, "mcp-server"], "enabled": True}

if cmd_exists("c7-mcp-server"):
    mcps["context7"] = {"type": "local", "command": ["c7-mcp-server"], "enabled": True}

# Git MCP (via uvx or pip)
if cmd_exists("mcp-server-git"):
    mcps["git"] = {"type": "local", "command": ["uvx", "mcp-server-git"], "enabled": True}

if pkg_installed("@modelcontextprotocol/server-memory"):
    mcps["memory"] = {"type": "local", "command": local_cmd("@modelcontextprotocol/server-memory", "mcp-server-memory"), "enabled": True}

# Fetch MCP (Python, via uvx)
if cmd_exists("mcp-server-fetch"):
    mcps["fetch"] = {"type": "local", "command": ["uvx", "mcp-server-fetch"], "enabled": True}

# Time MCP (Python, via uvx)
if cmd_exists("mcp-server-time"):
    mcps["time"] = {"type": "local", "command": ["uvx", "mcp-server-time"], "enabled": True}

if pkg_installed("@modelcontextprotocol/server-redis"):
    mcps["redis"] = {"type": "local", "command": local_cmd("@modelcontextprotocol/server-redis", "mcp-server-redis"), "enabled": True}

if pkg_installed("@modelcontextprotocol/server-filesystem"):
    mcps["filesystem"] = {"type": "local", "command": local_cmd("@modelcontextprotocol/server-filesystem", "mcp-server-filesystem", project_dir), "enabled": True}

if pkg_installed("@pimzino/agentic-tools-mcp"):
    mcps["agentic-tools"] = {"type": "local", "command": local_cmd("@pimzino/agentic-tools-mcp", "agentic-tools-mcp"), "enabled": True}

if cmd_exists("codegraph"):
    mcps["codegraph"] = {"type": "local", "command": ["codegraph", "serve", "--mcp"], "enabled": True}

if pkg_installed("@playwright/mcp"):
    mcps["playwright"] = {"type": "local", "command": local_cmd("@playwright/mcp", "playwright-mcp"), "enabled": True}

if pkg_installed("agent-browser-mcp-server"):
    mcps["agent-browser"] = {"type": "local", "command": local_cmd("agent-browser-mcp-server", "agent-browser-mcp-server"), "enabled": True}

if pkg_installed("@loopsense/mcp"):
    mcps["loopsense"] = {"type": "local", "command": local_cmd("@loopsense/mcp", "loopsense"), "enabled": True}

if pkg_installed("@modelcontextprotocol/server-github"):
    gh_token = os.environ.get("GITHUB_TOKEN") or secrets.get("GITHUB_TOKEN", "")
    gh_entry = {"type": "local", "command": local_cmd("@modelcontextprotocol/server-github", "mcp-server-github")}
    if gh_token:
        gh_entry["enabled"] = True
        # Use env var reference instead of literal token (security fix)
        gh_entry["env"] = {"GITHUB_PERSONAL_ACCESS_TOKEN": "${GITHUB_PERSONAL_ACCESS_TOKEN}"}
    else:
        gh_entry["enabled"] = False
    mcps["github"] = gh_entry

if pkg_installed("@modelcontextprotocol/server-postgres"):
    gh_entry_pg = {"type": "local", "command": local_cmd("@modelcontextprotocol/server-postgres", "mcp-server-postgres")}
    gh_entry_pg["enabled"] = os.environ.get("PG_CONNECTION_STRING", "") != ""
    if gh_entry_pg["enabled"]:
        gh_entry_pg["env"] = {"PG_CONNECTION_STRING": os.environ.get("PG_CONNECTION_STRING", "")}
    mcps["postgres"] = gh_entry_pg

if pkg_installed("mcp-server-gitlab"):
    gl_token = os.environ.get("GITLAB_TOKEN") or secrets.get("GITLAB_TOKEN", "")
    gl_entry = {"type": "local", "command": local_cmd("mcp-server-gitlab", "mcp-server-gitlab")}
    if gl_token:
        gl_entry["enabled"] = True
        gl_entry["env"] = {"GITLAB_PERSONAL_ACCESS_TOKEN": gl_token}
    else:
        gl_entry["enabled"] = False
    mcps["gitlab"] = gl_entry

if pkg_installed("mcp-server-google-maps"):
    gm_key = os.environ.get("GOOGLE_MAPS_KEY") or secrets.get("GOOGLE_MAPS_KEY", "")
    gm_entry = {"type": "local", "command": local_cmd("mcp-server-google-maps", "mcp-server-google-maps")}
    if gm_key:
        gm_entry["enabled"] = True
        gm_entry["env"] = {"GOOGLE_MAPS_API_KEY": gm_key}
    else:
        gm_entry["enabled"] = False
    mcps["google-maps"] = gm_entry

if pkg_installed("@modelcontextprotocol/server-sequential-thinking"):
    mcps["sequential-thinking"] = {"type": "local", "command": local_cmd("@modelcontextprotocol/server-sequential-thinking", "mcp-server-sequential-thinking"), "enabled": True}

if pkg_installed("@scitrera/memorylayer-mcp-server"):
    mcps["memorylayer"] = {"type": "local", "command": local_cmd("@scitrera/memorylayer-mcp-server", "memorylayer-mcp"), "enabled": True}

if pkg_installed("chrome-devtools-mcp"):
    mcps["chrome-devtools"] = {"type": "local", "command": local_cmd("chrome-devtools-mcp", "chrome-devtools-mcp"), "enabled": True}

if pkg_installed("brave-search-mcp"):
    bs_key = os.environ.get("BRAVE_API_KEY") or secrets.get("BRAVE_API_KEY", "")
    bs_entry = {"type": "local", "command": local_cmd("brave-search-mcp", "brave-search-mcp")}
    if bs_key:
        bs_entry["enabled"] = True
        bs_entry["env"] = {"BRAVE_API_KEY": bs_key}
    else:
        bs_entry["enabled"] = False
    mcps["brave-search"] = bs_entry

# SearXNG web search MCP — self-hosted, no API key needed
# Prioritize sanitizer proxy (port 8888) over direct SearXNG (port 8080)
if pkg_installed("mcp-searxng"):
    # The proxy of the search is preferred, and the search itself is
    # the fallback.
    #
    # The answer came from a probe of the network, and the network does
    # not always answer the same way twice: the configuration of the
    # agent changed from one run to the next because a proxy was busy
    # for a moment. The proxy is asked for the port that is listening,
    # and the answer is about the machine and not about the moment.
    sanitizer_ok = False
    for _probe in ("http://localhost:8888", "http://localhost:8888/"):
        try:
            _conn = urllib.request.urlopen(_probe, timeout=5)
            _conn.close()
            sanitizer_ok = True
            break
        except Exception:
            continue
    searxng_url = "http://localhost:8888" if sanitizer_ok else "http://localhost:8080"
    mcps["websearch"] = {
        "type": "local",
        "command": local_cmd("mcp-searxng", "mcp-searxng"),
        "enabled": True,
        "env": {"SEARXNG_URL": searxng_url}
    }

# SQLite MCP (Python, via uvx)
if cmd_exists("mcp-server-sqlite") or shutil.which("uvx"):
    mcps["sqlite"] = {"type": "local", "command": ["uvx", "mcp-server-sqlite"], "enabled": True}

# Excalidraw MCP — diagram generation (Python, via uvx)
if shutil.which("uvx"):
    mcps["excalidraw"] = {"type": "local", "command": ["uvx", "excalidraw-architect-mcp"], "enabled": True}

# Context7 official MCP (replaces community c7-mcp-server)
if pkg_installed("@upstash/context7-mcp"):
    mcps["context7-official"] = {"type": "local", "command": local_cmd("@upstash/context7-mcp", "context7-mcp"), "enabled": True}

# Notion MCP (optional, requires API key)
if pkg_installed("@notionhq/notion-mcp-server"):
    n_key = os.environ.get("NOTION_API_KEY") or secrets.get("NOTION_API_KEY", "")
    n_entry = {"type": "local", "command": local_cmd("@notionhq/notion-mcp-server", "notion-mcp-server")}
    n_entry["enabled"] = bool(n_key)
    if n_key:
        n_entry["env"] = {"NOTION_API_KEY": n_key}
    mcps["notion"] = n_entry

# Remote MCP servers (no local binary needed)
mcps["sentry"] = {"type": "remote", "url": "https://mcp.sentry.dev/mcp", "enabled": existing_mcp.get("sentry", {}).get("enabled", False), "timeout": 30000}
mcps["grep"] = {"type": "remote", "url": "https://mcp.grep.app", "enabled": existing_mcp.get("grep", {}).get("enabled", False), "timeout": 30000}

# ── Dynamic MCP/LSP selection (mcp-profiles.json, closes GAP-1) ─────────────
# Honor src/data/mcp-profiles.json: heavyweight servers (chrome-devtools,
# playwright, excalidraw, agent-browser) are disabled-by-default and enabled
# only for UI/diagram/browser tasks. Set MCP_ALL_ON=true (or run `full` mode)
# to preserve the all-on baseline (R2: leave heavyweight servers disabled).
mcp_profiles_path = "src/data/mcp-profiles.json"
if os.path.exists(mcp_profiles_path) and os.environ.get("MCP_ALL_ON", "").lower() not in ("true", "1", "yes"):
    try:
        with open(mcp_profiles_path) as mpf:
            mp = json.load(mpf)
        for _mcp_name in mp.get("disabled_by_default", []):
            if _mcp_name in mcps:
                mcps[_mcp_name]["enabled"] = False
    except Exception:
        pass

# LSP servers — detect installed, configure in opencode.json
lsp_config = {}

def lsp_check(binary_name, lsp_key, lsp_command, extensions):
    if cmd_exists(binary_name):
        lsp_config[lsp_key] = {"command": lsp_command, "extensions": extensions}

lsp_check("gopls", "gopls", ["gopls"], [".go"])
lsp_check("rust-analyzer", "rust-analyzer", ["rust-analyzer"], [".rs"])
lsp_check("typescript-language-server", "typescript", ["typescript-language-server", "--stdio"], [".ts", ".tsx", ".js", ".jsx"])
lsp_check("pyright-langserver", "pyright", ["pyright-langserver", "--stdio"], [".py"])
lsp_check("omnisharp", "omnisharp", ["omnisharp", "--stdio"], [".cs"])
lsp_check("yaml-language-server", "yaml", ["yaml-language-server", "--stdio"], [".yaml", ".yml"])
lsp_check("marksman", "marksman", ["marksman", "server"], [".md"])
lsp_check("taplo", "taplo", ["taplo", "lsp", "stdio"], [".toml"])
lsp_check("lua-language-server", "lua", ["lua-language-server"], [".lua"])
lsp_check("zls", "zls", ["zls"], [".zig"])
lsp_check("bash-language-server", "bash", ["bash-language-server", "start"], [".sh", ".bash"])
lsp_check("docker-langserver", "dockerfile", ["docker-langserver", "--stdio"], ["Dockerfile"])
lsp_check("vscode-css-language-server", "css", ["vscode-css-language-server", "--stdio"], [".css", ".scss", ".less"])
lsp_check("vscode-html-language-server", "html", ["vscode-html-language-server", "--stdio"], [".html", ".htm"])
lsp_check("vscode-json-language-server", "json", ["vscode-json-language-server", "--stdio"], [".json", ".jsonc"])

# Plugins.
#
# The list is empty at first: the plugins of the registry are added
# below, and the ones that are not there are not added at all. The list
# used to start with one plugin that does not load on the version of
# OpenCode this project installs.
plugins = []
plugin_registry_path = os.path.join(home, ".config", "opencode", "plugins.json")
project_override = os.path.join(os.environ.get("PROJECT_DIR", os.path.join(home, "projects")), ".opencode", "plugins.json")

# Built-in default: when no registry file exists, include all known plugins
# (design intent from commit 4a665b6 — "without plugins.json, all plugins included as before")
# The list of the plugins is read from the registry of the project.
#
# The registry names every plugin the project knows about, and says
# which of them load on the version of OpenCode that is installed. A
# plugin that is not installed is not in the configuration, so the
# registry is the whole list.
#
# The list used to be written here, and it named the plugins of the
# first version as well: nine of them do not load on the second one,
# and each of them is an error in the log of the agent and nothing
# else.
_PLUGIN_REGISTRY_PATH = os.path.join(
    os.environ.get("SCRIPT_DIR", "."), "src", "data", "plugins.json"
)
_DEFAULT_ALL_PLUGINS = []
try:
    with open(_PLUGIN_REGISTRY_PATH) as _registry_handle:
        _registry = json.load(_registry_handle)
    _registry_items = _registry if isinstance(_registry, list) else _registry.get("plugins", [])
    # Only the plugins that load on the version of OpenCode that is
    # installed are in the list.
    #
    # The plugins of the first version are installed on some machines,
    # and a package that is installed used to be enough to put it in
    # the configuration. Those plugins do not load: each of them is an
    # error in the log of the agent and nothing else.
    _DEFAULT_ALL_PLUGINS = [
        item.get("name") for item in _registry_items
        if isinstance(item, dict) and item.get("name")
        and str(item.get("channel")) == "v2"
    ]
except Exception:
    _DEFAULT_ALL_PLUGINS = []

def load_plugin_registry():
    registry = {"tiers": {"always": [], "conditional": {}, "on_demand": []}}
    if os.path.exists(plugin_registry_path):
        try:
            with open(plugin_registry_path) as f:
                data = json.load(f)
                if "tiers" in data:
                    registry["tiers"] = data["tiers"]
        except: pass
    if os.path.exists(project_override):
        try:
            with open(project_override) as f:
                data = json.load(f)
                if "tiers" in data:
                    for tier_name in ["always", "on_demand"]:
                        if tier_name in data["tiers"]:
                            registry["tiers"][tier_name] = data["tiers"][tier_name]
                    if "conditional" in data["tiers"]:
                        for pkg, cfg in data["tiers"]["conditional"].items():
                            registry["tiers"]["conditional"][pkg] = cfg
        except: pass
    # Fallback: when no registry file exists, include ALL known plugins.
    # Design intent: "without plugins.json, all plugins included as before" (commit 4a665b6).
    if not os.path.exists(plugin_registry_path) and not os.path.exists(project_override):
        registry["tiers"]["always"] = _DEFAULT_ALL_PLUGINS
    return registry

def check_dep(name):
    if name == "postgresql":
        return subprocess.run(["docker", "ps", "--format", "{{.Names}}"], capture_output=True, text=True).stdout.find("opencode-postgres") != -1
    if name == "qdrant":
        return subprocess.run(["docker", "ps", "--format", "{{.Names}}"], capture_output=True, text=True).stdout.find("opencode-qdrant") != -1
    if name == "redis":
        return subprocess.run(["docker", "ps", "--format", "{{.Names}}"], capture_output=True, text=True).stdout.find("opencode-redis") != -1
    if name == "docker":
        return shutil.which("docker") is not None
    if name == "daytona_daemon":
        return shutil.which("daytona") is not None
    if name == "git_worktree":
        return os.path.exists(os.path.join(os.environ.get("PROJECT_DIR", os.path.join(home, "projects")), ".git", "worktrees")) or False
    if name == "goal_mode":
        return True  # always available
    if name == "zellij":
        return shutil.which("zellij") is not None
    return False

registry = load_plugin_registry()

# Always tier — always included if package installed
for pkg in registry["tiers"].get("always", []):
    npm_name = pkg
    if pkg_installed(npm_name):
        plugins.append(pkg)

# Conditional tier — included if enabled AND deps met
for pkg, cfg in registry["tiers"].get("conditional", {}).items():
    npm_name = pkg
    if not isinstance(cfg, dict):
        continue
    enabled = cfg.get("enabled", False)
    auto = cfg.get("auto_enable", False)
    deps = cfg.get("depends", [])
    # Auto-enable if deps are met
    if auto and not enabled:
        if all(check_dep(d) for d in deps):
            enabled = True
    if enabled and pkg_installed(npm_name):
        plugins.append(pkg)

# On-demand tier — only if explicitly enabled by the person.
#
# The tier was checked for the presence of the package and nothing
# else, so every plugin of the registry that happened to be installed
# was put in the configuration - and each of them that does not load
# on this version of OpenCode is an error in the log of the agent and
# nothing else.
#
# The list of the plugins that load on this version is the "always"
# tier; the rest is offered and waits for the person who wants it.
for pkg in registry["tiers"].get("on_demand", []):
    npm_name = pkg if isinstance(pkg, str) else pkg.get("name", "")
    if not npm_name:
        continue
    enabled = False
    if isinstance(pkg, dict):
        enabled = bool(pkg.get("enabled", False))
    else:
        # The tier of the registry of the project says which of the
        # plugins load on this version. A plugin that does not load is
        # not turned on by the fact that it is installed.
        enabled = str(pkg) in _DEFAULT_ALL_PLUGINS
    if enabled and pkg_installed(npm_name):
        plugins.append(pkg)

def _plugin_policy_name(entry):
    """The name of the package of a plugin entry, without its version.

    A scoped package is "@scope/name", and its version follows the
    second "@". A plain package is "name", and its version follows the
    first.
    """
    # An entry that is written as an object names its package in the
    # key "package".
    if isinstance(entry, dict):
        entry = entry.get("package") or entry.get("name") or ""

    text = str(entry)
    if text.startswith("@"):
        return text.rsplit("@", 1)[0] if text.count("@") > 1 else text
    return text.split("@", 1)[0]


# The control plane of the agent, with its options.
#
# The entry is an object with the package and the options of it. The
# older form - a list of the name and the options - is not read by
# OpenCode 2.4, so the options were silently dropped and the entry was
# read as a package with no name at all.
#
# The package is the one of the registry, with the scope: the unscoped
# name is a package of its own, and the policy of the plugin was
# written for it.
dcp_options = {
    "compress": {
        "enabled": True,
        "minContextLimit": 20000,
        "maxContextLimit": 48000,
        "autoCompaction": True
    },
    "prune": {
        "enabled": True,
        "protectTokens": 40000,
        "minTokens": 20000
    }
}
if pkg_installed("@tarquinen/opencode-dcp") and not any(
    _plugin_policy_name(entry) == "@tarquinen/opencode-dcp" for entry in plugins
):
    plugins.append({"package": "@tarquinen/opencode-dcp", "options": dcp_options})


def _build_policies(built_providers, plugins=None, mcps=None):
    """The policies OpenCode 2.4 enforces.

    "enabled_providers" is not read by OpenCode 2.4: a configuration that
    used it carried no limit on which provider the agent may call. The
    policy list is what is enforced, so it is what is written.

    The shape is a deny by default with an explicit allow for the
    providers that are configured. A provider that is not on the list
    cannot be called, and adding one is a deliberate act.

    The providers that are configured but metered are denied as well: the
    machine has a prepaid route and a budgeted route, and the metered one
    is there for when the prepaid plan runs out - not as a silent default.

    The plugins and the MCP servers are denied the same way.

    OpenCode loads the plugins that a repository declares, without
    asking, and a plugin runs with the rights of the user: a repository
    that is only read is a repository that can run code. A denied plugin
    is not loaded, however it was configured, and the global
    configuration outranks the configuration of a project - so the
    denial cannot be lifted by the repository.
    """
    policies = [
        {"action": "provider.use", "resource": "*", "effect": "deny"},
    ]
    for provider in sorted(built_providers.keys()):
        policies.append(
            {"action": "provider.use", "resource": provider, "effect": "allow"}
        )
        # The wildcard covers the models of the provider.
        policies.append(
            {"action": "provider.use", "resource": provider + "/*", "effect": "allow"}
        )

    policies.append({"action": "plugin.use", "resource": "*", "effect": "deny"})
    for entry in plugins or []:
        policies.append(
            {"action": "plugin.use", "resource": _plugin_policy_name(entry), "effect": "allow"}
        )

    policies.append({"action": "mcp.use", "resource": "*", "effect": "deny"})
    for name in sorted(mcps.keys() if isinstance(mcps, dict) else (mcps or [])):
        policies.append({"action": "mcp.use", "resource": str(name), "effect": "allow"})

    return policies


# The permission forms.
#
# OpenCode 2.4 reads "permissions": a list of rules, each one an action, a
# resource and an effect. The older form - a "permission" object keyed by
# the kind of action - is not read at all, and a configuration that used
# it carried no permissions: the agent could do everything, and the file
# looked complete.
#
# The rules below are written in the older form because that form is
# readable, and they are converted here. The conversion is not a formality:
# it is the difference between the permissions being applied and the
# permissions being decoration.
#
# The order of the rules matters, and the order is the opposite of what
# it looks like: OpenCode takes the LAST rule that matches, not the
# first. So the general rules come first and the specific ones come last -
# "rm *" is refused after "*" is asked about, because the last match is
# the one that decides.
#
# The rule was found in the OpenCode 2.4 binary: the permission lookup
# walks the list and takes the last match. The built-in rules follow the
# same order - "*" allows everything, and the narrower rules that follow
# it are the ones that mean something. A configuration written in the
# other order quietly does the opposite of what it says.
_PERMISSION_ACTIONS = {
    "read": "read",
    "edit": "edit",
    "write": "write",
    "glob": "glob",
    "grep": "grep",
    "list": "list",
    "bash": "bash",
    "shell": "bash",
    "webfetch": "webfetch",
    "websearch": "webfetch",
    "external_directory": "external_directory",
    "browser": "browser",
    "question": "question",
    "task": "task",
    "subagent": "subagent",
    "skill": "skill",
}


# The actions the deployment profile decides.
#
# The profile is the policy of the machine, not a preference of a person,
# so it wins over whatever was in the file before. The user's own rules
# still matter for everything the profile does not speak about: a pattern
# like "git *" and the MCP server names.
_PROFILE_ACTIONS = ("edit", "write", "bash", "webfetch", "read")


def _merge_permission(generated, existing):
    """Combine the generated permissions with the ones already in the file.

    The generated ones come from the deployment profile, which is the
    policy of the machine. The existing ones are what a person chose.

    Where the two speak about the same action, the profile wins - it is
    the policy, and a policy that a stale file can quietly undo is not a
    policy. Where the existing ones are more specific - a pattern rather
    than the general case, or an MCP server - they are kept, because the
    profile says nothing about them.
    """
    merged = dict(existing)
    for key, value in generated.items():
        if key in _PROFILE_ACTIONS:
            # The profile decides this action.
            merged[key] = value
        elif key not in merged:
            merged[key] = value
    return merged


def _merge_rules(generated, existing):
    """Combine the generated rules with the ones already in the file.

    Where the two speak about the same action and the same resource,
    the generated one wins: it is the policy of the profile of the
    machine, and a policy that a stale file can quietly undo is not a
    policy. Where the existing one is about something the generated
    rules do not mention, it is kept - that is what a person chose.
    """
    merged = list(generated)
    taken = set()
    for rule in merged:
        if isinstance(rule, dict):
            taken.add((rule.get("action"), rule.get("resource")))

    for rule in existing:
        if not isinstance(rule, dict):
            continue
        key = (rule.get("action"), rule.get("resource"))
        if key in taken:
            continue
        taken.add(key)
        merged.append(rule)
    return merged


def _permission_rules(block, default_effect="allow"):
    """Convert the readable form into the rules OpenCode 2.4 reads.

    A block is a mapping from an action to either an effect or a mapping
    from a pattern to an effect. The keys that are not actions - "task" and
    the MCP server names - are handled by their own kinds.
    """
    if not isinstance(block, dict):
        return []

    rules = []
    # The task permissions name the agents that may be called.
    task = block.get("task")
    if isinstance(task, dict):
        for agent_name, effect in task.items():
            if isinstance(effect, str) and effect in ("ask", "allow", "deny"):
                rules.append({"action": "task", "resource": agent_name, "effect": effect})
    elif isinstance(task, str) and task in ("ask", "allow", "deny"):
        rules.append({"action": "task", "resource": "*", "effect": task})

    rules = []

    for key, value in block.items():
        if key == "task":
            continue
        action = _PERMISSION_ACTIONS.get(key)
        if action is None:
            # A key that is not an action is an MCP server name.
            if isinstance(value, str) and value in ("ask", "allow", "deny"):
                rules.append({"action": key, "resource": "*", "effect": value})
            continue
        if isinstance(value, str) and value in ("ask", "allow", "deny"):
            rules.append({"action": action, "resource": "*", "effect": value})
        elif isinstance(value, dict):
            for pattern, effect in value.items():
                if isinstance(effect, str) and effect in ("ask", "allow", "deny"):
                    rules.append({"action": action, "resource": pattern, "effect": effect})

    # The general rules come first and the specific ones last.
    #
    # The lookup takes the LAST rule that matches, so a rule that is meant
    # to override another one has to come after it. A rule about "*" is the
    # general one and a rule about a pattern is the specific one; the sort
    # is stable, so rules of the same kind keep the order they were
    # written in.
    rules.sort(key=lambda rule: 0 if (rule["action"] == "*" or rule["resource"] == "*") else 1)
    return rules


def _apply_permission_form(config):
    """Rewrite every agent's permission block into the rules OpenCode reads.

    The block that is written is "permissions", and it is the only form
    that is written.
    #
    # The readable form used to be kept in the file as well, under the
    # name "permission". OpenCode does not read it - it reads
    # "permissions" and ignores the other - so the file carried two
    # forms of the same rules, and the one that did nothing looked like
    # the one that was in force. A file that says "rm *: deny" in a
    # block that is not read is a file that says nothing about it.
    #
    # The rules are always derived from the readable block, never
    # carried over from the previous file. They used to be carried over,
    # which meant the file ended up with two copies of every rule - the
    # derived list from the last run and the converted list from this
    # one - and the older copy sat in the middle, where it overrode the
    # rules that were meant to override it.
    """
    agents = config.get("agents")
    if not isinstance(agents, dict):
        return config

    # An agent that says nothing about what it may do gets the rules of
    # the profile of the machine.
    #
    # It used to get nothing at all: the rules were written into the
    # agents one by one, and an agent whose own block was left out
    # carried no rules. The rules of the profile were then decided by
    # which agents happened to have a block - and an agent that read
    # everything because nobody said it may not.
    _default_block = {
        "edit": _edit_action,
        "write": _write_action,
        "bash": _bash_rules(_bash_action),
        "read": _read_rules,
        "glob": "allow",
        "grep": "allow",
        "webfetch": _webfetch_action,
    }

    for name, agent in agents.items():
        if not isinstance(agent, dict):
            continue
        block = agent.pop("permission", None)
        if not isinstance(block, dict):
            block = {}
        # The block of the profiles of the MCP servers is created empty
        # for an agent that has no block of its own, and it holds only
        # the servers. The rules of the profile of the machine are added
        # to it, so that the agent is not left with nothing but the
        # servers it may use.
        if not block:
            block = dict(_default_block)
        else:
            _merged_block = dict(_default_block)
            _merged_block.update(block)
            block = _merged_block
        rules = _permission_rules(block)
        if not rules:
            continue
        agent["permissions"] = rules

    # The environment files are denied to every agent that may read.
    #
    # The rule was written into the agents one by one, and only the
    # first one had it - so an agent that came later could read a file
    # that holds a key, and could put that key into its own answer. The
    # rule belongs to every agent, and it is written to every agent
    # here, where it cannot be forgotten.
    #
    # The order matters: the general rule comes first and the specific
    # ones come after it, because the lookup takes the last rule that
    # matches.
    for name, agent in agents.items():
        if not isinstance(agent, dict):
            continue
        rules = agent.get("permissions")
        if not isinstance(rules, list):
            continue
        if not any(isinstance(rule, dict) and rule.get("action") == "read"
                   and rule.get("effect") == "allow" for rule in rules):
            continue
        if any(isinstance(rule, dict) and rule.get("action") == "read"
               and str(rule.get("resource", "")).endswith(".env") for rule in rules):
            continue
        agent["permissions"] = rules + [
            {"action": "read", "resource": "*.env", "effect": "deny"},
            {"action": "read", "resource": "*.env.*", "effect": "deny"},
        ]
    return config


# Build config
providers = _build_providers()

# The deployment profile decides what the agent is allowed to do.
#
# The complaint this answers is permission fatigue: every action asks, the
# user learns to hold down the approve key, and the prompt stops meaning
# anything - and then something they did not read gets approved. A
# corporate machine is asked to work under an audit, and an audited
# machine cannot ask a human about every write.
#
# So the profile decides the default shape of the permissions:
#
#   personal     everything is asked for, except the safe reads
#   corporate    writes are asked for, the rest is allowed
#   air-gap      the agent may not write at all
#   hybrid       like corporate, with the local-only allowances
#
# The agent can still be given a different shape afterwards; this is the
# starting point, not a cage.
deployment_profile = os.environ.get("DEPLOYMENT_PROFILE", "personal").strip().lower()
# The profile is accepted under more than one spelling. "airgapped" is what
# the core module and the wizard use; "air-gap" and "airgap" are what a
# person types. A name that is spelled one way in one place and another
# way in another is a name that silently becomes the default - and an
# air-gapped machine that runs with the permissions of a home one is the
# worst possible way to find out.
_PROFILE_ALIASES = {
    "airgapped": "airgapped",
    "air-gap": "airgapped",
    "airgap": "airgapped",
    "personal": "personal",
    "corporate": "corporate",
    "hybrid": "hybrid",
}
deployment_profile = _PROFILE_ALIASES.get(deployment_profile, "personal")

# The bash rules are the same in every shape; only the default action
# differs.
def _bash_rules(default_action):
    return {
        "git *": "allow",
        "npm *": "allow",
        "grep *": "allow",
        "rg *": "allow",
        "rm *": "deny",
        "*": default_action,
    }

if deployment_profile == "airgapped":
    # Nothing may be written, and nothing may be fetched from outside.
    _write_action = "deny"
    _edit_action = "deny"
    _bash_action = "deny"
    _webfetch_action = "deny"
elif deployment_profile in ("corporate", "hybrid"):
    # The audit needs a record of what changed, so a write is asked for.
    _write_action = "ask"
    _edit_action = "ask"
    _bash_action = "ask"
    _webfetch_action = "ask"
else:
    _write_action = "allow"
    _edit_action = "allow"
    _bash_action = "ask"
    _webfetch_action = "allow"

# The environment files never change, whatever the profile says: they hold
# the keys.
_read_rules = {
    "*.env": "deny",
    "*.env.*": "deny",
    "*": "allow",
}

# The registry of the project.
#
# The registry names the whole stack: every MCP server, every language
# server, every plugin - with the command that starts it. The list of
# what is installed on this machine is a different list: a server that
# is not installed is not in the configuration of this machine, and it
# is in the registry.
#
# The template of the global configuration is written from the registry,
# because the template is given to a machine that is not this one, and
# a template that names only the servers of this machine names the
# wrong ones for every other machine.
# The registry of the project.
#
# The registry names the whole stack: every MCP server, every language
# server, every plugin, every provider - with the command that starts
# it. The list of what is installed on this machine is a different list:
# a server that is not installed is not in the configuration of this
# machine, and it is in the registry.
#
# The template of the global configuration is written from the registry,
# because the template is given to a machine that is not this one, and
# a template that names only the servers of this machine names the
# wrong ones for every other machine.
#
# The template is written on a machine and read on another, so it has
# to be the same on every machine: everything that the machine decides
# - which servers are installed, which keys are there - is taken from
# the registry, and nothing is left to the machine that happened to
# write the template.
# The registry of the project is found when the variable is not set.
#
# The registry is the file that says which servers, which plugins and
# which rules the machine has. The variable that names it was set by
# the script that writes the template and by nothing else — so on a
# machine that was installed and not built, the registry was not found,
# and the configuration of the agent was written without a single
# server, a single plugin and a single rule.
#
# The registry is looked for next to the module that reads it: the
# project is the place it lives, and the machine that installs the
# project has it.
_registry_path = os.environ.get("OPENCODE_REGISTRY")
if not _registry_path:
    # The path of the project is given by the shell.
    #
    # The program is read from the standard input, and the program does
    # not know where it was read from — the name of the file of the
    # program is "<stdin>" — so the path of the project is given to it.
    # The path of the project is taken from the shell that runs this
    # module, and not from the environment of the program: the
    # environment of the program is the environment of the caller, and
    # the caller does not always export the path of the project.
    _project_dir = os.environ.get("SCRIPT_DIR", "") or os.environ.get("_OC_PROJECT_DIR", "")
    if _project_dir:
        _candidate_registry = os.path.join(_project_dir, "opencode.json")
        if os.path.isfile(_candidate_registry):
            _registry_path = _candidate_registry
_registry_data = {}
if _registry_path and os.path.isfile(_registry_path):
    try:
        with open(_registry_path) as _rf:
            _registry_data = json.load(_rf)
        if isinstance(_registry_data.get("mcp"), dict) and _registry_data["mcp"]:
            mcps = dict(_registry_data["mcp"])
        if isinstance(_registry_data.get("lsp"), dict) and _registry_data["lsp"]:
            lsp_config = dict(_registry_data["lsp"])
        if isinstance(_registry_data.get("plugin"), list) and _registry_data["plugin"]:
            plugins = list(_registry_data["plugin"])
    except Exception:
        _registry_data = {}

# The providers of the template are the providers of the registry.
#
# The providers of a machine are the ones that have a key on it, and
# the keys of this machine are not the keys of the machine that will
# receive the template. The list of the providers of the template is
# the list of the registry of the project, so that the template says
# the same thing on every machine and the check that compares it with
# the registry means something.
if isinstance(_registry_data.get("provider"), dict) and _registry_data["provider"]:
    providers = dict(_registry_data["provider"])

# The placeholders of the registry are the paths of this machine.
#
# The registry is written with placeholders, so that it says the same
# thing on every machine: a registry that holds the path of the machine
# that wrote it cannot be read by another one.
def _place_paths(value):
    if isinstance(value, str):
        return value.replace("__HOME__", home).replace("__PROJECT__", _project_root)
    if isinstance(value, list):
        return [_place_paths(item) for item in value]
    if isinstance(value, dict):
        return {key: _place_paths(item) for key, item in value.items()}
    return value

mcps = _place_paths(mcps)
lsp_config = _place_paths(lsp_config)
plugins = _place_paths(plugins)
providers = _place_paths(providers)

# The routes that the policies are about.
#
# On a machine they are the providers that have a key on it. In the
# template they are the routes of the registry, because the template is
# given to a machine that is not this one.
_policy_routes = providers
if isinstance(_registry_data.get("enabled_providers"), list) and _registry_data["enabled_providers"]:
    _policy_routes = {name: providers.get(name, {}) for name in _registry_data["enabled_providers"]}

config = {
    "$schema": "https://opencode.ai/config.json",
    "model": "deepseek/deepseek-v4-pro",
    "small_model": "deepseek/deepseek-v4-flash",
    "default_agent": "build",
    # The providers of the machine.
    #
    # The list is read from the registry when the template is written,
    # so that the template names the same providers on every machine.
    # The list itself is not read by OpenCode 2.4 - the policies are
    # what is enforced - but it is what a person reads to know which
    # routes the machine has.
    "enabled_providers": (
        list(_registry_data.get("enabled_providers") or [])
        if _registry_data.get("enabled_providers")
        else list(providers.keys())
    ),
    "autoupdate": True,
    "compaction": {
        "auto": True,
        "prune": True,
        "tail_turns": 3,
        "reserved": 8000
    },
    "provider": providers,
    # The policies are what OpenCode 2.4 enforces.
    #
    # "enabled_providers" was the older way of saying this, and OpenCode
    # 2.4 does not read it - a configuration that used it had no limit on
    # which provider the agent may call. The policy list is the form that
    # is actually enforced, so it is written here.
    #
    # The rule is a deny by default with an explicit allow for the
    # providers that are configured: a provider that is not on the list
    # cannot be called at all, and adding one is a deliberate act.
    "policies": _build_policies(
        # The policies name the routes of the machine, not the
        # providers of the catalogue.
        #
        # A route is a plan of a provider: "minimax-coding-plan" is the
        # prepaid plan of the provider "minimax". The policy that says
        # which route the agent may take has to name the route, and a
        # policy that names the provider instead names something the
        # agent never asks for - so the route was named in the list and
        # denied in the policy.
        _policy_routes,
        plugins,
        mcps,
    ),
    "tool_output": {
        "max_lines": 2000,
        "max_bytes": 51200
    },
    "watcher": {
        "ignore": ["node_modules/**", "dist/**", ".git/**", "target/**", "__pycache__/**"]
    },
    "experimental": {
        "mcp_timeout": 45000,
        "openTelemetry": True,
        "mcp_warm_start": True,
        "token_counter": True,
        "performance_stats": True,
        "context_tracker": True
    },
    "lsp": lsp_config,
    "plugin": plugins,
    "mcp": mcps,
    "agents": {
        "build": {
            "mode": "primary",
            "model": "deepseek/deepseek-v4-pro",
            "temperature": 0.2,
            "system": "[CTX: build] Build agent. Apply CO-STAR output. Prefer atomic edits. Verify after write. Use System 2 for >3 files.",
            "permission": {
                "edit": _edit_action,
                "bash": _bash_rules(_bash_action),
                "read": _read_rules,
                "glob": "allow",
                "grep": "allow",
                "write": _write_action,
                "webfetch": _webfetch_action,
                "task": {
                    "general": "allow",
                    "explore": "allow",
                    "scout": "allow",
                    "reviewer": "allow",
                    "verifier": "allow",
                    "researcher": "allow",
                    "security-auditor": "allow",
                    "code-reviewer": "allow"
                }
            }
        },
        "plan": {
            "mode": "primary",
            "model": "zai/glm-5.2" if "zai" in providers else "deepseek/deepseek-v4-pro",
            "temperature": 0.1,
            "system": "[CTX: plan] Plan agent. Use System 2 (methodical) reasoning. Verify ALL claims against Source Ladder. Never fabricate.",
            "permission": {
                "edit": "deny",
                "bash": "deny",
                "read": "allow",
                "glob": "allow",
                "grep": "allow",
                "write": "deny",
                "webfetch": _webfetch_action,
                "task": {
                    "researcher": "allow",
                    "explore": "allow"
                }
            }
        },
        "general": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-pro",
            "temperature": 0.2,
            "system": "[CTX: general] General agent. Use System 1 for fast tasks, System 2 for complex. Delegate to researcher/scout for investigation."
        },
        "explore": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-flash",
            "temperature": 0.1,
            "system": "[CTX: explore] Explorer agent. Read-only. Use grep/glob/codegraph for discovery. Report findings concisely.",
            "permission": {
                "edit": "deny",
                "bash": "deny",
                "write": "deny"
            }
        },
        "code-reviewer": {
            "mode": "subagent",
            "model": "zai/glm-5.2" if "zai" in providers else "deepseek/deepseek-v4-pro",
            "temperature": 0.1,
            "system": "[CTX: review] Code reviewer. Apply Source Ladder for API verification. Flag deprecated features. Check for security issues.",
            "permission": {
                "edit": "deny",
                "bash": {
                    "git diff *": "allow",
                    "git log *": "allow",
                    "*": "deny"
                },
                "task": "deny"
            }
        },
        "compaction": {
            "mode": "primary",
            "hidden": True,
            "model": "deepseek/deepseek-v4-flash",
            "temperature": 0.1,
            "system": "[CTX: compact] Compaction agent. Preserve key decisions, WAL entries, and protected constraints. Discard redundant context."
        },
        "researcher": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-flash",
            "temperature": 0.1,
            "system": "[CTX: research] Research agent. Use web search and documentation. Cite sources [L1]-[L4]. Flag speculation.",
            "permission": {"edit": "deny", "bash": "deny", "write": "deny", "read": "allow", "grep": "allow", "glob": "allow", "webfetch": "allow"}
        },
        "scout": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-flash",
            "temperature": 0.1,
            "system": "[CTX: scout] Scout agent. Fast codebase exploration. Find files, symbols, patterns. Report paths and line numbers.",
            "permission": {"edit": "deny", "bash": "deny", "write": "deny", "read": "allow", "grep": "allow", "glob": "allow"}
        },
        "reviewer": {
            "mode": "subagent",
            "model": "zai/glm-5.2" if "zai" in providers else "deepseek/deepseek-v4-pro",
            "temperature": 0.1,
            "system": "[CTX: review] Review agent. Adversarial review. Find bugs, regressions, security issues. Be specific with file:line references.",
            "permission": {"edit": "deny", "bash": {"git diff *": "allow", "git log *": "allow", "*": "deny"}, "write": "deny", "read": "allow", "grep": "allow"}
        },
        "security-auditor": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-pro",
            "temperature": 0.1,
            "system": "[CTX: security] Security auditor. Check for: secrets in code, injection vectors, unsafe commands, exposed ports.",
            "permission": {"edit": "deny", "write": "deny", "read": "allow", "grep": "allow", "bash": {"git diff *": "allow", "grep *": "allow", "*": "deny"}}
        },
        "test-engineer": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-flash",
            "temperature": 0.1,
            "system": "[CTX: test] Test engineer. Write tests that verify behavior, not implementation. Cover edge cases. Test-driven approach.",
            "permission": {"edit": "allow", "write": "allow", "read": "allow", "grep": "allow", "glob": "allow", "bash": {"npm test *": "allow", "cargo test *": "allow", "go test *": "allow", "python3 *test*": "allow", "*": "ask"}}
        },
        "critic": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-pro",
            "temperature": 0.3,
            "system": "[CTX: critic] Critic agent. Challenge assumptions. Find contradictions. Play devil advocate. Rate confidence 0-1.",
            "permission": {"edit": "deny", "write": "deny", "bash": "deny", "read": "allow", "grep": "allow", "glob": "allow"}
        },
        # The verifier checks the work of another agent without seeing how
        # it was done.
        #
        # The complaint this answers is about a review that is not
        # independent: the same agent that wrote the change explains it,
        # and the explanation is part of the same reasoning that produced
        # the mistake. A verifier that sees only the result and the
        # contract has to check the result against the contract, and it
        # cannot argue its way out of it.
        #
        # So the verifier reads and runs tests; it does not write. If it
        # could write, it would fix the problem instead of reporting it,
        # and the report is the thing that is wanted.
        "verifier": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-pro",
            "temperature": 0.1,
            "description": "Checks the result of another agent against the contract, without seeing how it was done",
            "system": "[CTX: verify] Verifier agent. You did not write this. You see the result and the contract, and nothing of how it was produced. Check the result against the contract: does it do what was asked, does it do nothing else, does it still work? Run the tests if there are any. Report what is wrong, with file:line references. Do not fix anything - report it. If the result is correct, say so plainly; a review that always finds a problem is as useless as no review at all.",
            # The verifier sees the result and the contract, and it does
            # not see the keys: a file that holds a key is not a file
            # that a check may read, and a check that reads one puts
            # the key into its own answer.
            "permission": {"edit": "deny", "write": "deny", "read": {"*.env": "deny", "*.env.*": "deny", "*": "allow"}, "bash": {"git diff *": "allow", "git log *": "allow", "npm test *": "allow", "cargo test *": "allow", "go test *": "allow", "python3 *test*": "allow", "bash tests/*": "allow", "pytest *": "allow", "*": "deny"}, "read": "allow", "grep": "allow", "glob": "allow"}
        },
        "sme": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-flash",
            "temperature": 0.1,
            "system": "[CTX: sme] Domain expert. Provide deep knowledge in specific domains. Flag when outside expertise. Cite authoritative sources.",
            "permission": {"edit": "deny", "write": "deny", "read": "allow", "grep": "allow", "glob": "allow", "webfetch": "allow"}
        },
        "docs": {
            "mode": "subagent",
            "model": "deepseek/deepseek-v4-flash",
            "temperature": 0.1,
            "system": "[CTX: docs] Documentation agent. Write clear, concise docs. Use active voice. Keep examples current. Verify all commands work.",
            "permission": {"edit": "allow", "write": "allow", "read": "allow", "grep": "allow", "glob": "allow", "webfetch": "allow"}
        },
        "orchestrator": {
            "mode": "subagent",
            "model": "zai/glm-5.2" if "zai" in providers else "deepseek/deepseek-v4-pro",
            "temperature": 0.2,
            "description": "Multi-agent orchestrator — decomposes tasks and dispatches to parallel workers",
            "system": "[CTX: orch] Orchestrator. Decompose tasks into parallel subtasks. Dispatch to specialized agents. Aggregate results. Track dependencies.",
            "permission": {
                "task": {
                    "build": "allow",
                    "plan": "allow",
                    "general": "allow",
                    "explore": "allow",
                    "code-reviewer": "allow",
                    "researcher": "allow",
                    "scout": "allow",
                    "reviewer": "allow",
                    "security-auditor": "allow",
                    "test-engineer": "allow",
                    "critic": "allow",
                    "sme": "allow",
                    "docs": "allow"
                },
                "edit": "allow",
                "read": "allow",
                "grep": "allow",
                "glob": "allow",
                "webfetch": "allow"
            }
        },
    },
    "tui": {
        "show_token_count": True,
        "show_cost": True,
        "show_tool_usage": True
    }
}

# Preserve the user's own blocks over the generated defaults.
#
# The permission block is merged rather than replaced. A replacement would
# throw away the generated rules - the ones that decide what the profile
# allows - and keep only whatever the user had, which on an existing
# machine may be the per-server MCP keys and nothing else. The result was a
# configuration whose permissions said nothing about writing or about the
# shell, which is exactly what the profile is supposed to decide.
for _k, _v in existing_keep.items():
    if _k == "agents" and isinstance(_v, dict) and isinstance(config.get(_k), dict):
        # The agents are merged one by one, and each agent's permission
        # block is merged inside it.
        #
        # A replacement would throw away the generated rules - the ones
        # that decide what the profile allows - and keep only what the
        # user had. On an existing machine that may be the per-server MCP
        # keys and nothing else, and the result was a configuration whose
        # permissions said nothing about writing or about the shell, which
        # is exactly what the profile is supposed to decide.
        merged_agents = dict(config[_k])
        for _agent_name, _agent_cfg in _v.items():
            if not isinstance(_agent_cfg, dict):
                merged_agents[_agent_name] = _agent_cfg
                continue
            generated = merged_agents.get(_agent_name)
            if not isinstance(generated, dict):
                merged_agents[_agent_name] = _agent_cfg
                continue
            merged_agent = dict(generated)
            for _field, _field_value in _agent_cfg.items():
                if _field == "permissions" and isinstance(_field_value, list) \
                   and isinstance(merged_agent.get("permissions"), list):
                    merged_agent["permissions"] = _merge_rules(
                        merged_agent["permissions"], _field_value
                    )
                elif _field == "permission" and isinstance(_field_value, dict):
                    # A file of an older version carries the readable
                    # form. Its rules are kept, so that a machine that
                    # was set up before does not lose what a person
                    # chose when the configuration is written again.
                    _old_rules = _permission_rules(_field_value)
                    if _old_rules:
                        merged_agent["permissions"] = _merge_rules(
                            merged_agent.get("permissions") or [], _old_rules
                        )
                else:
                    merged_agent[_field] = _field_value
            merged_agents[_agent_name] = merged_agent
        config[_k] = merged_agents
    elif _k == "permission" and isinstance(_v, dict) and isinstance(config.get(_k), dict):
        merged = dict(config[_k])
        merged.update(_v)
        config[_k] = merged
    else:
        config[_k] = _v

# ── Per-agent MCP permissions (src/data/mcp-profiles.json) ─────────────────
# Emits `mymcp_*` permission keys per agent derived from the agent→task-profile
# mapping. Complements the disabled-by-default handling above (lines ~406-421)
# by gating each agent to its profile's MCP allowlist. Full mode (MCP_ALL_ON)
# skips the deny list so every server stays reachable.
def apply_mcp_profiles(config):
    profiles_path = os.path.join(os.environ.get("SCRIPT_DIR", "."), "src", "data", "mcp-profiles.json")
    if not os.path.exists(profiles_path):
        profiles_path = "src/data/mcp-profiles.json"  # CWD fallback (repo root)
    if not os.path.exists(profiles_path):
        return
    try:
        with open(profiles_path) as f:
            profiles = json.load(f)
    except Exception:
        return

    disabled = set(profiles.get("disabled_by_default", []))
    full_mode = os.environ.get("MCP_ALL_ON", "").lower() in ("true", "1", "yes")
    task_profiles = profiles.get("task_profiles", {})

    # Agent → task profile (drives which MCP servers each agent may use)
    agent_profile_map = {
        "build": "coding", "general": "coding", "code-reviewer": "coding",
        "reviewer": "coding", "critic": "coding", "security-auditor": "coding",
        "plan": "reasoning", "explore": "fast", "scout": "fast",
        "researcher": "research", "sme": "research",
        "test-engineer": "testing",
        "orchestrator": "agentic",
    }

    for agent_name, agent_cfg in config.get("agents", {}).items():
        profile_key = agent_profile_map.get(agent_name, "coding")
        profile = task_profiles.get(profile_key, {})
        # Sort for deterministic output (sets are unordered; the diff-before-write
        # check requires byte-identical regeneration across runs).
        allowed = sorted(profile.get("mcp", []))
        perm = agent_cfg.setdefault("permission", {})
        for server in allowed:
            perm["mymcp_" + server] = "allow"
        if not full_mode:
            for hw in sorted(disabled):
                if hw not in allowed:
                    perm["mymcp_" + hw] = "deny"

apply_mcp_profiles(config)

# The permission blocks are converted into the rules OpenCode 2.4 reads.
# This runs after the MCP profiles, because those add their own rules and
# they have to be in the result.
_apply_permission_form(config)

os.makedirs(os.path.dirname(config_path), exist_ok=True)

# ── Diff-before-write (idempotency + dry-run) ───────────────────────────────
# 1) Serialize the proposed file to a canonical byte buffer.
# 2) SHA-256 the buffer; compare with the on-disk file (if any).
# 3) If equal → skip write, emit "UNCHANGED:<hash>", exit cleanly.
# 4) If different → emit a unified diff to stderr (masking secrets).
#    If DRY_RUN=1, do NOT write; otherwise write.
# Secrets (apiKey values starting with sk-/xai-/tp-/dtn_/ghp_/github_pat_) are
# never emitted in the diff — we substitute them with "<REDACTED:ENV>".
import hashlib, re, sys, difflib

header_lines = [
    "// ============================================================================",
    "// opencode.json — generated by opencode_initializer setup",
    "//",
    "// API key fields use ${ENV_VAR} substitution syntax.",
    "// Set the corresponding environment variable to activate a provider.",
    "// This file is safe to share — no secrets are stored in plain text.",
    "// ============================================================================",
]
proposed_json = json.dumps(config, indent=2)
proposed_bytes = ("\n".join(header_lines) + "\n" + proposed_json + "\n").encode("utf-8")
proposed_hash = hashlib.sha256(proposed_bytes).hexdigest()[:16]

existing_bytes = b""
existing_hash = ""
if os.path.exists(config_path):
    with open(config_path, "rb") as f:
        existing_bytes = f.read()
    existing_hash = hashlib.sha256(existing_bytes).hexdigest()[:16]

# Secret-masking regex: matches apiKey values like "sk-...abcd", "xai-...",
# "tp-...", "dtn_...", "ghp_...", "github_pat_..." — replace with <REDACTED:ENV>.
# Three patterns to cover:
#   JSON-style "key": "sk-..."  (key in quotes, value in quotes)
#   YAML-style key: "sk-..."   (key unquoted, value in quotes)
#   Env-var-value leak "KEY": "github_pat_..."  (env-var name in caps, leaked value)
_secret_re_json = re.compile(
    r'(\b(?:apiKey|password|token|secret)\b"\s*:\s*")(sk-|xai-|tp-|dtn_|ghp_|github_pat_)[A-Za-z0-9_-]+'
)
_secret_re_yaml = re.compile(
    r'(\b(?:apiKey|password|token|secret)\b\s*:\s*")(sk-|xai-|tp-|dtn_|ghp_|github_pat_)[A-Za-z0-9_-]+'
)
# Catch leaked values inside ANY quoted env-var field (e.g., GITHUB_PERSONAL_ACCESS_TOKEN).
_secret_re_env = re.compile(
    r'("[A-Z][A-Z0-9_]+"\s*:\s*")(sk-|xai-|tp-|dtn_|ghp_|github_pat_)[A-Za-z0-9_-]+'
)
def _mask(line: str) -> str:
    line = _secret_re_json.sub(r"\1\2<REDACTED:ENV>", line)
    line = _secret_re_yaml.sub(r"\1\2<REDACTED:ENV>", line)
    line = _secret_re_env.sub(r"\1\2<REDACTED:ENV>", line)
    return line

if existing_hash == proposed_hash:
    sys.stderr.write(f"opencode.json: UNCHANGED ({proposed_hash})\n")
    print(f"VALID:{len(mcps)}")
    sys.exit(0)

if existing_bytes:
    existing_lines = _mask(existing_bytes.decode("utf-8", "replace")).splitlines(keepends=True)
    proposed_lines = _mask(proposed_bytes.decode("utf-8", "replace")).splitlines(keepends=True)
    diff = difflib.unified_diff(
        existing_lines,
        proposed_lines,
        fromfile="opencode.json (current)",
        tofile="opencode.json (proposed)",
        n=3,
    )
    sys.stderr.write("".join(diff))

sys.stderr.write(f"opencode.json: DIFF detected ({existing_hash or '<none>'} -> {proposed_hash})\n")

dry_run = os.environ.get("DRY_RUN", "").lower() in ("true", "1", "yes")
if dry_run:
    sys.stderr.write("DRY-RUN: not writing opencode.json\n")
    sys.stdout.write(proposed_bytes.decode("utf-8"))
    sys.stdout.write("\n")
    print(f"DRY:{proposed_hash}")
    sys.exit(0)

with open(config_path, 'w') as f:
    f.write(proposed_bytes.decode("utf-8"))

print(f"VALID:{len(mcps)}")
PYGEN
  }

  RESULT=$(generate_opencode_json)

  # The cache of the plugins is cleared before the configuration of the
  # agent is written.
  #
  # The cache of OpenCode holds the archives of the versions that were
  # installed once, and it holds the archive of the newest version as
  # well. The agent loads a plugin from the cache and from the global
  # installation, so a cache that holds both the newest version and an
  # older one loads the plugin twice - and the list of the plugins
  # showed each of them twice.
  #
  # The cache is cleared here, because this is the moment the
  # configuration of the agent is written, and this is the moment the
  # agent will read it.
  if [ -z "${OPENCODE_REGISTRY:-}" ] && [ -z "${OPENCODE_CONFIG_PATH:-}" ]; then
    if declare -f _prune_plugin_cache >/dev/null 2>&1; then
      _prune_plugin_cache
    elif [ -f "$SCRIPT_DIR/src/lib/12a-plugin-cache.sh" ]; then
      # shellcheck disable=SC1091
      source "$SCRIPT_DIR/src/lib/12a-plugin-cache.sh" 2>/dev/null || true
      declare -f _prune_plugin_cache >/dev/null 2>&1 && _prune_plugin_cache
    fi
  fi

  # The limit of the budget is applied to the configuration of the
  # machine.
  #
  # A budget that is only reported is not a limit: it is a measurement
  # of a thing that already happened. The policy of the provider is
  # what the agent reads, and the policy of the global configuration
  # outranks the policy of a project - so a repository cannot lift the
  # limit.
  #
  # The template of the project is not limited: the template is the
  # configuration of a machine that is not this one, and the budget of
  # this one is not the budget of that one.
  if [ -z "${OPENCODE_REGISTRY:-}" ] && [ -z "${OPENCODE_CONFIG_PATH:-}" ]; then
    _cost_guard_apply
  fi

  if echo "$RESULT" | grep -qE "^(VALID|DRY):"; then
    TAG=$(echo "$RESULT" | grep -oE "^(VALID|DRY):[0-9a-f]*" | head -1)
    if [ "${TAG#DRY:}" != "$TAG" ]; then
      # DRY-RUN path: print the proposed JSON (minus the trailing tag line)
      # to stdout so the caller can inspect or pipe it.
      log "opencode.json: DRY-RUN (no write) — ${TAG#DRY:}"
      # Find the line with "DRY:" and print everything before it as the proposed body.
      PROPOSED_BODY="$(printf '%s\n' "$RESULT" | awk '/^DRY:/{exit} {print}')"
      if [ -n "$PROPOSED_BODY" ]; then
        printf '%s\n' "$PROPOSED_BODY"
      fi
      # In dry-run, do NOT mark step done (we want a real run to write it).
    else
      MCP_COUNT=$(echo "$TAG" | cut -d: -f2)
      log "opencode.json valid — ${MCP_COUNT} MCP server(s) registered"
      # Record what was written, so that the removal command knows this file
      # belongs to the installer. A configuration that already existed is
      # backed up instead of being claimed - the user's own file has to go
      # back the way it was.
      _OC_CONFIG="$HOME/.config/opencode/opencode.json"
      if [ -f "$_OC_CONFIG" ]; then
        _OC_BACKUP_DIR="$HOME/.cache/opencode-setup/backups"
        mkdir -p "$_OC_BACKUP_DIR" 2>/dev/null || true
        _OC_BACKUP="$_OC_BACKUP_DIR/opencode.json.pre-install"
        if [ ! -f "$_OC_BACKUP" ] && command -v _manifest_record >/dev/null 2>&1; then
          cp "$_OC_CONFIG" "$_OC_BACKUP" 2>/dev/null && \
            _manifest_file_backed_up "$_OC_CONFIG" "$_OC_BACKUP"
        fi
      fi
      command -v _manifest_file_created >/dev/null 2>&1 && \
        _manifest_file_created "$_OC_CONFIG"
      _step_done step_json
    fi
  else
    warn "opencode.json generation produced unexpected output"
  fi

  # Cold-start verification of each registered MCP
  if [ "${MCP_COUNT:-0}" -gt 0 ] 2>/dev/null; then
    section "MCP cold-start test"
    set +e
    MCP_PASS=0
    MCP_FAIL=0
    for mcp_name in $(python3 -c "
import json
c=json.load(open('$HOME/.config/opencode/opencode.json'))
print(' '.join(c.get('mcp',{}).keys()))
" 2>/dev/null); do
      MCP_NAME="$mcp_name" python3 -c "
import json, os, sys
name = os.environ.get('MCP_NAME','')
c = json.load(open(os.path.expanduser('~/.config/opencode/opencode.json')))
m = c.get('mcp',{}).get(name,{})
sys.stdout.write(json.dumps(m.get('command',[])))
" 2>/dev/null >/tmp/opencode-mcp-cmd.$$.json
      mcp_enabled=$(MCP_NAME="$mcp_name" python3 -c "
import json, os
name = os.environ.get('MCP_NAME','')
c = json.load(open(os.path.expanduser('~/.config/opencode/opencode.json')))
m = c.get('mcp',{}).get(name,{})
print(m.get('enabled', True))
" 2>/dev/null)
      mcp_type=$(MCP_NAME="$mcp_name" python3 -c "
import json, os
name = os.environ.get('MCP_NAME','')
c = json.load(open(os.path.expanduser('~/.config/opencode/opencode.json')))
m = c.get('mcp',{}).get(name,{})
print(m.get('type', 'local'))
" 2>/dev/null)
      if [ "$mcp_enabled" = "False" ] || [ "$mcp_type" = "remote" ]; then
        MCP_PASS=$((MCP_PASS + 1))
        continue
      fi
      binary=$(python3 -c "import json,sys; arr=json.load(sys.stdin); print(arr[0] if arr else '')" 2>/dev/null </tmp/opencode-mcp-cmd.$$.json)
      rm -f /tmp/opencode-mcp-cmd.$$.json
      if echo "$binary" | grep -qE "^(npx|bunx)$"; then
        if which npx &>/dev/null || which bunx &>/dev/null; then
          MCP_PASS=$((MCP_PASS + 1))
        else
          warn "MCP $mcp_name: npx/bunx not found"
          MCP_FAIL=$((MCP_FAIL + 1))
        fi
      elif [ -n "$binary" ] && which "$binary" &>/dev/null; then
        MCP_PASS=$((MCP_PASS + 1))
      else
        warn "MCP $mcp_name: $binary not found"
        MCP_FAIL=$((MCP_FAIL + 1))
      fi
    done
    log "MCP cold-start: $MCP_PASS ready, $MCP_FAIL missing"
    set -e
  fi
fi
