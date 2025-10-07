package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/guptarohit/asciigraph"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

const (
	historySize     = 120 // 120 seconds of history
	updateInterval  = time.Second
	graphHeight     = 8
	maxProcessCount = 20
)

type sortColumn int

const (
	sortByCPU sortColumn = iota
	sortByMem
	sortByPID
	sortByName
)

type tabView int

const (
	tabOverview tabView = iota
	tabProcesses
	tabNetwork
)

// Metrics holds current and historical system metrics
type metrics struct {
	cpuPercent    float64
	memPercent    float64
	memUsedGB     float64
	memTotalGB    float64
	diskReadBps   uint64
	diskWriteBps  uint64
	cpuHistory    []float64
	memHistory    []float64
	diskIOHistory []float64
}

// Process info for the table
type processInfo struct {
	PID        int32
	Name       string
	CPUPerc    float64
	MemPerc    float32
	Username   string
	NumThreads int32
	Status     []string
	Cmdline    string
	Cwd        string
	CreateTime int64
}

// Network interface stats
type netInterfaceStats struct {
	Name        string
	BytesSent   uint64
	BytesRecv   uint64
	PacketsSent uint64
	PacketsRecv uint64
	SendRate    float64 // bytes per second
	RecvRate    float64 // bytes per second
	SendHistory []float64
	RecvHistory []float64
}

type tickMsg time.Time

type model struct {
	metrics        metrics
	processes      []processInfo
	netInterfaces  map[string]*netInterfaceStats
	processTable   table.Model
	netTable       table.Model
	sortBy         sortColumn
	sortAscending  bool
	currentTab     tabView
	selectedProc   int
	selectedNet    int
	showProcDetail bool
	lastDiskRead   uint64
	lastDiskWrite  uint64
	width          int
	height         int
}

func initialModel() model {
	// Process table
	procCols := []table.Column{
		{Title: "PID", Width: 8},
		{Title: "Name", Width: 25},
		{Title: "User", Width: 12},
		{Title: "CPU%", Width: 8},
		{Title: "MEM%", Width: 8},
		{Title: "Threads", Width: 8},
	}

	procTable := table.New(
		table.WithColumns(procCols),
		table.WithFocused(true),
		table.WithHeight(15),
	)

	// Network table
	netCols := []table.Column{
		{Title: "Interface", Width: 15},
		{Title: "Sent", Width: 15},
		{Title: "Received", Width: 15},
		{Title: "↑ Rate", Width: 15},
		{Title: "↓ Rate", Width: 15},
	}

	netTable := table.New(
		table.WithColumns(netCols),
		table.WithFocused(true),
		table.WithHeight(10),
	)

	// Shared table styles
	tableStyle := table.DefaultStyles()
	tableStyle.Header = tableStyle.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(false)
	tableStyle.Selected = tableStyle.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)

	procTable.SetStyles(tableStyle)
	netTable.SetStyles(tableStyle)

	return model{
		metrics: metrics{
			cpuHistory:    make([]float64, 0, historySize),
			memHistory:    make([]float64, 0, historySize),
			diskIOHistory: make([]float64, 0, historySize),
		},
		processTable:  procTable,
		netTable:      netTable,
		netInterfaces: make(map[string]*netInterfaceStats),
		sortBy:        sortByCPU,
		currentTab:    tabOverview,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(tickCmd(), tea.EnterAltScreen)
}

func tickCmd() tea.Cmd {
	return tea.Tick(updateInterval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func appendHistory(history []float64, value float64, maxSize int) []float64 {
	history = append(history, value)
	if len(history) > maxSize {
		return history[1:]
	}
	return history
}

func renderGraph(title string, data []float64, color string, caption string) string {
	if len(data) <= 1 {
		return ""
	}
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(title))
	b.WriteString("\n")
	b.WriteString(asciigraph.Plot(data,
		asciigraph.Height(graphHeight),
		asciigraph.Width(50),
		asciigraph.Caption(caption),
		asciigraph.LowerBound(0.0),
		asciigraph.UpperBound(100.0),
	))
	b.WriteString("\n\n")
	return b.String()
}

func renderNetworkGraph(title string, data []float64, color string, caption string) string {
	if len(data) <= 1 {
		return ""
	}
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render(title))
	b.WriteString("\n")
	// Network graphs auto-scale since bandwidth varies widely
	b.WriteString(asciigraph.Plot(data,
		asciigraph.Height(graphHeight),
		asciigraph.Width(50),
		asciigraph.Caption(caption),
		asciigraph.LowerBound(0.0),
	))
	b.WriteString("\n\n")
	return b.String()
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func formatBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit

		case "left":
			m.currentTab = (m.currentTab - 1 + 3) % 3
			m.showProcDetail = false

		case "right":
			m.currentTab = (m.currentTab + 1) % 3
			m.showProcDetail = false

		case "enter":
			if m.currentTab == tabProcesses {
				m.showProcDetail = !m.showProcDetail
			}

		case "k", "K":
			if m.currentTab == tabProcesses && len(m.processes) > 0 {
				cursor := m.processTable.Cursor()
				if cursor < len(m.processes) {
					pid := m.processes[cursor].PID
					if p, err := process.NewProcess(pid); err == nil {
						p.Kill()
					}
				}
			}

		case "c":
			m.sortBy = sortByCPU
			m.sortAscending = !m.sortAscending

		case "m":
			m.sortBy = sortByMem
			m.sortAscending = !m.sortAscending

		case "p":
			m.sortBy = sortByPID
			m.sortAscending = !m.sortAscending

		case "n":
			m.sortBy = sortByName
			m.sortAscending = !m.sortAscending
		}

	case tickMsg:
		m.updateMetrics()
		m.updateProcesses()
		m.updateNetwork()
		return m, tickCmd()
	}

	// Update active table based on current tab
	switch m.currentTab {
	case tabOverview, tabProcesses:
		m.processTable, cmd = m.processTable.Update(msg)
	case tabNetwork:
		m.netTable, cmd = m.netTable.Update(msg)
	}

	return m, cmd
}

