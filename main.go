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
	"github.com/shirou/gopsutil/v4/process"
)

const (
	historySize     = 30 // 30 seconds of history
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

type viewMode int

const (
	viewStats viewMode = iota
	viewGraphs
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
	PID     int32
	Name    string
	CPUPerc float64
	MemPerc float32
}

type tickMsg time.Time

type model struct {
	metrics       metrics
	processes     []processInfo
	table         table.Model
	sortBy        sortColumn
	sortAscending bool
	currentView   viewMode
	lastDiskRead  uint64
	lastDiskWrite uint64
	width         int
	height        int
}

func initialModel() model {
	columns := []table.Column{
		{Title: "PID", Width: 8},
		{Title: "Name", Width: 30},
		{Title: "CPU%", Width: 10},
		{Title: "MEM%", Width: 10},
	}

	t := table.New(
		table.WithColumns(columns),
		table.WithFocused(true),
		table.WithHeight(maxProcessCount),
	)

	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("240")).
		BorderBottom(true).
		Bold(false)
	s.Selected = s.Selected.
		Foreground(lipgloss.Color("229")).
		Background(lipgloss.Color("57")).
		Bold(false)
	t.SetStyles(s)

	return model{
		metrics: metrics{
			cpuHistory:    make([]float64, 0, historySize),
			memHistory:    make([]float64, 0, historySize),
			diskIOHistory: make([]float64, 0, historySize),
		},
		table:  t,
		sortBy: sortByCPU,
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
		asciigraph.Caption(caption),
	))
	b.WriteString("\n\n")
	return b.String()
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit

		case "left", "right":
			// Toggle between stats and graphs view
			if m.currentView == viewStats {
				m.currentView = viewGraphs
			} else {
				m.currentView = viewStats
			}

		case "k", "K":
			// Kill selected process
			if len(m.processes) > 0 && m.table.Cursor() < len(m.processes) {
				pid := m.processes[m.table.Cursor()].PID
				if p, err := process.NewProcess(pid); err == nil {
					p.Kill()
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
		// Update metrics
		m.updateMetrics()
		m.updateProcesses()
		return m, tickCmd()
	}

	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

func (m *model) updateMetrics() {
	// CPU - use time.Second interval for accurate measurements
	if cpuPerc, err := cpu.Percent(time.Second, false); err == nil && len(cpuPerc) > 0 {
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
	// Process monitoring
	procs, err := process.Processes()
	if err != nil {
		return
	}

	m.processes = make([]processInfo, 0, len(procs))
	for _, p := range procs {
		name, _ := p.Name()
		cpuPerc, _ := p.CPUPercent()
		memPerc, _ := p.MemoryPercent()

		m.processes = append(m.processes, processInfo{
			PID:     p.Pid,
			Name:    name,
			CPUPerc: cpuPerc,
			MemPerc: memPerc,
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
			p.Name,
			fmt.Sprintf("%.1f", p.CPUPerc),
			fmt.Sprintf("%.1f", p.MemPerc),
		}
	}
	m.table.SetRows(rows)
}

func (m model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	var b strings.Builder

	// Title
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("170")).
		Padding(0, 1)

	b.WriteString(titleStyle.Render("TASK MANAGER"))
	b.WriteString("\n\n")

	// Help style used in both views
	helpStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	// Show either stats or graphs based on current view
	if m.currentView == viewStats {
		// System stats
		statsStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("86"))
		b.WriteString(statsStyle.Render(fmt.Sprintf("CPU: %.1f%%  RAM: %.1f%%  Disk I/O: %.2f MB/s (R: %.2f MB/s, W: %.2f MB/s)",
			m.metrics.cpuPercent,
			m.metrics.memPercent,
			float64(m.metrics.diskReadBps+m.metrics.diskWriteBps)/1024/1024,
			float64(m.metrics.diskReadBps)/1024/1024,
			float64(m.metrics.diskWriteBps)/1024/1024,
		)))
		b.WriteString("\n\n")

		// Process table
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("170")).Render("Top Processes:"))
		b.WriteString("\n")
		b.WriteString(m.table.View())
		b.WriteString("\n\n")

		// Help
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

		b.WriteString(helpStyle.Render(fmt.Sprintf("View: Stats [←/→]Toggle | Sort: [c]CPU [m]Memory [p]PID [n]Name (%s %s) | [k]Kill | [q]Quit", sortName, sortIndicator)))
	} else {
		// Graphs - use actual data length for linear time scale
		cpuCaption := fmt.Sprintf("%.1f%% Usage", m.metrics.cpuPercent)
		b.WriteString(renderGraph("CPU History (30s):", m.metrics.cpuHistory, "214", cpuCaption))
		memCaption := fmt.Sprintf("%.1f%% (%.2f/%.2f GB)", m.metrics.memPercent, m.metrics.memUsedGB, m.metrics.memTotalGB)
		b.WriteString(renderGraph("Memory History (30s):", m.metrics.memHistory, "39", memCaption))
		b.WriteString(renderGraph("Disk I/O History (30s):", m.metrics.diskIOHistory, "205", "MB/s"))

		// Help
		b.WriteString(helpStyle.Render("View: Graphs [←/→]Toggle | [q]Quit"))
	}

	return b.String()
}

func main() {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}
