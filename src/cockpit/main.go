package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const refreshInterval = 3 * time.Second

var (
	homeDir, _ = os.UserHomeDir()
	configDir  = filepath.Join(homeDir, ".config", "opencode")
)

var (
	styleTabActive   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99")).Background(lipgloss.Color("236")).Padding(0, 2)
	styleTabInactive = lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Padding(0, 2)
	styleTitle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99"))
	styleLoading     = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleGreen       = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	styleYellow      = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
	styleRed         = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleGray        = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleCyan        = lipgloss.NewStyle().Foreground(lipgloss.Color("51"))
	styleMagenta     = lipgloss.NewStyle().Foreground(lipgloss.Color("201"))
)

type model struct {
	tabs      []string
	activeTab int
	tables    []table.Model
	width     int
	height    int
	loading   bool

	logsLines  []string
	logsScroll int

	infraServiceNames []string
	infraSelected     int
	infraMsg          string
	infraMsgTime      time.Time

	pluginRows    []pluginRowData
	pluginSel     int
	pluginMsg     string
	pluginMsgTime time.Time

	showWAL       bool
	walContent    string
	walScroll     int
	configMsg     string
	configMsgTime time.Time
}

type pluginRowData struct {
	name    string
	tier    string
	enabled bool
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tick(), tea.Tick(refreshInterval, func(t time.Time) tea.Msg { return refreshTick{} }))
}

