package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"codeberg.org/kosmos-openworks/openworks-tui/internal/api"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Styles
var (
	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	headerStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	onlineStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	offlineStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectedStyle = lipgloss.NewStyle().Background(lipgloss.Color("237"))
	statusBar    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	errorStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	successStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	tabActive    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")).Underline(true)
	tabInactive  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

type tab int

const (
	tabMatrix tab = iota
	tabJobs
)

type Model struct {
	client    *api.Client
	tab       tab
	workers   []api.Worker
	pipelines []api.Pipeline
	matrix    api.Matrix
	jobs      []api.Job

	// Matrix cursor
	cursorRow int
	cursorCol int

	// Job types (rows) and worker IDs (cols) for matrix view
	jobTypes  []string
	workerIDs []string

	dirty   bool
	message string
	msgTime time.Time
	err     error
	width   int
	height  int
}

type tickMsg time.Time
type dataMsg struct {
	workers   []api.Worker
	pipelines []api.Pipeline
	matrix    api.Matrix
	jobs      []api.Job
	err       error
}
type saveMsg struct{ err error }

func NewModel(client *api.Client) Model {
	return Model{client: client, matrix: make(api.Matrix)}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(fetchData(m.client), tickCmd())
}

func tickCmd() tea.Cmd {
	return tea.Tick(5*time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func fetchData(c *api.Client) tea.Cmd {
	return func() tea.Msg {
		workers, _ := c.GetWorkers()
		pipelines, _ := c.GetPipelines()
		matrix, _ := c.GetMatrix()
		jobs, err := c.GetJobs()
		return dataMsg{workers: workers, pipelines: pipelines, matrix: matrix, jobs: jobs, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKey(msg)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tickMsg:
		return m, tea.Batch(fetchData(m.client), tickCmd())
	case dataMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.err = nil
		}
		if msg.workers != nil {
			m.workers = msg.workers
		}
		if msg.pipelines != nil {
			m.pipelines = msg.pipelines
			m.rebuildJobTypes()
		}
		if msg.matrix != nil && !m.dirty {
			m.matrix = msg.matrix
			m.rebuildWorkerIDs()
		}
		if msg.jobs != nil {
			m.jobs = msg.jobs
		}
	case saveMsg:
		if msg.err != nil {
			m.message = "Save failed: " + msg.err.Error()
		} else {
			m.message = "Matrix saved"
			m.dirty = false
		}
		m.msgTime = time.Now()
	}
	return m, nil
}

func (m *Model) rebuildJobTypes() {
	seen := map[string]bool{}
	var types []string
	for _, p := range m.pipelines {
		jt := p.JobType
		if jt == "" {
			jt = p.ID
		}
		if !seen[jt] {
			seen[jt] = true
			types = append(types, jt)
		}
	}
	sort.Strings(types)
	m.jobTypes = types
}

func (m *Model) rebuildWorkerIDs() {
	seen := map[string]bool{}
	var ids []string
	// From matrix
	for wid := range m.matrix {
		if !seen[wid] {
			seen[wid] = true
			ids = append(ids, wid)
		}
	}
	// From heartbeats
	for _, w := range m.workers {
		if !seen[w.ID] {
			seen[w.ID] = true
			ids = append(ids, w.ID)
		}
	}
	sort.Strings(ids)
	m.workerIDs = ids
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		if m.tab == tabMatrix {
			m.tab = tabJobs
		} else {
			m.tab = tabMatrix
		}
		m.cursorRow = 0
		m.cursorCol = 0
	case "up", "k":
		if m.cursorRow > 0 {
			m.cursorRow--
		}
	case "down", "j":
		maxRow := m.maxRows() - 1
		if m.cursorRow < maxRow {
			m.cursorRow++
		}
	case "left", "h":
		if m.cursorCol > 0 {
			m.cursorCol--
		}
	case "right", "l":
		if m.tab == tabMatrix && m.cursorCol < len(m.workerIDs)-1 {
			m.cursorCol++
		}
	case " ", "enter":
		if m.tab == tabMatrix {
			m.toggleSlot()
		}
	case "s":
		if m.tab == tabMatrix && m.dirty {
			return m, m.saveMatrix()
		}
	case "d":
		if m.tab == tabMatrix {
			m.deleteOfflineWorkers()
		}
	case "r":
		return m, fetchData(m.client)
	}
	return m, nil
}

func (m *Model) toggleSlot() {
	if m.cursorRow >= len(m.jobTypes) || m.cursorCol >= len(m.workerIDs) {
		return
	}
	jt := m.jobTypes[m.cursorRow]
	wid := m.workerIDs[m.cursorCol]

	// Check if worker offers this type
	if !m.workerOffers(wid, jt) {
		return
	}

	if m.matrix[wid] == nil {
		m.matrix[wid] = make(map[string]int)
	}
	if m.matrix[wid][jt] > 0 {
		m.matrix[wid][jt] = 0
	} else {
		m.matrix[wid][jt] = 1
	}
	m.dirty = true
}

func (m *Model) deleteOfflineWorkers() {
	for _, w := range m.workers {
		if !w.Online {
			_ = m.client.DeleteWorker(w.ID)
			delete(m.matrix, w.ID)
		}
	}
	m.rebuildWorkerIDs()
	m.message = "Offline workers cleaned"
	m.msgTime = time.Now()
}

func (m Model) saveMatrix() tea.Cmd {
	// Clean zero-slot entries
	clean := make(api.Matrix)
	for wid, slots := range m.matrix {
		active := make(map[string]int)
		for jt, n := range slots {
			if n > 0 {
				active[jt] = n
			}
		}
		if len(active) > 0 {
			clean[wid] = active
		}
	}
	return func() tea.Msg {
		return saveMsg{err: m.client.SetMatrix(clean)}
	}
}

func (m Model) workerOffers(workerID, jobType string) bool {
	for _, w := range m.workers {
		if w.ID == workerID {
			if len(w.Pick) == 0 {
				return m.matrix[workerID] != nil && m.matrix[workerID][jobType] > 0
			}
			for _, p := range w.Pick {
				if p == jobType {
					return true
				}
			}
			return false
		}
	}
	return m.matrix[workerID] != nil && m.matrix[workerID][jobType] > 0
}

func (m Model) isOnline(workerID string) bool {
	for _, w := range m.workers {
		if w.ID == workerID {
			return w.Online
		}
	}
	return false
}

func (m Model) maxRows() int {
	if m.tab == tabMatrix {
		return len(m.jobTypes)
	}
	return len(m.jobs)
}

func (m Model) View() string {
	var b strings.Builder

	// Tabs
	t1, t2 := tabInactive, tabInactive
	if m.tab == tabMatrix {
		t1 = tabActive
	} else {
		t2 = tabActive
	}
	fmt.Fprintf(&b, " %s  %s\n\n", t1.Render("[1] Matrix"), t2.Render("[2] Jobs"))

	switch m.tab {
	case tabMatrix:
		b.WriteString(m.viewMatrix())
	case tabJobs:
		b.WriteString(m.viewJobs())
	}

	// Status bar
	b.WriteString("\n")
	if m.message != "" && time.Since(m.msgTime) < 5*time.Second {
		if strings.Contains(m.message, "failed") || strings.Contains(m.message, "Failed") {
			b.WriteString(errorStyle.Render(m.message))
		} else {
			b.WriteString(successStyle.Render(m.message))
		}
		b.WriteString("\n")
	}
	if m.err != nil {
		b.WriteString(errorStyle.Render("Error: " + m.err.Error()) + "\n")
	}

	keys := " tab:switch  arrows/hjkl:move  space:toggle  s:save  d:clean-offline  r:refresh  q:quit"
	if m.dirty {
		keys = " [UNSAVED] " + keys
	}
	b.WriteString(statusBar.Render(keys))

	return b.String()
}

func (m Model) viewMatrix() string {
	if len(m.jobTypes) == 0 {
		return "  No pipelines registered.\n"
	}

	var b strings.Builder

	// Header row: pipeline label | worker1 | worker2 | ...
	colW := 14
	b.WriteString(headerStyle.Render(fmt.Sprintf("  %-22s", "Pipeline")))
	for i, wid := range m.workerIDs {
		label := wid
		if len(label) > colW {
			label = label[:colW-2] + ".."
		}
		online := m.isOnline(wid)
		style := offlineStyle
		if online {
			style = onlineStyle
		}
		_ = i
		b.WriteString(headerStyle.Render(" "))
		b.WriteString(style.Render(fmt.Sprintf("%-*s", colW, label)))
	}
	b.WriteString("\n")

	// Rows
	for ri, jt := range m.jobTypes {
		label := jt
		// Find pipeline label
		for _, p := range m.pipelines {
			pjt := p.JobType
			if pjt == "" {
				pjt = p.ID
			}
			if pjt == jt {
				label = p.Label
				break
			}
		}
		if len(label) > 22 {
			label = label[:20] + ".."
		}

		row := fmt.Sprintf("  %-22s", label)
		for ci, wid := range m.workerIDs {
			cell := " "
			offers := m.workerOffers(wid, jt)
			allowed := m.matrix[wid] != nil && m.matrix[wid][jt] > 0

			if offers {
				if allowed {
					cell = "[x]"
				} else {
					cell = "[ ]"
				}
			} else {
				cell = " - "
			}

			// Pad
			cellStr := fmt.Sprintf(" %-*s", colW-1, cell)

			if ri == m.cursorRow && ci == m.cursorCol {
				cellStr = selectedStyle.Render(cellStr)
			}
			row += cellStr
		}

		if ri == m.cursorRow {
			b.WriteString(selectedStyle.Render(fmt.Sprintf("  %-22s", label)))
		} else {
			b.WriteString(fmt.Sprintf("  %-22s", label))
		}
		for ci, wid := range m.workerIDs {
			offers := m.workerOffers(wid, jt)
			allowed := m.matrix[wid] != nil && m.matrix[wid][jt] > 0

			cell := " - "
			if offers {
				if allowed {
					cell = "[x]"
				} else {
					cell = "[ ]"
				}
			}
			cellStr := fmt.Sprintf(" %-*s", colW-1, cell)
			if ri == m.cursorRow && ci == m.cursorCol {
				cellStr = selectedStyle.Render(cellStr)
			}
			b.WriteString(cellStr)
		}
		b.WriteString("\n")
	}

	return b.String()
}

func (m Model) viewJobs() string {
	if len(m.jobs) == 0 {
		return "  No jobs.\n"
	}

	var b strings.Builder
	b.WriteString(headerStyle.Render(fmt.Sprintf("  %-10s %-20s %-12s %-18s %-12s %s\n",
		"ID", "Pipeline", "Status", "Stage", "Worker", "Age")))

	for i, j := range m.jobs {
		id := j.JobID
		if len(id) > 8 {
			id = id[:8]
		}
		pipeline := j.Pipeline
		if len(pipeline) > 20 {
			pipeline = pipeline[:18] + ".."
		}
		stage := j.Stage
		if j.Progress > 0 {
			stage = fmt.Sprintf("%s %d%%", stage, j.Progress)
		}
		if len(stage) > 18 {
			stage = stage[:16] + ".."
		}
		worker := j.WorkerID
		if len(worker) > 12 {
			worker = worker[:10] + ".."
		}

		age := jobAge(j.CreatedAt)

		line := fmt.Sprintf("  %-10s %-20s %-12s %-18s %-12s %s",
			id, pipeline, j.Status, stage, worker, age)

		if i == m.cursorRow {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}

	return b.String()
}

func jobAge(createdAt string) string {
	if createdAt == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, createdAt)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05Z", createdAt)
		if err != nil {
			return ""
		}
	}
	d := time.Since(t)
	mins := int(d.Minutes())
	if mins < 1 {
		return "now"
	}
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	h := mins / 60
	return fmt.Sprintf("%dh%dm", h, mins%60)
}