func (m *model) updateMetrics() {
	// CPU - use 0 interval for non-blocking measurement
	if cpuPerc, err := cpu.Percent(0, false); err == nil && len(cpuPerc) > 0 {
		m.metrics.cpuPercent = cpuPerc[0]
		m.metrics.cpuHistory = appendHistory(m.metrics.cpuHistory, cpuPerc[0], historySize)
	}

	// Memory
	if memInfo, err := mem.VirtualMemory(); err == nil {
		m.metrics.memPercent = memInfo.UsedPercent
		m.metrics.memUsedGB = float64(memInfo.Used) / 1024 / 1024 / 1024
		m.metrics.memTotalGB = float64(memInfo.Total) / 1024 / 1024 / 1024
		m.metrics.memHistory = appendHistory(m.metrics.memHistory, memInfo.UsedPercent, historySize)
	}

	// Disk I/O
	if diskIO, err := disk.IOCounters(); err == nil {
		var totalRead, totalWrite uint64
		for _, v := range diskIO {
			totalRead += v.ReadBytes
			totalWrite += v.WriteBytes
		}

		if m.lastDiskRead > 0 {
			readBps := totalRead - m.lastDiskRead
			writeBps := totalWrite - m.lastDiskWrite
			totalBps := float64(readBps+writeBps) / 1024 / 1024 // MB/s

			m.metrics.diskReadBps = readBps
			m.metrics.diskWriteBps = writeBps
			m.metrics.diskIOHistory = appendHistory(m.metrics.diskIOHistory, totalBps, historySize)
		}

		m.lastDiskRead = totalRead
		m.lastDiskWrite = totalWrite
	}
}

func (m *model) updateProcesses() {
	procs, err := process.Processes()
	if err != nil {
		return
	}

	m.processes = make([]processInfo, 0, len(procs))
	for _, p := range procs {
		name, _ := p.Name()
		cpuPerc, _ := p.CPUPercent()
		memPerc, _ := p.MemoryPercent()
		username, _ := p.Username()
		numThreads, _ := p.NumThreads()
		status, _ := p.Status()
		cmdline, _ := p.Cmdline()
		cwd, _ := p.Cwd()
		createTime, _ := p.CreateTime()

		m.processes = append(m.processes, processInfo{
			PID:        p.Pid,
			Name:       name,
			CPUPerc:    cpuPerc,
			MemPerc:    memPerc,
			Username:   username,
			NumThreads: numThreads,
			Status:     status,
			Cmdline:    cmdline,
			Cwd:        cwd,
			CreateTime: createTime,
		})
	}

	// Sort processes
	sort.Slice(m.processes, func(i, j int) bool {
		var less bool
		switch m.sortBy {
		case sortByCPU:
			less = m.processes[i].CPUPerc < m.processes[j].CPUPerc
		case sortByMem:
			less = m.processes[i].MemPerc < m.processes[j].MemPerc
		case sortByPID:
			less = m.processes[i].PID < m.processes[j].PID
		case sortByName:
			less = m.processes[i].Name < m.processes[j].Name
		}
		if m.sortAscending {
			return less
		}
		return !less
	})

	// Limit to top processes
	if len(m.processes) > maxProcessCount {
		m.processes = m.processes[:maxProcessCount]
	}

	// Update table rows
	rows := make([]table.Row, len(m.processes))
	for i, p := range m.processes {
		rows[i] = table.Row{
			fmt.Sprintf("%d", p.PID),
			truncate(p.Name, 25),
			truncate(p.Username, 12),
			fmt.Sprintf("%.1f", p.CPUPerc),
			fmt.Sprintf("%.1f", p.MemPerc),
			fmt.Sprintf("%d", p.NumThreads),
		}
	}
	m.processTable.SetRows(rows)
}