type refreshTick struct{}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.showWAL {
			switch msg.String() {
			case "q", "esc":
				m.showWAL = false
				return m, nil
			case "up":
				if m.walScroll > 0 {
					m.walScroll--
				}
				return m, nil
			case "down":
				if m.walScroll < len(strings.Split(m.walContent, "\n"))-1 {
					m.walScroll++
				}
				return m, nil
			}
			return m, nil
		}
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "r":
			m.loading = true
			return m, tick()
		case "w":
			m.showWAL = true
			m.walContent = m.fetchWAL()
			m.walScroll = 0
			return m, nil
		case "m":
			// The memory of the machine travels to the cluster.
			//
			// The lessons that a person confirmed on the machine are the
			// lessons of the cluster as well, and the person presses one
			// key to send them there. The memory is one memory, and the
			// places that hold it are two.
			m.loading = true
			m.configMsg = m.syncMemory()
			m.configMsgTime = time.Now()
			return m, tick()
		case "c":
			configPath := filepath.Join(homeDir, ".config", "opencode-setup", "setup.conf")
			editor := os.Getenv("EDITOR")
			if editor == "" {
				editor = "nano"
			}
			go func() {
				cmd := exec.Command(editor, configPath)
				cmd.Stdin = os.Stdin
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
				cmd.Run()
			}()
			m.configMsg = fmt.Sprintf("[%s] opened config in %s", time.Now().Format("15:04:05"), editor)
			m.configMsgTime = time.Now()
			return m, nil
		case "tab":
			m.activeTab = (m.activeTab + 1) % len(m.tabs)
			return m, nil
		case "shift+tab":
			m.activeTab = (m.activeTab - 1 + len(m.tabs)) % len(m.tabs)
			return m, nil
		case "1", "F1":
			m.activeTab = 0
			return m, nil
		case "2", "F2":
			m.activeTab = 1
			return m, nil
		case "3", "F3":
			m.activeTab = 2
			return m, nil
		case "4", "F4":
			m.activeTab = 3
			return m, nil
		case "5", "F5":
			m.activeTab = 4
			return m, nil
		case "6", "F6":
			m.activeTab = 5
			return m, nil
		case "7", "F7":
			m.activeTab = 6
			return m, nil
		case "8", "F8":
			m.activeTab = 7
			return m, nil
		case "9", "F9":
			// The health of the machine: what is wrong with it, and what
			// to run about it.
			m.activeTab = len(m.tabs) - 3
			return m, nil
		case "0", "F10":
			// The plan of the work: what is going to be done, in what
			// order, and what each task waits for.
			m.activeTab = len(m.tabs) - 2
			return m, nil
		case "-", "F11":
			// The lessons of the machine: what it learned, and which of
			// them a person confirmed.
			m.activeTab = len(m.tabs) - 1
			return m, nil

		case "o":
			if m.activeTab == 7 {
				grafanaPort := readSetupConfigValue("GRAFANA_PORT")
				if grafanaPort == "" {
					grafanaPort = "3001"
				}
				go func() {
					exec.Command("xdg-open", "http://localhost:"+grafanaPort).Start()
				}()
				m.configMsg = "Opening Grafana in browser..."
				m.configMsgTime = time.Now()
			}
			return m, nil

		case "up", "down":
			if m.activeTab == 1 && len(m.pluginRows) > 0 {
				if msg.String() == "up" && m.pluginSel > 0 {
					m.pluginSel--
				}
				if msg.String() == "down" && m.pluginSel < len(m.pluginRows)-1 {
					m.pluginSel++
				}
				return m, nil
			}
			if m.activeTab == 5 {
				if msg.String() == "up" && m.logsScroll > 0 {
					m.logsScroll--
				}
				if msg.String() == "down" && m.logsScroll < len(m.logsLines)-1 {
					m.logsScroll++
				}
				return m, nil
			}
			if m.activeTab == 6 && len(m.infraServiceNames) > 0 {
				if msg.String() == "up" && m.infraSelected > 0 {
					m.infraSelected--
				}
				if msg.String() == "down" && m.infraSelected < len(m.infraServiceNames)-1 {
					m.infraSelected++
				}
				return m, nil
			}

		case "e", "d":
			if m.activeTab == 1 && len(m.pluginRows) > 0 && m.pluginSel < len(m.pluginRows) {
				enable := msg.String() == "e"
				m.togglePlugin(m.pluginRows[m.pluginSel].name, enable)
				m.pluginMsg = fmt.Sprintf("[%s] plugin toggled", time.Now().Format("15:04:05"))
				m.pluginMsgTime = time.Now()
				return m, tick()
			}

		case "s", "k", "x":
			if m.activeTab == 6 && len(m.infraServiceNames) > 0 && m.infraSelected < len(m.infraServiceNames) {
				svc := m.infraServiceNames[m.infraSelected]
				infraFile := filepath.Join(configDir, "infra.yml")
				var action string
				switch msg.String() {
				case "s":
					action = "start"
				case "k":
					action = "stop"
				case "x":
					action = "restart"
				}
				go func() {
					exec.Command("docker", "compose", "-f", infraFile, action, svc).Run()
				}()
				m.infraMsg = fmt.Sprintf("[%s] %s %s", time.Now().Format("15:04:05"), action, svc)
				m.infraMsgTime = time.Now()
				return m, tick()
			}

		case "enter":
			if m.activeTab == 6 && len(m.infraServiceNames) > 0 && m.infraSelected < len(m.infraServiceNames) {
				svc := m.infraServiceNames[m.infraSelected]
				infraFile := filepath.Join(configDir, "infra.yml")
				out, err := exec.Command("docker", "compose", "-f", infraFile, "ps", "--format", "{{.Name}}\t{{.Status}}", svc).Output()
				if err == nil {
					status := strings.ToLower(string(out))
					if strings.Contains(status, "up") || strings.Contains(status, "running") {
						go exec.Command("docker", "compose", "-f", infraFile, "restart", svc).Run()
						m.infraMsg = fmt.Sprintf("[%s] restart %s", time.Now().Format("15:04:05"), svc)
					} else {
						go exec.Command("docker", "compose", "-f", infraFile, "start", svc).Run()
						m.infraMsg = fmt.Sprintf("[%s] start %s", time.Now().Format("15:04:05"), svc)
					}
				} else {
					go exec.Command("docker", "compose", "-f", infraFile, "start", svc).Run()
					m.infraMsg = fmt.Sprintf("[%s] start %s", time.Now().Format("15:04:05"), svc)
				}
				m.infraMsgTime = time.Now()
				return m, tick()
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		for i := range m.tables {
			m.tables[i].SetWidth(msg.Width - 4)
			m.tables[i].SetHeight(msg.Height - 8)
		}

	case tickResult:
		m.tables[0].SetRows(msg.services)
		m.tables[1].SetRows(msg.plugins)
		m.tables[2].SetRows(msg.gpu)
		m.tables[3].SetRows(msg.sessions)
		m.tables[4].SetRows(msg.tasks)
		// The plan of the work comes from the core of the system: the
		// panel of the terminal and the panel of the web read the same
		// plan, and the console of the system reads it too.
		m.tables[len(m.tables)-2].SetRows(fetchPlan())
		m.tables[len(m.tables)-1].SetRows(fetchLessons())
		m.tables[6].SetRows(msg.infra)
		m.tables[7].SetRows(msg.grafana)
		m.logsLines = msg.logs
		m.infraServiceNames = msg.infraNames
		m.pluginRows = msg.pluginRows
		if m.logsScroll >= len(m.logsLines) {
			m.logsScroll = len(m.logsLines) - 1
		}
		if m.logsScroll < 0 {
			m.logsScroll = 0
		}
		m.loading = false

	case refreshTick:
		cmds = append(cmds, tick())
	}

	activeIdx := m.activeTab
	if activeIdx != 5 {
		var cmd tea.Cmd
		m.tables[activeIdx], cmd = m.tables[activeIdx].Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

// projectVersion reads the version of the project from the package of
// the project.
//
// The panel of the terminal carried a version of the day of its own:
// it said "v2.0.0" on a machine that ran the sixteenth version, and the
// person of the machine read the panel and thought that the machine
// was old. The version is read from the file that holds it, and the
// file is found by walking up from the program — the program may be
// started from anywhere.
func projectVersion() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for i := 0; i < 6; i++ {
		pkg := filepath.Join(dir, "package.json")
		if raw, err := os.ReadFile(pkg); err == nil {
			var parsed struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &parsed) == nil && parsed.Version != "" {
				return "v" + parsed.Version
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func (m model) View() string {
	if m.showWAL {
		return m.walView()
	}
	title := styleTitle.Render("opencode-cockpit " + projectVersion())
	status := ""
	if m.loading {
		status = styleLoading.Render(" ⟳ refreshing...")
	}
	// Isolated circuit indicator
	if isIsolated() {
		title = title + styleCyan.Render(" [ISOLATED]")
	}
	header := fmt.Sprintf("%s%s\n", title, status)

	tabs := make([]string, len(m.tabs))
	for i, t := range m.tabs {
		if i == m.activeTab {
			tabs[i] = styleTabActive.Render(t)
		} else {
			tabs[i] = styleTabInactive.Render(t)
		}
	}
	tabBar := lipgloss.JoinHorizontal(lipgloss.Top, tabs...) + "\n\n"

	var content string
	if m.activeTab == 5 {
		content = m.logsView()
	} else if m.activeTab == 6 {
		content = m.infraView()
	} else if m.activeTab == 1 {
		content = m.pluginsView()
	} else if m.activeTab == len(m.tabs)-3 {
		// The health of the machine: what is wrong with it, and what to
		// run about it.
		content = m.healthView()
	} else {
		content = m.tables[m.activeTab].View()
	}

	var actionBar string
	if m.configMsg != "" && time.Since(m.configMsgTime) < 5*time.Second {
		actionBar += styleYellow.Render(" "+m.configMsg) + " "
	}
	if m.pluginMsg != "" && time.Since(m.pluginMsgTime) < 5*time.Second {
		actionBar += styleGreen.Render(" "+m.pluginMsg) + " "
	}
	globalActions := styleGray.Render(" r:refresh  w:WAL  c:config  m:memory ")
	help := "\n" + globalActions
	if m.activeTab == 6 {
		help += styleGray.Render(" ↑↓:select  s:start  k:stop  x:restart  enter:toggle")
	}
	if m.activeTab == 5 {
		help += styleGray.Render(" ↑↓:scroll")
	}
	if m.activeTab == 1 {
		help += styleGray.Render(" ↑↓:select  e:enable  d:disable")
	}
	if m.activeTab == 7 {
		help += styleGray.Render(" o:open Grafana")
	}
	help += "  q:quit\n"
	if actionBar != "" {
		help = "\n " + actionBar + "\n" + help
	}

	return header + tabBar + content + help
}

func (m model) logsView() string {
	if len(m.logsLines) == 0 {
		return styleGray.Render("  No opencode service logs available.\n  Ensure journalctl is accessible and services are running.\n")
	}

	visibleHeight := m.height - 11
	if visibleHeight < 5 {
		visibleHeight = 5
	}

	start := m.logsScroll
	end := start + visibleHeight
	if end > len(m.logsLines) {
		end = len(m.logsLines)
		start = end - visibleHeight
		if start < 0 {
			start = 0
		}
	}

	var sb strings.Builder
	sb.WriteString(styleGray.Render(fmt.Sprintf("  ── journalctl --user ── [%d/%d] ── tail mode ──\n", m.logsScroll+1, len(m.logsLines))))
	for i := start; i < end; i++ {
		line := m.logsLines[i]
		if i == m.logsScroll && m.activeTab == 5 {
			sb.WriteString(styleCyan.Render("> "))
		} else {
			sb.WriteString("  ")
		}
		sb.WriteString(colorizeLogLine(line))
		sb.WriteString("\n")
	}

	// The percentage of the way through the log.
	//
	// The divisor is the number of lines minus one, because the last
	// line is the end of the range - and with a single line that is
	// zero. A log with one line in it is the normal state of a machine
	// that just started, and the tab crashed on it.
	scrollPct := 0
	if len(m.logsLines) > 1 {
		scrollPct = (m.logsScroll * 100) / (len(m.logsLines) - 1)
	}
	sb.WriteString(styleGray.Render(fmt.Sprintf("  ── %d%% scrolled ──\n", scrollPct)))

	return sb.String()
}

func colorizeLogLine(line string) string {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "error") || strings.Contains(lower, "fail") || strings.Contains(lower, "fatal"):
		return styleRed.Render(line)
	case strings.Contains(lower, "warn") || strings.Contains(lower, "warning"):
		return styleYellow.Render(line)
	case strings.Contains(lower, "start") || strings.Contains(lower, "enabled"):
		return styleGreen.Render(line)
	default:
		return styleGray.Render(line)
	}
}

func (m model) infraView() string {
	if len(m.infraServiceNames) == 0 {
		return styleGray.Render("  No infra services found.\n  Ensure ~/.config/opencode/infra.yml exists and docker compose is available.\n")
	}

	var sb strings.Builder
	sb.WriteString(styleGray.Render(fmt.Sprintf("  ── docker compose -f ~/.config/opencode/infra.yml ──\n")))

	infraFile := filepath.Join(configDir, "infra.yml")
	for i, svc := range m.infraServiceNames {
		prefix := "  "
		style := styleGray
		if i == m.infraSelected {
			prefix = styleCyan.Render("\u25b6 ")
			style = styleCyan
		} else {
			prefix = "  "
		}

		out, err := exec.Command("docker", "compose", "-f", infraFile, "ps", "--format", "{{.Status}}", svc).Output()
		statusStr := "unknown"
		statusStyle := styleGray
		if err == nil {
			statusStr = strings.TrimSpace(string(out))
			lowerS := strings.ToLower(statusStr)
			if strings.Contains(lowerS, "up") || strings.Contains(lowerS, "running") {
				statusStyle = styleGreen
			} else if strings.Contains(lowerS, "exit") || strings.Contains(lowerS, "down") {
				statusStyle = styleRed
			}
		}
		sb.WriteString(fmt.Sprintf("%s%s  %s\n", prefix, style.Render(svc), statusStyle.Render(statusStr)))
	}

	if m.infraMsg != "" && time.Since(m.infraMsgTime) < 10*time.Second {
		sb.WriteString("\n  " + styleYellow.Render(m.infraMsg) + "\n")
	}

	sb.WriteString(styleGray.Render("\n  s:start  k:stop  r:restart  enter:toggle"))

	return sb.String()
}

type tickResult struct {
	services   []table.Row
	plugins    []table.Row
	pluginRows []pluginRowData
	gpu        []table.Row
	sessions   []table.Row
	tasks      []table.Row
	logs       []string
	infra      []table.Row
	infraNames []string
	grafana    []table.Row
}

func tick() tea.Cmd {
	return func() tea.Msg {
		pluginRows := fetchPluginRows()
		return tickResult{
			services:   fetchServices(),
			plugins:    fetchPlugins(),
			pluginRows: pluginRows,
			gpu:        fetchGPU(),
			sessions:   fetchSessions(),
			tasks:      fetchTasks(),
			logs:       fetchLogs(),
			infra:      fetchInfra(),
			infraNames: fetchInfraNames(),
			grafana:    fetchGrafanaStatus(),
		}
	}
}

func fetchServices() []table.Row {
	var rows []table.Row

	out, err := exec.Command("docker", "ps", "--format", "{{.Names}}\t{{.Status}}\t{{.Ports}}").Output()
	if err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, "\t", 3)
			name := parts[0]
			status := ""
			extra := ""
			if len(parts) >= 2 {
				status = parts[1]
			}
			if len(parts) >= 3 {
				extra = parts[2]
			}
			statusStyled := styleGreen.Render("up")
			if strings.Contains(strings.ToLower(status), "exited") || strings.Contains(strings.ToLower(status), "unhealthy") {
				statusStyled = styleRed.Render(status)
			} else if strings.Contains(strings.ToLower(status), "restarting") {
				statusStyled = styleYellow.Render(status)
			}
			rows = append(rows, table.Row{"docker:" + name, statusStyled, extra})
		}
	}

	if runtime.GOOS == "darwin" {
		// macOS: user services live in launchd (com.opencode.* LaunchAgents)
		out, err = exec.Command("launchctl", "list").Output()
		if err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 3 {
					continue
				}
				label := fields[2]
				if !strings.Contains(label, "com.opencode.") {
					continue
				}
				state := "running"
				stateStyled := styleGreen.Render(state)
				if fields[0] == "-" {
					state = "not running"
					stateStyled = styleRed.Render(state)
				}
				rows = append(rows, table.Row{"launchd:" + strings.TrimPrefix(label, "com.opencode."), stateStyled, ""})
			}
		}
	} else {
		out, err = exec.Command("systemctl", "--user", "list-units", "--type=service", "--no-legend").Output()
		if err == nil {
			for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
				fields := strings.Fields(line)
				if len(fields) < 4 {
					continue
				}
				name := fields[0]
				if strings.Contains(name, "opencode") || strings.Contains(name, "chroma") ||
					strings.Contains(name, "webui") ||
					strings.Contains(name, "ollama") || strings.Contains(name, "cockpit") ||
					strings.Contains(name, "searxng") || strings.Contains(name, "qdrant") {
					state := fields[3]
					stateStyled := styleGreen.Render(state)
					if state == "failed" || state == "inactive" {
						stateStyled = styleRed.Render(state)
					} else if state == "activating" {
						stateStyled = styleYellow.Render(state)
					}
					rows = append(rows, table.Row{"systemd:" + name, stateStyled, ""})
				}
			}
		}
	}

	if len(rows) == 0 {
		rows = append(rows, table.Row{"\u2014", "no services detected", "\u2014"})
	}
	return rows
}

