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

var (
	headerStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15"))
	onlineStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	offlineStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	selectedStyle = lipgloss.NewStyle().Background(lipgloss.Color("237"))
	statusBar     = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	successStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	tabActive     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")).Underline(true)
	tabInactive   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	inputStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("14"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
)

type tab int

const (
	tabMatrix tab = iota
	tabJobs
	tabTokens
)

type inputMode int

const (
	inputNone inputMode = iota
	inputTokenLabel
	inputTokenExpiry
)

type Model struct {
	client    *api.Client
	tab       tab
	workers   []api.Worker
	pipelines []api.Pipeline
	matrix    api.Matrix
	jobs      []api.Job
	tokens    []api.AppToken

	cursorRow int
	cursorCol int
	jobTypes  []string
	workerIDs []string

	// Input mode for token creation
	input       inputMode
	inputLabel  string
	inputExpiry string
	createdToken string // passphrase shown once after creation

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
	tokens    []api.AppToken
	err       error
}
type saveMsg struct{ err error }
type tokenCreatedMsg struct {
	token *api.AppToken
	err   error
}
type tokenDeletedMsg struct{ err error }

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
		jobs, _ := c.GetJobs()
		tokens, err := c.GetTokens()
		return dataMsg{workers: workers, pipelines: pipelines, matrix: matrix, jobs: jobs, tokens: tokens, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.input != inputNone {
			return m.handleInputKey(msg)
		}
		return m.handleKey(msg)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tickMsg:
		return m, tea.Batch(fetchData(m.client), tickCmd())
	case dataMsg:
		m.err = msg.err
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
		if msg.tokens != nil {
			m.tokens = msg.tokens
		}
	case saveMsg:
		if msg.err != nil {
			m.message = "Save failed: " + msg.err.Error()
		} else {
			m.message = "Matrix saved"
			m.dirty = false
		}
		m.msgTime = time.Now()
	case tokenCreatedMsg:
		if msg.err != nil {
			m.message = "Token creation failed: " + msg.err.Error()
		} else {
			m.createdToken = msg.token.Token
			m.message = fmt.Sprintf("Token '%s' created", msg.token.Label)
		}
		m.msgTime = time.Now()
		return m, fetchData(m.client)
	case tokenDeletedMsg:
		if msg.err != nil {
			m.message = "Delete failed: " + msg.err.Error()
		} else {
			m.message = "Token deleted"
		}
		m.msgTime = time.Now()
		return m, fetchData(m.client)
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
	for wid := range m.matrix {
		if !seen[wid] {
			seen[wid] = true
			ids = append(ids, wid)
		}
	}
	for _, w := range m.workers {
		if !seen[w.ID] {
			seen[w.ID] = true
			ids = append(ids, w.ID)
		}
	}
	sort.Strings(ids)
	m.workerIDs = ids
}

// --- Input mode (token creation) ---

func (m Model) handleInputKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.input = inputNone
		m.inputLabel = ""
		m.inputExpiry = ""
	case "enter":
		if m.input == inputTokenLabel {
			if m.inputLabel == "" {
				return m, nil
			}
			m.input = inputTokenExpiry
			m.inputExpiry = "720h"
		} else if m.input == inputTokenExpiry {
			if m.inputExpiry == "" {
				return m, nil
			}
			label := m.inputLabel
			expiry := m.inputExpiry
			m.input = inputNone
			m.inputLabel = ""
			m.inputExpiry = ""
			return m, func() tea.Msg {
				t, err := m.client.CreateToken(label, expiry)
				return tokenCreatedMsg{token: t, err: err}
			}
		}
	case "backspace":
		if m.input == inputTokenLabel && len(m.inputLabel) > 0 {
			m.inputLabel = m.inputLabel[:len(m.inputLabel)-1]
		} else if m.input == inputTokenExpiry && len(m.inputExpiry) > 0 {
			m.inputExpiry = m.inputExpiry[:len(m.inputExpiry)-1]
		}
	default:
		ch := msg.String()
		if len(ch) == 1 {
			if m.input == inputTokenLabel {
				m.inputLabel += ch
			} else if m.input == inputTokenExpiry {
				m.inputExpiry += ch
			}
		}
	}
	return m, nil
}