func (m *model) updateNetwork() {
	stats, err := net.IOCounters(true)
	if err != nil {
		return
	}

	for _, stat := range stats {
		if existing, ok := m.netInterfaces[stat.Name]; ok {
			// Calculate rates
			sendRate := float64(stat.BytesSent-existing.BytesSent) / updateInterval.Seconds()
			recvRate := float64(stat.BytesRecv-existing.BytesRecv) / updateInterval.Seconds()

			existing.BytesSent = stat.BytesSent
			existing.BytesRecv = stat.BytesRecv
			existing.PacketsSent = stat.PacketsSent
			existing.PacketsRecv = stat.PacketsRecv
			existing.SendRate = sendRate
			existing.RecvRate = recvRate
			existing.SendHistory = appendHistory(existing.SendHistory, sendRate/1024/1024, historySize)
			existing.RecvHistory = appendHistory(existing.RecvHistory, recvRate/1024/1024, historySize)
		} else {
			m.netInterfaces[stat.Name] = &netInterfaceStats{
				Name:        stat.Name,
				BytesSent:   stat.BytesSent,
				BytesRecv:   stat.BytesRecv,
				PacketsSent: stat.PacketsSent,
				PacketsRecv: stat.PacketsRecv,
				SendHistory: make([]float64, 0, historySize),
				RecvHistory: make([]float64, 0, historySize),
			}
		}
	}

	// Update network table
	interfaceNames := make([]string, 0, len(m.netInterfaces))
	for name := range m.netInterfaces {
		interfaceNames = append(interfaceNames, name)
	}
	sort.Strings(interfaceNames) // Stable alphabetical order

	rows := make([]table.Row, 0, len(interfaceNames))
	for _, name := range interfaceNames {
		iface := m.netInterfaces[name]
		rows = append(rows, table.Row{
			iface.Name,
			formatBytes(iface.BytesSent),
			formatBytes(iface.BytesRecv),
			formatBytes(uint64(iface.SendRate)) + "/s",
			formatBytes(uint64(iface.RecvRate)) + "/s",
		})
	}
	m.netTable.SetRows(rows)
}

func (m model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	var b strings.Builder

	// Title with tabs
	b.WriteString(m.renderTabs())
	b.WriteString("\n\n")

	// Render content based on current tab
	switch m.currentTab {
	case tabOverview:
		b.WriteString(m.renderOverview())
	case tabProcesses:
		b.WriteString(m.renderProcesses())
	case tabNetwork:
		b.WriteString(m.renderNetwork())
	}

	return b.String()
}

func (m model) renderTabs() string {
	tabs := []string{"Overview", "Processes", "Network"}

	activeTabStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("170")).
		Background(lipgloss.Color("235")).
		Padding(0, 2)

	inactiveTabStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Padding(0, 2)

	var renderedTabs []string
	for i, tab := range tabs {
		if tabView(i) == m.currentTab {
			renderedTabs = append(renderedTabs, activeTabStyle.Render(tab))
		} else {
			renderedTabs = append(renderedTabs, inactiveTabStyle.Render(tab))
		}
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, renderedTabs...)
}

func (m model) renderOverview() string {
	var b strings.Builder

	// System stats bar
	statsStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("86"))
	b.WriteString(statsStyle.Render(fmt.Sprintf("CPU: %.1f%%  RAM: %.1f%% (%.2f/%.2f GB)  Disk I/O: %.2f MB/s",
		m.metrics.cpuPercent,
		m.metrics.memPercent,
		m.metrics.memUsedGB,
		m.metrics.memTotalGB,
		float64(m.metrics.diskReadBps+m.metrics.diskWriteBps)/1024/1024,
	)))
	b.WriteString("\n\n")

	// Split panel: Process table (left) | Graphs (right)
	processPanel := m.renderProcessTable()
	graphPanel := m.renderGraphs()

	leftWidth := m.width * 55 / 100
	rightWidth := m.width - leftWidth - 2

	leftStyle := lipgloss.NewStyle().Width(leftWidth).Height(25)
	rightStyle := lipgloss.NewStyle().Width(rightWidth).Height(25)

	split := lipgloss.JoinHorizontal(
		lipgloss.Top,
		leftStyle.Render(processPanel),
		rightStyle.Render(graphPanel),
	)

	b.WriteString(split)
	b.WriteString("\n\n")

	// Help
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	b.WriteString(helpStyle.Render("[←/→] Switch tabs | [c/m/p/n] Sort | [q] Quit"))

	return b.String()
}