type pluginRegistry struct {
	Tiers struct {
		Always      []string                     `json:"always"`
		Conditional map[string]pluginConditional `json:"conditional"`
		OnDemand    []string                     `json:"on_demand"`
	} `json:"tiers"`
}

type pluginConditional struct {
	Enabled    bool     `json:"enabled"`
	Depends    []string `json:"depends"`
	AutoEnable bool     `json:"auto_enable"`
}

// The registry of the project: a list of plugins, each with the channel
// it belongs to.
type currentPluginRegistry struct {
	Plugins []currentPlugin `json:"plugins"`
}

type currentPlugin struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Channel  string `json:"channel"`
	Critical bool   `json:"critical"`
	Note     string `json:"note"`
}

// findPluginRegistry looks for the plugin registry of this project.
//
// The tab may run from the project or from an installed copy, and the
// registry is in the data directory of the project either way. The
// working directory is checked first, because that is where the tab
// runs from.
func findPluginRegistry() string {
	candidates := []string{
		filepath.Join("src", "data", "plugins.json"),
		filepath.Join(configDir, "plugins.json"),
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	// The project can also be found from the home directory.
	home := filepath.Join(homeDir, "Projects", "opencode_initializer", "src", "data", "plugins.json")
	if _, err := os.Stat(home); err == nil {
		return home
	}
	return ""
}

// pluginRows renders the registry: the channel, whether the plugin is
// installed, and whether it is critical.
func (r currentPluginRegistry) pluginRows() []table.Row {
	rows := make([]table.Row, 0, len(r.Plugins))
	for _, plugin := range r.Plugins {
		tier := styleCyan.Render(plugin.Channel)
		if plugin.Channel == "v1" {
			tier = styleGray.Render(plugin.Channel)
		}
		status := styleGreen.Render("installed")
		if !pluginInstalled(plugin.Name) {
			status = styleGray.Render("not installed")
		}
		critical := ""
		if plugin.Critical {
			critical = styleRed.Render("critical")
		} else {
			critical = styleGray.Render(plugin.Version)
		}
		rows = append(rows, table.Row{plugin.Name, tier, status, critical})
	}
	return rows
}

func fetchPluginRows() []pluginRowData {
	var rows []pluginRowData

	pluginPath := filepath.Join(configDir, "plugins.json")
	data, err := os.ReadFile(pluginPath)
	if err != nil {
		return rows
	}

	var reg pluginRegistry
	if err := json.Unmarshal(data, &reg); err != nil {
		return rows
	}

	for _, name := range reg.Tiers.Always {
		rows = append(rows, pluginRowData{name: name, tier: "always", enabled: true})
	}

	for name, cfg := range reg.Tiers.Conditional {
		depsMet, _ := checkPluginDeps(cfg.Depends)
		depsOK := len(depsMet) == len(cfg.Depends)
		enabled := (cfg.Enabled || cfg.AutoEnable) && depsOK
		rows = append(rows, pluginRowData{name: name, tier: "conditional", enabled: enabled})
	}

	for _, name := range reg.Tiers.OnDemand {
		rows = append(rows, pluginRowData{name: name, tier: "on-demand", enabled: true})
	}

	return rows
}

// fetchPlugins reads the plugin registry.
//
// The registry in the project is the source of truth: it says which
// plugin belongs to which channel, and which ones are critical. The tab
// read a configuration file that the current version does not write, so
// it showed "no plugins.json" on a machine that has twenty-two plugins
// configured.
//
// The channel is the thing that matters. A plugin in the channel the
// machine runs works; one in the other channel does not load.
func fetchPlugins() []table.Row {
	var rows []table.Row

	registry := findPluginRegistry()
	if registry == "" {
		rows = append(rows, table.Row{"\u2014", "no plugin registry", "\u2014", "\u2014"})
		return rows
	}
	data, err := os.ReadFile(registry)
	if err != nil {
		rows = append(rows, table.Row{"\u2014", "no plugin registry", "\u2014", "\u2014"})
		return rows
	}

	var current currentPluginRegistry
	if err := json.Unmarshal(data, &current); err == nil && len(current.Plugins) > 0 {
		rows = append(rows, current.pluginRows()...)
		return rows
	}

	var reg pluginRegistry
	if err := json.Unmarshal(data, &reg); err != nil {
		rows = append(rows, table.Row{"\u2014", "invalid json", "\u2014", "\u2014"})
		return rows
	}

	for _, name := range reg.Tiers.Always {
		installed := pluginInstalled(name)
		if installed {
			rows = append(rows, table.Row{name, styleGreen.Render("always"), styleGreen.Render("enabled"), "\u2014"})
		} else {
			rows = append(rows, table.Row{name, styleGray.Render("always"), styleGray.Render("not installed"), "\u2014"})
		}
	}

	type condEntry struct {
		name string
		cfg  pluginConditional
	}
	var condEntries []condEntry
	for name, cfg := range reg.Tiers.Conditional {
		condEntries = append(condEntries, condEntry{name, cfg})
	}
	sort.Slice(condEntries, func(i, j int) bool { return condEntries[i].name < condEntries[j].name })

	for _, ce := range condEntries {
		tier := styleCyan.Render("conditional")
		depsMet, depsMissing := checkPluginDeps(ce.cfg.Depends)
		depsOK := len(depsMet) == len(ce.cfg.Depends)
		var statusStr string
		if ce.cfg.Enabled && depsOK {
			statusStr = styleGreen.Render("enabled")
		} else if ce.cfg.Enabled && !depsOK {
			statusStr = styleYellow.Render("awaiting deps")
		} else if ce.cfg.AutoEnable && depsOK {
			statusStr = styleGreen.Render("auto-enabled")
		} else if ce.cfg.AutoEnable && !depsOK {
			statusStr = styleYellow.Render("awaiting deps (auto)")
		} else {
			statusStr = styleGray.Render("disabled")
		}

		depsInfo := ""
		if len(ce.cfg.Depends) > 0 {
			var parts []string
			for _, d := range ce.cfg.Depends {
				if containsStr(depsMet, d) {
					parts = append(parts, styleGreen.Render("\u2713"+d))
				} else {
					parts = append(parts, styleRed.Render("\u2717"+d))
				}
			}
			for _, d := range depsMissing {
				parts = append(parts, styleRed.Render("\u2717"+d))
			}
			depsInfo = strings.Join(parts, " ")
		}
		rows = append(rows, table.Row{ce.name, tier, statusStr, depsInfo})
	}

	for _, name := range reg.Tiers.OnDemand {
		installed := pluginInstalled(name)
		if installed {
			rows = append(rows, table.Row{name, styleMagenta.Render("on-demand"), styleGreen.Render("available"), "\u2014"})
		} else {
			rows = append(rows, table.Row{name, styleMagenta.Render("on-demand"), styleGray.Render("not installed"), "\u2014"})
		}
	}

	if len(rows) == 0 {
		rows = append(rows, table.Row{"\u2014", "no plugins registered", "\u2014", "\u2014"})
	}
	return rows
}

// pluginInstalled says whether a plugin is really there.
//
// The configuration is the authority: it lists the plugins that are
// loaded, with their versions. The directories are checked afterwards,
// because a plugin that was installed but is not in the configuration is
// not in use.
//
// The directories are the ones the package managers of this machine
// use. The npm prefix is wherever npm says it is - it is not always
// under the home directory - and bun keeps its global packages under
// "install/global", not directly under ".bun".
func pluginInstalled(name string) bool {
	if configuredPlugins()[name] {
		return true
	}

	prefixes := []string{
		filepath.Join(homeDir, ".npm", "node_modules"),
		filepath.Join(homeDir, ".bun", "node_modules"),
		filepath.Join(homeDir, ".bun", "install", "global", "node_modules"),
	}
	if output, err := exec.Command("npm", "config", "get", "prefix").Output(); err == nil {
		prefix := strings.TrimSpace(string(output))
		if prefix != "" {
			prefixes = append(prefixes, filepath.Join(prefix, "lib", "node_modules"))
		}
	}

	for _, prefix := range prefixes {
		if _, err := os.Stat(filepath.Join(prefix, name)); err == nil {
			return true
		}
	}
	return false
}

// configuredPlugins reads the plugins that the configuration loads.
//
// The names are stripped of their version, because the registry names a
// plugin without one and the configuration with one.
func configuredPlugins() map[string]bool {
	plugins := make(map[string]bool)
	path := filepath.Join(configDir, "opencode.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return plugins
	}
	for _, entry := range parsePluginNames(data) {
		name := entry
		if at := strings.LastIndex(name, "@"); at > 0 {
			name = name[:at]
		}
		plugins[name] = true
	}
	return plugins
}

// parsePluginNames reads the names of the plugins out of the
// configuration of the agent.
//
// The configuration is JSON with comments, and the comments are taken
// out before the JSON is read. The function is separate from the
// reader of the file on purpose: the file is read from the machine, and
// the machine can hold anything — so the reading is fuzzed, and the
// fuzzing is a test of the project that runs on every commit.
func parsePluginNames(data []byte) []string {
	stripped := make([]byte, 0, len(data))
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "//") {
			continue
		}
		stripped = append(stripped, line...)
		stripped = append(stripped, '\n')
	}
	var config struct {
		Plugin []string `json:"plugin"`
	}
	if err := json.Unmarshal(stripped, &config); err != nil {
		return nil
	}
	names := make([]string, 0, len(config.Plugin))
	for _, entry := range config.Plugin {
		names = append(names, entry)
	}
	return names
}