// --- Normal key handling ---

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		m.tab = (m.tab + 1) % 3
		m.cursorRow = 0
		m.cursorCol = 0
		m.createdToken = ""
	case "1":
		m.tab = tabMatrix
		m.cursorRow = 0
		m.cursorCol = 0
	case "2":
		m.tab = tabJobs
		m.cursorRow = 0
	case "3":
		m.tab = tabTokens
		m.cursorRow = 0
		m.createdToken = ""
	case "up", "k":
		if m.cursorRow > 0 {
			m.cursorRow--
		}
	case "down", "j":
		max := m.maxRows() - 1
		if m.cursorRow < max {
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
		} else if m.tab == tabTokens {
			return m, m.deleteSelectedToken()
		}
	case "n":
		if m.tab == tabTokens {
			m.input = inputTokenLabel
			m.inputLabel = ""
			m.inputExpiry = ""
			m.createdToken = ""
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

func (m Model) deleteSelectedToken() tea.Cmd {
	if m.cursorRow >= len(m.tokens) {
		return nil
	}
	token := m.tokens[m.cursorRow].Token
	return func() tea.Msg {
		return tokenDeletedMsg{err: m.client.DeleteToken(token)}
	}
}

func (m Model) saveMatrix() tea.Cmd {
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
	switch m.tab {
	case tabMatrix:
		return len(m.jobTypes)
	case tabJobs:
		return len(m.jobs)
	case tabTokens:
		return len(m.tokens)
	}
	return 0
}

// === View ===

func (m Model) View() string {
	var b strings.Builder

	t1, t2, t3 := tabInactive, tabInactive, tabInactive
	switch m.tab {
	case tabMatrix:
		t1 = tabActive
	case tabJobs:
		t2 = tabActive
	case tabTokens:
		t3 = tabActive
	}
	fmt.Fprintf(&b, " %s  %s  %s\n\n",
		t1.Render("[1] Matrix"), t2.Render("[2] Jobs"), t3.Render("[3] Tokens"))

	switch m.tab {
	case tabMatrix:
		b.WriteString(m.viewMatrix())
	case tabJobs:
		b.WriteString(m.viewJobs())
	case tabTokens:
		b.WriteString(m.viewTokens())
	}

	// Status bar
	b.WriteString("\n")
	if m.message != "" && time.Since(m.msgTime) < 8*time.Second {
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

	var keys string
	switch m.tab {
	case tabMatrix:
		keys = " space:toggle  s:save  d:clean-offline  r:refresh"
		if m.dirty {
			keys = " [UNSAVED]" + keys
		}
	case tabJobs:
		keys = " r:refresh"
	case tabTokens:
		keys = " n:new  d:delete  r:refresh"
	}
	b.WriteString(statusBar.Render(" tab/1-3:switch  hjkl:move" + keys + "  q:quit"))

	return b.String()
}

func (m Model) viewMatrix() string {
	if len(m.jobTypes) == 0 {
		return "  No pipelines registered.\n"
	}

	var b strings.Builder
	colW := 14

	// Header
	b.WriteString(headerStyle.Render(pad("  Pipeline", 24)))
	for _, wid := range m.workerIDs {
		label := wid
		if len(label) > colW {
			label = label[:colW-2] + ".."
		}
		style := offlineStyle
		if m.isOnline(wid) {
			style = onlineStyle
		}
		b.WriteString(" ")
		b.WriteString(style.Render(pad(label, colW)))
	}
	b.WriteString("\n")

	// Rows
	for ri, jt := range m.jobTypes {
		label := jt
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

		labelStr := pad("  "+label, 24)
		if ri == m.cursorRow {
			b.WriteString(selectedStyle.Render(labelStr))
		} else {
			b.WriteString(labelStr)
		}

		for ci, wid := range m.workerIDs {
			cell := " - "
			if m.workerOffers(wid, jt) {
				if m.matrix[wid] != nil && m.matrix[wid][jt] > 0 {
					cell = "[x]"
				} else {
					cell = "[ ]"
				}
			}
			cellStr := " " + pad(cell, colW)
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
	b.WriteString("  ")
	b.WriteString(headerStyle.Render(pad("ID", 10)))
	b.WriteString(headerStyle.Render(pad("Pipeline", 20)))
	b.WriteString(headerStyle.Render(pad("Status", 12)))
	b.WriteString(headerStyle.Render(pad("Stage", 18)))
	b.WriteString(headerStyle.Render(pad("Worker", 12)))
	b.WriteString(headerStyle.Render("Age"))
	b.WriteString("\n")

	for i, j := range m.jobs {
		id := j.JobID
		if len(id) > 8 {
			id = id[:8]
		}
		pipeline := j.Pipeline
		if len(pipeline) > 18 {
			pipeline = pipeline[:16] + ".."
		}
		stage := j.Stage
		if j.Progress > 0 {
			stage = fmt.Sprintf("%s %d%%", stage, j.Progress)
		}
		if len(stage) > 16 {
			stage = stage[:14] + ".."
		}
		worker := j.WorkerID
		if len(worker) > 10 {
			worker = worker[:8] + ".."
		}
		age := jobAge(j.CreatedAt)

		line := "  " + pad(id, 10) + pad(pipeline, 20) + pad(j.Status, 12) + pad(stage, 18) + pad(worker, 12) + age
		if i == m.cursorRow {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}

	return b.String()
}

func (m Model) viewTokens() string {
	var b strings.Builder

	// Input mode
	if m.input != inputNone {
		b.WriteString("  " + inputStyle.Render("Create new token") + "\n\n")
		labelPrompt := "  Label: "
		if m.input == inputTokenLabel {
			b.WriteString(inputStyle.Render(labelPrompt) + m.inputLabel + "_\n")
		} else {
			b.WriteString(dimStyle.Render(labelPrompt) + m.inputLabel + "\n")
		}
		expiryPrompt := "  Expiry: "
		if m.input == inputTokenExpiry {
			b.WriteString(inputStyle.Render(expiryPrompt) + m.inputExpiry + "_\n")
		} else if m.input == inputTokenLabel {
			b.WriteString(dimStyle.Render(expiryPrompt+"(press enter)") + "\n")
		}
		b.WriteString("\n" + dimStyle.Render("  enter:confirm  esc:cancel") + "\n")
		return b.String()
	}

	// Show created token passphrase (once)
	if m.createdToken != "" {
		b.WriteString("  " + successStyle.Render("Token created! Copy this passphrase (shown only once):") + "\n")
		b.WriteString("  " + inputStyle.Render(m.createdToken) + "\n\n")
	}

	// Token list
	if len(m.tokens) == 0 {
		b.WriteString("  No tokens.\n")
		return b.String()
	}

	b.WriteString("  ")
	b.WriteString(headerStyle.Render(pad("Label", 20)))
	b.WriteString(headerStyle.Render(pad("Created", 14)))
	b.WriteString(headerStyle.Render(pad("Expires", 14)))
	b.WriteString(headerStyle.Render("Token ID"))
	b.WriteString("\n")

	for i, t := range m.tokens {
		label := t.Label
		if label == "" {
			label = "-"
		}
		if len(label) > 18 {
			label = label[:16] + ".."
		}
		created := formatDate(t.Created)
		expires := formatDate(t.Expiration)
		tokenID := t.Token
		if len(tokenID) > 20 {
			tokenID = tokenID[:18] + ".."
		}

		line := "  " + pad(label, 20) + pad(created, 14) + pad(expires, 14) + tokenID
		if i == m.cursorRow {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line + "\n")
	}

	return b.String()
}

// === Helpers ===

func pad(s string, width int) string {
	if len(s) >= width {
		return s[:width]
	}
	return s + strings.Repeat(" ", width-len(s))
}

func formatDate(iso string) string {
	if iso == "" {
		return "-"
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, iso); err == nil {
			return t.Format("2006-01-02")
		}
	}
	if len(iso) >= 10 {
		return iso[:10]
	}
	return iso
}

func jobAge(createdAt string) string {
	if createdAt == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z"} {
		if t, err := time.Parse(layout, createdAt); err == nil {
			d := time.Since(t)
			mins := int(d.Minutes())
			if mins < 1 {
				return "now"
			}
			if mins < 60 {
				return fmt.Sprintf("%dm", mins)
			}
			return fmt.Sprintf("%dh%dm", mins/60, mins%60)
		}
	}
	return ""
}