func (m model) renderProcesses() string {
	var b strings.Builder

	b.WriteString(m.renderProcessTable())

	if m.showProcDetail && len(m.processes) > 0 {
		cursor := m.processTable.Cursor()
		if cursor < len(m.processes) {
			b.WriteString("\n\n")
			b.WriteString(m.renderProcessDetail(m.processes[cursor]))
		}
	}

	b.WriteString("\n\n")

	// Help
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	sortIndicator := "▼"
	if m.sortAscending {
		sortIndicator = "▲"
	}
	sortName := map[sortColumn]string{
		sortByCPU:  "CPU",
		sortByMem:  "MEM",
		sortByPID:  "PID",
		sortByName: "NAME",
	}[m.sortBy]

	b.WriteString(helpStyle.Render(fmt.Sprintf("[←/→] Switch tabs | [↑/↓] Navigate | [Enter] Details | [c/m/p/n] Sort (%s %s) | [k] Kill | [q] Quit", sortName, sortIndicator)))

	return b.String()
}

func (m model) renderNetwork() string {
	var b strings.Builder

	// Network interfaces table
	sectionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("170"))
	b.WriteString(sectionStyle.Render("Network Interfaces"))
	b.WriteString("\n")
	b.WriteString(m.netTable.View())
	b.WriteString("\n\n")

	// Show graphs for selected interface if available
	cursor := m.netTable.Cursor()
	if cursor < len(m.netInterfaces) {
		// Get interface name from cursor position
		var ifaceName string
		i := 0
		for name := range m.netInterfaces {
			if i == cursor {
				ifaceName = name
				break
			}
			i++
		}

		if iface, ok := m.netInterfaces[ifaceName]; ok && len(iface.SendHistory) > 1 {
			b.WriteString(sectionStyle.Render(fmt.Sprintf("Bandwidth History: %s", ifaceName)))
			b.WriteString("\n")
			b.WriteString(renderNetworkGraph("Upload (MB/s)", iface.SendHistory, "214", fmt.Sprintf("%.2f MB/s", iface.SendRate/1024/1024)))
			b.WriteString(renderNetworkGraph("Download (MB/s)", iface.RecvHistory, "39", fmt.Sprintf("%.2f MB/s", iface.RecvRate/1024/1024)))
		}
	}

	// Help
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	b.WriteString(helpStyle.Render("[←/→] Switch tabs | [↑/↓] Select interface | [q] Quit"))

	return b.String()
}

func (m model) renderProcessTable() string {
	var b strings.Builder
	sectionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("170"))
	b.WriteString(sectionStyle.Render("Top Processes"))
	b.WriteString("\n")
	b.WriteString(m.processTable.View())
	return b.String()
}

func (m model) renderGraphs() string {
	var b strings.Builder
	sectionStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("170"))

	b.WriteString(sectionStyle.Render("Performance History"))
	b.WriteString("\n")

	if len(m.metrics.cpuHistory) > 1 {
		cpuCaption := fmt.Sprintf("%.1f%%", m.metrics.cpuPercent)
		b.WriteString(renderGraph("CPU", m.metrics.cpuHistory, "214", cpuCaption))
	}

	if len(m.metrics.memHistory) > 1 {
		memCaption := fmt.Sprintf("%.1f%%", m.metrics.memPercent)
		b.WriteString(renderGraph("Memory", m.metrics.memHistory, "39", memCaption))
	}

	return b.String()
}

func (m model) renderProcessDetail(proc processInfo) string {
	var b strings.Builder

	detailStyle := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(1, 2)

	var details strings.Builder
	details.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("170")).Render("Process Details"))
	details.WriteString("\n\n")
	details.WriteString(fmt.Sprintf("PID:         %d\n", proc.PID))
	details.WriteString(fmt.Sprintf("Name:        %s\n", proc.Name))
	details.WriteString(fmt.Sprintf("User:        %s\n", proc.Username))
	details.WriteString(fmt.Sprintf("Status:      %s\n", strings.Join(proc.Status, ", ")))
	details.WriteString(fmt.Sprintf("CPU:         %.1f%%\n", proc.CPUPerc))
	details.WriteString(fmt.Sprintf("Memory:      %.1f%%\n", proc.MemPerc))
	details.WriteString(fmt.Sprintf("Threads:     %d\n", proc.NumThreads))
	if proc.Cwd != "" {
		details.WriteString(fmt.Sprintf("Working Dir: %s\n", truncate(proc.Cwd, 60)))
	}
	if proc.Cmdline != "" {
		details.WriteString(fmt.Sprintf("Command:     %s\n", truncate(proc.Cmdline, 60)))
	}

	b.WriteString(detailStyle.Render(details.String()))
	return b.String()
}

func main() {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}