func checkPluginDeps(deps []string) (met, missing []string) {
	for _, d := range deps {
		ok := false
		switch d {
		case "docker":
			_, err := exec.LookPath("docker")
			ok = (err == nil)
		case "postgresql":
			out, err := exec.Command("docker", "ps", "--format", "{{.Names}}").Output()
			ok = (err == nil && strings.Contains(string(out), "opencode-postgres"))
		case "qdrant":
			out, err := exec.Command("docker", "ps", "--format", "{{.Names}}").Output()
			ok = (err == nil && strings.Contains(string(out), "opencode-qdrant"))
		case "redis":
			out, err := exec.Command("docker", "ps", "--format", "{{.Names}}").Output()
			ok = (err == nil && strings.Contains(string(out), "opencode-redis"))
		case "daytona_daemon":
			_, err := exec.LookPath("daytona")
			ok = (err == nil)
		case "git_worktree":
			_, err := os.Stat(filepath.Join(homeDir, ".git", "worktrees"))
			ok = (err == nil)
		case "zellij":
			_, err := exec.LookPath("zellij")
			ok = (err == nil)
		case "goal_mode":
			ok = true
		default:
			_, err := exec.LookPath(d)
			ok = (err == nil)
		}
		if ok {
			met = append(met, d)
		} else {
			missing = append(missing, d)
		}
	}
	return
}

type gpuInfo struct {
	name     string
	temp     string
	util     string
	memUsed  string
	memTotal string
}

func fetchGPU() []table.Row {
	var rows []table.Row

	out, err := exec.Command("nvidia-smi",
		"--query-gpu=name,temperature.gpu,utilization.gpu,memory.used,memory.total",
		"--format=csv,noheader").Output()
	if err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, ", ", 5)
			if len(parts) < 5 {
				continue
			}
			g := gpuInfo{
				name:     strings.TrimSpace(parts[0]),
				temp:     strings.TrimSpace(parts[1]),
				util:     strings.TrimSpace(parts[2]),
				memUsed:  strings.TrimSpace(parts[3]),
				memTotal: strings.TrimSpace(parts[4]),
			}

			vramBar := renderVRAMBar(parseMemMiB(g.memUsed), parseMemMiB(g.memTotal))

			info := fmt.Sprintf("temp:%s util:%s", g.temp, g.util)
			rows = append(rows, table.Row{
				"GPU:" + g.name,
				info,
				vramBar,
			})
		}
	}

	out, err = exec.Command("ollama", "list").Output()
	if err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		for i := 1; i < len(lines); i++ {
			line := strings.TrimSpace(lines[i])
			if line == "" {
				continue
			}
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				name := fields[0]
				size := ""
				if len(fields) >= 3 {
					size = fields[len(fields)-2]
				} else {
					size = fields[len(fields)-1]
				}
				rows = append(rows, table.Row{
					"Ollama:" + name,
					fmt.Sprintf("size:%s", size),
					"",
				})
			}
		}
	}

	out, err = exec.Command("docker", "system", "df", "-v").Output()
	if err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(out)))
		inVolumes := false
		volumeCount := 0
		volumeSize := int64(0)
		orphaned := 0
		sawVolume := false
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "Local Volumes space usage:") {
				inVolumes = true
				continue
			}
			if !inVolumes {
				continue
			}
			if strings.TrimSpace(line) == "" {
				// A blank line ends the section - but the blank line
				// right after the heading is part of it, and treating it
				// as the end meant the section was never read at all.
				if sawVolume {
					inVolumes = false
				}
				continue
			}
			fields := strings.Fields(line)
			if len(fields) < 3 {
				continue
			}
			name := fields[0]
			links := fields[1]
			size := fields[len(fields)-1]
			// The header row of the section - "VOLUME NAME LINKS SIZE" -
			// is not a volume.
			if strings.EqualFold(name, "VOLUME") || strings.EqualFold(links, "LINKS") {
				continue
			}
			sawVolume = true

			// A volume nobody uses is not information; it is the state of
			// a machine that has been running for a while. The list of
			// them is long and it says nothing, so the tab shows how many
			// there are and how much they take, and the volumes that are
			// in use.
			if links == "0" {
				orphaned++
				if bytes, ok := parseDockerSize(size); ok {
					volumeSize += bytes
				}
				continue
			}
			volumeCount++
			rows = append(rows, table.Row{
				"Volume:" + name,
				fmt.Sprintf("disk:%s", size),
				fmt.Sprintf("links:%s", links),
			})
		}
		if orphaned > 0 {
			rows = append(rows, table.Row{
				fmt.Sprintf("%d unused volume(s)", orphaned),
				fmt.Sprintf("disk:%.1fMB", float64(volumeSize)/1048576),
				"docker volume prune reclaims these",
			})
		}
	}

	if len(rows) == 0 {
		rows = append(rows, table.Row{"\u2014", "no GPU / no models", "\u2014"})
	}
	return rows
}

// parseDockerSize reads a size the way Docker prints it.
func parseDockerSize(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	multiplier := int64(1)
	switch {
	case strings.HasSuffix(s, "TB"):
		multiplier = 1 << 40
	case strings.HasSuffix(s, "GB"):
		multiplier = 1 << 30
	case strings.HasSuffix(s, "MB"):
		multiplier = 1 << 20
	case strings.HasSuffix(s, "kB"):
		multiplier = 1 << 10
	}
	number := strings.TrimRight(s, "TBGMkB")
	value, err := strconv.ParseFloat(strings.TrimSpace(number), 64)
	if err != nil {
		return 0, false
	}
	return int64(value * float64(multiplier)), true
}

func parseMemMiB(s string) int {
	s = strings.TrimSuffix(strings.TrimSpace(s), " MiB")
	s = strings.TrimSuffix(s, " GiB")
	val, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return val
}

func renderVRAMBar(used, total int) string {
	if total <= 0 {
		return ""
	}
	barWidth := 20
	ratio := float64(used) / float64(total)
	filled := int(ratio * float64(barWidth))
	if filled > barWidth {
		filled = barWidth
	}
	if filled < 0 {
		filled = 0
	}

	barColor := lipgloss.Color("42")
	if ratio > 0.9 {
		barColor = lipgloss.Color("196")
	} else if ratio > 0.7 {
		barColor = lipgloss.Color("220")
	}

	filledBlock := lipgloss.NewStyle().Foreground(barColor).Render(strings.Repeat("\u2588", filled))
	emptyBlock := styleGray.Render(strings.Repeat("\u2591", barWidth-filled))
	pct := fmt.Sprintf(" %.0f%%", ratio*100)

	return fmt.Sprintf("%d/%d MiB %s%s%s", used, total, filledBlock, emptyBlock, pct)
}

type sessionInfo struct {
	path    string
	name    string
	project string
	status  string
	mtime   time.Time
	entries int
}

// fetchSessions reads the sessions from the token tracker.
//
// The tracker writes one record per session: the title, the directory
// the work happened in, and the time. It is where the sessions are on
// this version of OpenCode - the directory the older versions used is
// not there - and it is the same source "dev trace" reads, so the tab
// and the report agree.
func fetchSessions() []table.Row {
	var rows []table.Row

	sessions, err := readTrackerSessions()
	if err != nil {
		rows = append(rows, table.Row{"\u2014", "no sessions recorded", "\u2014", "\u2014"})
		return rows
	}
	if len(sessions) == 0 {
		rows = append(rows, table.Row{"\u2014", "no sessions recorded", "\u2014", "\u2014"})
		return rows
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].mtime.After(sessions[j].mtime)
	})
	if len(sessions) > 50 {
		sessions = sessions[:50]
	}

	for _, s := range sessions {
		age := formatAge(s.mtime)
		name := s.name
		if len(name) > 34 {
			name = name[:33] + "\u2026"
		}
		project := s.project
		if len(project) > 28 {
			project = project[:27] + "\u2026"
		}
		rows = append(rows, table.Row{
			name,
			project,
			styleGray.Render(age),
			"",
		})
	}
	return rows
}

// readTrackerSessions reads the session records of the token tracker.
func readTrackerSessions() ([]sessionInfo, error) {
	path := filepath.Join(configDir, "logs", "token-tracker", "sessions.jsonl")
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var sessions []sessionInfo
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		id, _ := record["sessionId"].(string)
		if id == "" {
			continue
		}
		title, _ := record["title"].(string)
		directory, _ := record["directory"].(string)
		stamp, _ := record["_ts"].(float64)

		si := sessionInfo{
			name:  title,
			mtime: time.UnixMilli(int64(stamp)),
		}
		if si.name == "" {
			si.name = id
		}
		si.project = filepath.Base(directory)
		if si.project == "." || si.project == string(filepath.Separator) {
			si.project = ""
		}
		sessions = append(sessions, si)
	}
	return sessions, nil
}

func detectSessionProject(sessPath string) string {
	statePath := filepath.Join(sessPath, "state.json")
	data, err := os.ReadFile(statePath)
	if err != nil {
		metaPath := filepath.Join(sessPath, "metadata.json")
		data, err = os.ReadFile(metaPath)
		if err != nil {
			return "\u2014"
		}
	}
	var meta struct {
		Project string `json:"project"`
		Title   string `json:"title"`
		CWD     string `json:"cwd"`
	}
	if json.Unmarshal(data, &meta) == nil {
		if meta.Project != "" {
			return meta.Project
		}
		if meta.Title != "" {
			return meta.Title
		}
		if meta.CWD != "" {
			return filepath.Base(meta.CWD)
		}
	}
	return "\u2014"
}

func detectSessionStatus(sessPath string) string {
	statusPath := filepath.Join(sessPath, "status.json")
	data, err := os.ReadFile(statusPath)
	if err != nil {
		statePath := filepath.Join(sessPath, "state.json")
		data, err = os.ReadFile(statePath)
		if err != nil {
			now := time.Now()
			info, err := os.Stat(sessPath)
			if err == nil && now.Sub(info.ModTime()) > 24*time.Hour {
				return "idle"
			}
			return "active"
		}
	}
	var st struct {
		Status string `json:"status"`
		Active bool   `json:"active"`
	}
	if json.Unmarshal(data, &st) == nil {
		if st.Status != "" {
			return st.Status
		}
		if st.Active {
			return "active"
		}
	}
	return "active"
}

func countSessionEntries(sessPath string) int {
	memDir := filepath.Join(sessPath, "memories")
	entries, err := os.ReadDir(memDir)
	if err != nil {
		memFile := filepath.Join(sessPath, "memory.json")
		data, err := os.ReadFile(memFile)
		if err != nil {
			return 0
		}
		var mem struct {
			Entries []interface{} `json:"entries"`
		}
		if json.Unmarshal(data, &mem) == nil {
			return len(mem.Entries)
		}
		return 0
	}
	count := 0
	for _, e := range entries {
		if !e.IsDir() {
			count++
		}
	}
	return count
}

func formatAge(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("Jan 2")
	}
}

func containsStr(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func isIsolated() bool {
	configFile := filepath.Join(homeDir, ".config", "opencode-setup", "setup.conf")
	data, err := os.ReadFile(configFile)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "ISOLATED_CIRCUIT=") {
			val := strings.TrimPrefix(line, "ISOLATED_CIRCUIT=")
			val = strings.Trim(val, `"'`)
			return val == "true" || val == "1" || val == "yes" || val == "on" || val == "enabled"
		}
	}
	return false
}

// syncMemory sends the memory of the machine to the cluster.
//
// The core of the system does the work: the panel asks the core to
// push the memory, and the core knows the protocol of the cluster. The
// panel does not talk to the cluster itself — a second way to change
// the memory of the machine is a second way that does not check
// anything.
func (m model) syncMemory() string {
	binary := filepath.Join(projectRoot(), "core", "bin", "aipdlc")
	if _, err := os.Stat(binary); err != nil {
		return "the core of the system is not built"
	}

	command := exec.Command(binary, "sync", "--direction", "push")
	command.Dir = projectRoot()
	command.Env = coreEnv()
	output, err := command.CombinedOutput()
	if err != nil {
		return "the memory did not reach the cluster: " + strings.TrimSpace(string(output))
	}
	return "the memory of the machine was sent to the cluster"
}

// fetchLessons reads the lessons of the machine from the registry.
//
// The lessons that a person confirmed and the lessons that wait for a
// person are told apart: a candidate is a guess, and the person of the
// machine has to see which of the two they are looking at.
func fetchLessons() []table.Row {
	var rows []table.Row

	root := projectRoot()
	for _, item := range []struct {
		file  string
		state string
	}{
		{"entries.jsonl", "confirmed"},
		{"candidates.jsonl", "candidate"},
	} {
		raw, err := os.ReadFile(filepath.Join(root, "knowledge", item.file))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var lesson struct {
				Title      string `json:"title"`
				ApprovedBy string `json:"approved_by"`
				ProposedBy string `json:"proposed_by"`
			}
			if err := json.Unmarshal([]byte(line), &lesson); err != nil {
				continue
			}
			who := lesson.ApprovedBy
			if who == "" {
				who = lesson.ProposedBy
			}
			rows = append(rows, table.Row{item.state, lesson.Title, who})
		}
	}
	return rows
}

// coreEnv is the environment of the core of the system.
//
// The environment of the machine says where the cluster is, and the core
// reads it: the panel of the terminal does not know the cluster better
// than the panel of the web, and the plan of both places holds the work
// of both places.
func coreEnv() []string {
	env := os.Environ()
	set := func(name, value string) {
		for i, entry := range env {
			if strings.HasPrefix(entry, name+"=") {
				env[i] = name + "=" + value
				return
			}
		}
		env = append(env, name+"="+value)
	}
	if os.Getenv("AIPDLC_KUBECTL") == "" {
		set("AIPDLC_KUBECTL", "kubectl")
	}
	if os.Getenv("AIPDLC_NAMESPACE") == "" {
		set("AIPDLC_NAMESPACE", "aipdlc")
	}
	return env
}

// fetchPlan reads the plan of the work from the core of the system.
//
// The core is the one program that builds the plan: the panel of the
// web asks it, the console asks it, and the panel of the terminal asks
// it. The plan of the terminal and the plan of the web cannot differ,
// because they are the same plan.
//
// The core may not be built yet — the machine is being installed. The
// panel says that it does not know the plan, and it does not make one
// up.
func fetchPlan() []table.Row {
	var rows []table.Row

	binary := filepath.Join(projectRoot(), "core", "bin", "aipdlc")
	if _, err := os.Stat(binary); err != nil {
		return []table.Row{table.Row{"—", "", "", "the core of the system is not built"}}
	}

	command := exec.Command(binary, "plan", "--json")
	command.Dir = projectRoot()
	command.Env = coreEnv()
	output, err := command.Output()
	if err != nil {
		return []table.Row{table.Row{"—", "", "", "the plan cannot be read"}}
	}

	var plan struct {
		Positions []struct {
			Task struct {
				ID       string `json:"id"`
				Title    string `json:"title"`
				Priority int    `json:"priority"`
			} `json:"task"`
			WaitingFor []string `json:"waiting_for"`
			Blocked    bool     `json:"blocked"`
			Forecast   int      `json:"forecast_seconds"`
			Known      bool     `json:"known"`
		} `json:"positions"`
	}
	if err := json.Unmarshal(output, &plan); err != nil {
		return []table.Row{table.Row{"—", "", "", "the plan cannot be read"}}
	}

	for _, position := range plan.Positions {
		wall := ""
		if len(position.WaitingFor) > 0 {
			wall = strings.Join(position.WaitingFor, ", ")
		}
		forecast := "no history"
		if position.Known {
			forecast = fmt.Sprintf("%dm %ds", position.Forecast/60, position.Forecast%60)
		}
		rows = append(rows, table.Row{
			position.Task.ID,
			fmt.Sprintf("%d", position.Task.Priority),
			wall,
			forecast,
			position.Task.Title,
		})
	}
	return rows
}

func fetchTasks() []table.Row {
	var rows []table.Row

	pluginPath := filepath.Join(configDir, "plugins.json")
	data, err := os.ReadFile(pluginPath)
	hasOrchestrator := false
	if err == nil {
		var reg pluginRegistry
		if json.Unmarshal(data, &reg) == nil {
			for _, name := range reg.Tiers.Always {
				if strings.Contains(name, "orchestrator") {
					hasOrchestrator = true
					break
				}
			}
			if !hasOrchestrator {
				for name, cfg := range reg.Tiers.Conditional {
					if strings.Contains(name, "orchestrator") && cfg.Enabled {
						hasOrchestrator = true
						break
					}
				}
			}
		}
	}

	taskPaths := []string{
		".swarm/plan.json",
		filepath.Join(configDir, "tasks.json"),
		filepath.Join(configDir, "plan.json"),
	}

	var taskFile string
	for _, p := range taskPaths {
		if _, err := os.Stat(p); err == nil {
			taskFile = p
			break
		}
	}

	if taskFile != "" {
		taskData, err := os.ReadFile(taskFile)
		if err == nil {
			var plan struct {
				Phases []struct {
					Name  string `json:"name"`
					Tasks []struct {
						ID          string `json:"id"`
						Description string `json:"description"`
						Status      string `json:"status"`
						Size        string `json:"size"`
					} `json:"tasks"`
				} `json:"phases"`
			}
			if json.Unmarshal(taskData, &plan) == nil {
				for _, phase := range plan.Phases {
					for _, task := range phase.Tasks {
						statusStyled := styleGray.Render(task.Status)
						switch task.Status {
						case "completed", "done":
							statusStyled = styleGreen.Render(task.Status)
						case "in_progress", "in-progress":
							statusStyled = styleYellow.Render(task.Status)
						case "blocked":
							statusStyled = styleRed.Render(task.Status)
						}

						priority := task.Size
						if priority == "" {
							priority = "\u2014"
						}

						agent := "\u2014"
						if hasOrchestrator {
							agent = "orchestrator"
						}

						rows = append(rows, table.Row{
							fmt.Sprintf("%s: %s", task.ID, task.Description),
							statusStyled,
							priority,
							agent,
						})
					}
				}
			}
		}
	}

	if len(rows) == 0 {
		if !hasOrchestrator {
			rows = append(rows, table.Row{"\u2014", "No task tracker configured", "\u2014", "\u2014"})
		} else {
			rows = append(rows, table.Row{"\u2014", "No tasks found", "\u2014", "\u2014"})
		}
	}

	return rows
}

func fetchLogs() []string {
	var lines []string

	// The log of OpenCode itself.
	//
	// The journal holds what the services wrote, but OpenCode writes its
	// own log to a file, and that file is where the record of what the
	// agent did is. A tab that shows only the journal shows a machine
	// that looks idle.
	opencodeLog := filepath.Join(
		filepath.Join(homeDir, ".local", "share", "opencode", "log"),
		"opencode.log",
	)
	if file, err := os.Open(opencodeLog); err == nil {
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 1024*1024), 4*1024*1024)
		// The last lines are the interesting ones.
		var tail []string
		for scanner.Scan() {
			line := scanner.Text()
			if strings.TrimSpace(line) == "" {
				continue
			}
			tail = append(tail, line)
			if len(tail) > 40 {
				tail = tail[1:]
			}
		}
		file.Close()
		if len(tail) > 0 {
			lines = append(lines, "── opencode.log ──")
			lines = append(lines, tail...)
		}
	}

	serviceUnits := []string{"chromadb", "open-webui", "ollama", "cockpit", "searxng", "qdrant"}
	args := []string{"--user", "--no-pager", "-n", "30"}
	for _, u := range serviceUnits {
		args = append(args, "-u", u)
	}

	out, err := exec.Command("journalctl", args...).Output()
	if err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(out)))
		for scanner.Scan() {
			line := scanner.Text()
			if strings.TrimSpace(line) != "" {
				lines = append(lines, line)
			}
		}
	}

	if len(lines) == 0 {
		lines = append(lines, "No log entries for opencode services")
	}

	return lines
}

func fetchInfraNames() []string {
	infraFile := filepath.Join(configDir, "infra.yml")
	if _, err := os.Stat(infraFile); os.IsNotExist(err) {
		return nil
	}

	out, err := exec.Command("docker", "compose", "-f", infraFile, "ps", "--format", "{{.Name}}").Output()
	if err != nil {
		return nil
	}

	var names []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			names = append(names, strings.TrimSpace(line))
		}
	}
	return names
}

func readSetupConfigValue(key string) string {
	configFile := filepath.Join(homeDir, ".config", "opencode-setup", "setup.conf")
	data, err := os.ReadFile(configFile)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+"=") {
			val := strings.TrimPrefix(line, key+"=")
			return val
		}
	}
	return ""
}

func fetchGrafanaStatus() []table.Row {
	var rows []table.Row
	grafanaPort := readSetupConfigValue("GRAFANA_PORT")
	if grafanaPort == "" {
		grafanaPort = "3001"
	}
	promPort := readSetupConfigValue("PROMETHEUS_PORT")
	if promPort == "" {
		promPort = "9090"
	}

	grafanaURL := "http://localhost:" + grafanaPort
	rows = append(rows, table.Row{"Grafana", "", grafanaURL, "Press 'o' to open"})
	rows = append(rows, table.Row{"Dashboard: Infrastructure", "opencode-infra", grafanaURL + "/d/opencode-infra", "Press 'o'"})
	rows = append(rows, table.Row{"Dashboard: Agent Perf", "opencode-tokens", grafanaURL + "/d/opencode-tokens", "Press 'o'"})
	rows = append(rows, table.Row{"Prometheus", "", "http://localhost:" + promPort, "Press 'o'"})
	return rows
}

func fetchInfra() []table.Row {
	var rows []table.Row

	infraFile := filepath.Join(configDir, "infra.yml")
	if _, err := os.Stat(infraFile); os.IsNotExist(err) {
		rows = append(rows, table.Row{"\u2014", "infra.yml not found", "\u2014"})
		return rows
	}

	out, err := exec.Command("docker", "compose", "-f", infraFile, "ps", "--format", "{{.Name}}\t{{.Status}}\t{{.Ports}}").Output()
	if err != nil {
		rows = append(rows, table.Row{"\u2014", "docker compose unavailable", strconv.Itoa(0)})
		return rows
	}

	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		name := parts[0]
		status := ""
		ports := ""
		if len(parts) >= 2 {
			status = parts[1]
		}
		if len(parts) >= 3 {
			ports = parts[2]
		}

		statusStyled := styleGreen.Render(status)
		lowerS := strings.ToLower(status)
		if strings.Contains(lowerS, "exit") || strings.Contains(lowerS, "down") || strings.Contains(lowerS, "unhealthy") {
			statusStyled = styleRed.Render(status)
		} else if strings.Contains(lowerS, "restarting") {
			statusStyled = styleYellow.Render(status)
		}

		rows = append(rows, table.Row{name, statusStyled, ports})
	}

	if len(rows) == 0 {
		rows = append(rows, table.Row{"\u2014", "no infra services running", "\u2014"})
	}

	return rows
}

func (m *model) fetchWAL() string {
	walMdPath := filepath.Join(homeDir, ".cache", "opencode-setup", "wal.md")
	walJsonlPath := filepath.Join(homeDir, ".cache", "opencode", "wal.jsonl")

	var sb strings.Builder
	sb.WriteString("=== Setup WAL (wal.md) ===\n")
	if data, err := os.ReadFile(walMdPath); err == nil {
		sb.Write(data)
		sb.WriteString("\n")
	} else {
		sb.WriteString("Setup WAL not found: ")
		sb.WriteString(walMdPath)
		sb.WriteString("\n")
	}

	sb.WriteString("\n=== Agent WAL (wal.jsonl) ===\n")
	if data, err := os.ReadFile(walJsonlPath); err == nil {
		tailLines := strings.Split(strings.TrimSpace(string(data)), "\n")
		start := 0
		if len(tailLines) > 40 {
			start = len(tailLines) - 40
		}
		for _, line := range tailLines[start:] {
			sb.WriteString(line)
			sb.WriteString("\n")
		}
	} else {
		sb.WriteString("Agent WAL not found: ")
		sb.WriteString(walJsonlPath)
		sb.WriteString("\n")
	}

	return sb.String()
}

func (m model) walView() string {
	var sb strings.Builder
	sb.WriteString(styleTitle.Render("  WAL — Write-Ahead Log"))
	sb.WriteString(styleGray.Render("  q/esc:back  ↑↓:scroll\n\n"))

	if m.walContent == "" {
		sb.WriteString(styleGray.Render("  No WAL content available.\n"))
		return sb.String()
	}

	lines := strings.Split(m.walContent, "\n")
	visibleHeight := m.height - 5
	if visibleHeight < 5 {
		visibleHeight = 5
	}

	start := m.walScroll
	end := start + visibleHeight
	if end > len(lines) {
		end = len(lines)
		start = end - visibleHeight
		if start < 0 {
			start = 0
		}
	}

	for i := start; i < end; i++ {
		prefix := "  "
		if i == m.walScroll {
			prefix = styleCyan.Render("> ")
		}
		sb.WriteString(prefix + colorizeLogLine(lines[i]) + "\n")
	}

	scrollPct := 0
	if len(lines) > 1 {
		scrollPct = (m.walScroll * 100) / (len(lines) - 1)
	}
	sb.WriteString(styleGray.Render(fmt.Sprintf("\n  ── %d%% scrolled  q/esc:back ──\n", scrollPct)))

	return sb.String()
}

// healthView shows what is wrong with the machine and what to run about
// it.
//
// The panel of the terminal showed the state of the machine and never
// said what was wrong with it: the person of the machine had to open
// the panel of the web and read the diagnostics there. The question
// "what is wrong and what do I run about it" is asked of the terminal
// as often as of the panel of the web.
//
// The diagnostics are read from the program of the diagnostics of the
// project, and the program prints the problems and the commands that
// fix them.
func (m model) healthView() string {
	// The table of the health is the third from the end: the plan and
	// the lessons came after it.
	rows := m.tables[len(m.tables)-3]

	if len(rows.Rows()) > 0 {
		return rows.View()
	}

	out, err := exec.Command("bash", filepath.Join(projectRoot(), "scripts", "machine-problems.sh")).Output()
	if err != nil {
		return styleGray.Render(" The diagnostics of the machine could not be run.")
	}

	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	kept := []table.Row{}
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// The line carries the three things: what is wrong, why, and
		// what to run. They are separated by the pipe.
		parts := strings.SplitN(line, "|", 3)
		for len(parts) < 3 {
			parts = append(parts, "")
		}
		kept = append(kept, table.Row{
			strings.TrimSpace(parts[0]),
			strings.TrimSpace(parts[1]),
			strings.TrimSpace(parts[2]),
		})
	}
	if len(kept) == 0 {
		return styleGreen.Render(" The machine is whole — nothing needs attention.")
	}

	r := table.New(
		table.WithColumns([]table.Column{
			{Title: "What", Width: 52},
			{Title: "Why", Width: 44},
			{Title: "Run", Width: 34},
		}),
		table.WithRows(kept),
		table.WithFocused(true),
		table.WithHeight(m.height-8),
	)
	return r.View()
}

// projectRoot finds the directory of the project.
//
// The program may be started from anywhere, and the diagnostics of the
// machine are in the project: the program walks up from the working
// directory until it finds the file of the package of the project.
func projectRoot() string {
	// The tree of the project is found from the place the panel was
	// started in, from the place the panel itself lives, and from the
	// place the person named.
	//
	// The panel is often started from another directory — from the home
	// of the person, or from the directory of a temporary file — and the
	// tree of the project is where the panel was built, not where it
	// was started. The person may also name the tree: the machine
	// writes the place of the tree into its own configuration.
	// The person may name the tree, and the configuration of the
	// machine keeps the name: the machine wrote it there when it built
	// the panel.
	for _, named := range []string{
		os.Getenv("OPENCODE_PROJECT_DIR"),
		configValue("PROJECT_DIR"),
	} {
		if named == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(named, "package.json")); err == nil {
			return named
		}
	}
	//
	// The panel is often started from another directory — from the
	// home of the person, or from the directory of a temporary file —
	// and the tree of the project is where the panel was built, not
	// where it was started.
	for _, start := range []string{workingDirectory(), programDirectory()} {
		if start == "" {
			continue
		}
		dir := start
		for i := 0; i < 6; i++ {
			if _, err := os.Stat(filepath.Join(dir, "package.json")); err == nil {
				return dir
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "."
}

// configValue reads one value out of the configuration of the machine.
//
// The configuration of the machine is a file of lines of the form
// NAME=value. The panel reads it for the places it needs — the tree of
// the project, the ports of the services — and it reads nothing else.
func configValue(name string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(home, ".config", "opencode-setup", "setup.conf")
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, name+"=") {
			continue
		}
		return strings.Trim(strings.TrimPrefix(line, name+"="), "\"'")
	}
	return ""
}

// workingDirectory is the directory the panel was started in.
func workingDirectory() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	return dir
}

// programDirectory is the directory the program of the panel lives in.
func programDirectory() string {
	executable, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(executable)
}

func (m model) pluginsView() string {
	if len(m.pluginRows) == 0 {
		return m.tables[1].View()
	}

	rows := make([]table.Row, len(m.pluginRows))
	for i, pr := range m.pluginRows {
		statusStr := styleGray.Render("disabled")
		if pr.enabled {
			statusStr = styleGreen.Render("enabled")
		}
		prefix := ""
		if i == m.pluginSel {
			prefix = styleCyan.Render("\u25b6 ")
		}
		rows[i] = table.Row{prefix + pr.name, pr.tier, statusStr}
	}

	m.tables[1].SetRows(rows)
	return m.tables[1].View()
}

func (m *model) togglePlugin(name string, enable bool) {
	pluginPath := filepath.Join(configDir, "plugins.json")
	data, err := os.ReadFile(pluginPath)
	if err != nil {
		return
	}

	var reg pluginRegistry
	if err := json.Unmarshal(data, &reg); err != nil {
		return
	}

	for i, n := range reg.Tiers.Always {
		if n == name {
			if enable {
				_ = i
			}
			break
		}
	}

	if cfg, ok := reg.Tiers.Conditional[name]; ok {
		cfg.Enabled = enable
		if enable {
			cfg.AutoEnable = false
		}
		reg.Tiers.Conditional[name] = cfg
		updated, _ := json.MarshalIndent(reg, "", "  ")
		os.WriteFile(pluginPath, updated, 0644)
		return
	}

	for i, n := range reg.Tiers.OnDemand {
		if n == name {
			if !enable {
				reg.Tiers.OnDemand = append(reg.Tiers.OnDemand[:i], reg.Tiers.OnDemand[i+1:]...)
			}
			updated, _ := json.MarshalIndent(reg, "", "  ")
			os.WriteFile(pluginPath, updated, 0644)
			return
		}
	}

	updated, _ := json.MarshalIndent(reg, "", "  ")
	os.WriteFile(pluginPath, updated, 0644)
}

func newTable(cols []table.Column) table.Model {
	t := table.New(
		table.WithColumns(cols),
		table.WithFocused(false),
		table.WithHeight(20),
	)
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(true)
	s.Selected = s.Selected.Foreground(lipgloss.Color("99"))
	t.SetStyles(s)
	return t
}

func main() {
	// The tab of the health is the last one, so that the numbers of the
	// other tabs do not move.
	//
	// The panel of the terminal showed the state of the machine and
	// never said what was wrong with it: the person of the machine had
	// to open the panel of the web and read the diagnostics there. The
	// question "what is wrong and what do I run about it" is asked of
	// the terminal as often as of the panel of the web.
	//
	// The tab of the plan is the last one: the tabs before it keep
	// their numbers, and the person of the machine who learned them
	// does not learn them again.
	tabs := []string{"Services", "Plugins", "GPU", "Sessions", "Tasks", "Logs", "Infra", "Grafana", "Health", "Plan", "Lessons"}

	svcCols := []table.Column{
		{Title: "Name", Width: 35},
		{Title: "Status", Width: 30},
		{Title: "Extra", Width: 40},
	}
	plugCols := []table.Column{
		{Title: "Plugin", Width: 30},
		{Title: "Tier", Width: 15},
		{Title: "Status", Width: 22},
		{Title: "Dependencies", Width: 40},
	}
	gpuCols := []table.Column{
		{Title: "GPU / Model", Width: 40},
		{Title: "Info", Width: 20},
		{Title: "Memory", Width: 50},
	}
	sessCols := []table.Column{
		{Title: "Session", Width: 30},
		{Title: "Project", Width: 25},
		{Title: "Status", Width: 25},
		{Title: "Memory", Width: 20},
	}
	taskCols := []table.Column{
		{Title: "Task", Width: 50},
		{Title: "Status", Width: 20},
		{Title: "Priority", Width: 15},
		{Title: "Agent", Width: 20},
	}
	logsCols := []table.Column{
		{Title: "Logs", Width: 110},
	}
	planCols := []table.Column{
		{Title: "Task", Width: 40},
		{Title: "Priority", Width: 12},
		{Title: "Wall", Width: 24},
		{Title: "Forecast", Width: 16},
		{Title: "What", Width: 50},
	}
	infraCols := []table.Column{
		{Title: "Service", Width: 40},
		{Title: "Status", Width: 35},
		{Title: "Ports", Width: 35},
	}
	grafanaCols := []table.Column{
		{Title: "Name", Width: 30},
		{Title: "UID", Width: 20},
		{Title: "URL", Width: 40},
		{Title: "Action", Width: 20},
	}

	lessonCols := []table.Column{
		{Title: "State", Width: 12},
		{Title: "Lesson", Width: 62},
		{Title: "Who", Width: 22},
	}
	healthCols := []table.Column{
		{Title: "What", Width: 52},
		{Title: "Why", Width: 44},
		{Title: "Run", Width: 34},
	}

	tables := []table.Model{
		newTable(svcCols),
		newTable(plugCols),
		newTable(gpuCols),
		newTable(sessCols),
		newTable(taskCols),
		newTable(logsCols),
		newTable(infraCols),
		newTable(grafanaCols),
		newTable(healthCols),
		newTable(planCols),
		newTable(lessonCols),
	}

	m := model{
		tabs:      tabs,
		activeTab: 0,
		tables:    tables,
	}

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "cockpit error: %v\n", err)
		os.Exit(1)
	}
}
