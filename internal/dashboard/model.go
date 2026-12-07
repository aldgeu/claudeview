// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package dashboard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/aldgeu/claudeview/internal/termsafe"
)

// Source gives the sessions to show. Collect is called once per refresh, never twice at once.
type Source interface {
	Collect(ctx context.Context) ([]Session, error)
}

// Options set up the live dashboard.
type Options struct {
	Interval time.Duration    // time between refreshes
	ASCII    bool             // draw with ASCII only
	Now      func() time.Time // the clock; nil means time.Now
}

// Run shows the live dashboard on output, reading keys from input, until the person quits or ctx
// is done.
func Run(ctx context.Context, source Source, input io.Reader, output io.Writer, options Options) error {
	program := tea.NewProgram(newModel(ctx, source, options), tea.WithContext(ctx), tea.WithInput(input), tea.WithOutput(output))
	_, err := program.Run()
	switch {
	case err == nil, errors.Is(err, tea.ErrInterrupted):
		return nil
	case errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil:
		return nil //nolint:nilerr // a signal stopped it, which is a normal end
	default:
		return fmt.Errorf("run the dashboard: %w", err)
	}
}

// screen is what the dashboard shows.
type screen int

const (
	screenGrid screen = iota
	screenDetail
	screenHelp
)

// The rows around the grid: the header and the tabs above it, the footer below.
const (
	tabTop  = 1 // below the header
	bodyTop = tabTop + tabRows
	chrome  = bodyTop + 1
)

// model is the dashboard's state, for Bubble Tea.
type model struct {
	ctx     context.Context // Bubble Tea runs commands outside any call that could pass one in
	source  Source
	options Options
	theme   theme

	sessions []Session // terminal-safe, in collection order
	err      error     // of the latest refresh
	loaded   bool
	now      time.Time

	width, height  int
	tab            string // the project whose tab is open; "" for ALL
	selectedID     string // a session ID, or a project panel's ID; "" when nothing is selected
	offset         int    // the first line of the grid shown
	attentionFirst bool
	screen         screen
}

// refreshed carries the result of a refresh.
type refreshed struct {
	sessions []Session
	err      error
}

// tick asks for the next refresh.
type tick struct{}

func newModel(ctx context.Context, source Source, options Options) model {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.Interval <= 0 {
		options.Interval = 3 * time.Second
	}
	return model{ctx: ctx, source: source, options: options, theme: newTheme(options.ASCII), now: options.Now()}
}

// Init starts the first refresh.
func (m model) Init() tea.Cmd { return m.refresh }

func (m model) refresh() tea.Msg {
	sessions, err := m.source.Collect(m.ctx)
	return refreshed{sessions: sessions, err: err}
}

// Update handles a refresh, a resize, a key or a click.
func (m model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	m.now = m.options.Now()
	switch message := message.(type) {
	case refreshed:
		m.err = message.err
		if message.err == nil {
			m.sessions = make([]Session, len(message.sessions))
			for index, session := range message.sessions {
				m.sessions[index] = session.safe()
			}
			m.loaded = true
		}
		m.settle()
		return m, tea.Tick(m.options.Interval, func(time.Time) tea.Msg { return tick{} })
	case tick:
		return m, m.refresh
	case tea.WindowSizeMsg:
		m.width, m.height = message.Width, message.Height
		m.settle()
	case tea.KeyPressMsg:
		return m.key(message.String())
	case tea.MouseClickMsg:
		return m.click(message.Mouse())
	case tea.MouseWheelMsg:
		switch message.Mouse().Button {
		case tea.MouseWheelDown:
			return m.key("down")
		case tea.MouseWheelUp:
			return m.key("up")
		}
	}
	return m, nil
}

// key handles a key press.
func (m model) key(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc", "backspace":
		switch {
		case m.screen != screenGrid:
			m.screen = screenGrid
		case m.selectedID != "":
			m.selectedID = ""
		case m.tab != "":
			m.openTab("")
		}
		return m, nil
	case "?":
		if m.screen == screenHelp {
			m.screen = screenGrid
		} else {
			m.screen = screenHelp
		}
		return m, nil
	case "tab", "shift+tab":
		tabs := tabsFor(m.sessions, m.now)
		step := 1
		if key == "shift+tab" {
			step = len(tabs) - 1
		}
		m.openTab(tabs[(m.tabIndex(tabs)+step)%len(tabs)].project)
		return m, nil
	}
	if len(key) == 1 && key[0] >= '0' && key[0] <= '9' {
		if tabs := tabsFor(m.sessions, m.now); int(key[0]-'0') < len(tabs) {
			m.openTab(tabs[key[0]-'0'].project)
		}
		return m, nil
	}
	if m.screen != screenGrid {
		return m, nil
	}
	panels := m.items()
	if len(panels) == 0 {
		return m, nil
	}
	grid := newLayout(m.width, m.height-chrome+2)
	index, selected := m.selectedIndex(panels)
	if key == "enter" {
		if selected {
			m.open(panels[index])
		}
		return m, nil
	}
	if !selected {
		// with nothing selected, the first key that moves selects the first panel
		if key != "s" {
			m.selectedID = panels[0].id
			m.settle()
		} else {
			m.attentionFirst = !m.attentionFirst
		}
		return m, nil
	}
	switch key {
	case "s":
		m.attentionFirst = !m.attentionFirst
	case "left", "h":
		index--
	case "right", "l":
		index++
	case "up", "k":
		index -= grid.columns
	case "down", "j":
		index += grid.columns
	case "pgup":
		index -= grid.columns * grid.visibleRows
	case "pgdown":
		index += grid.columns * grid.visibleRows
	case "home", "g":
		index = 0
	case "end", "G":
		index = len(panels) - 1
	}
	m.selectedID = panels[min(max(index, 0), len(panels)-1)].id
	m.settle()
	return m, nil
}

// click selects what was clicked: a tab, or a panel; a click on the selected panel opens it.
func (m model) click(mouse tea.Mouse) (tea.Model, tea.Cmd) {
	if mouse.Button != tea.MouseLeft {
		return m, nil
	}
	if mouse.Y >= tabTop && mouse.Y < tabTop+tabRows {
		_, places := m.theme.tabStrip(tabsFor(m.sessions, m.now), m.tab, m.width)
		for _, place := range places {
			if mouse.X >= place.from && mouse.X < place.to {
				m.openTab(place.project)
			}
		}
		return m, nil
	}
	if m.screen != screenGrid || mouse.Y < bodyTop || mouse.Y >= m.height-1 {
		return m, nil
	}
	panels := m.items()
	arranged := m.theme.arrange(panels, m.width, m.selectedID, m.now)
	for _, place := range arranged.panels {
		if place.area.contains(mouse.X, mouse.Y-bodyTop+m.offset) {
			if place.panel.id == m.selectedID {
				m.open(place.panel)
			} else {
				m.selectedID = place.panel.id
			}
		}
	}
	m.settle()
	return m, nil
}

// open goes one level deeper: on ALL, to the panel's project tab, whether the project has one
// session or several; on a project's tab, to the session's detail.
func (m *model) open(panel item) {
	switch {
	case panel.group != nil:
		m.openTab(panel.group.project)
	case m.tab == "":
		m.openTab(panel.session.project())
	default:
		m.screen = screenDetail
	}
}

// openTab shows the tab of project, or ALL for "", with nothing selected.
func (m *model) openTab(project string) {
	if project == m.tab {
		m.screen = screenGrid
		return
	}
	m.tab, m.screen, m.offset, m.selectedID = project, screenGrid, 0, ""
	m.settle()
}

func (m model) tabIndex(tabs []tab) int {
	for index, item := range tabs {
		if item.project == m.tab {
			return index
		}
	}
	return 0
}

// order sorts sessions by start time, or puts those that most need a person first.
func order(sessions []Session, attentionFirst bool, now time.Time) []Session {
	sorted := slices.Clone(sessions)
	slices.SortStableFunc(sorted, func(a, b Session) int {
		if attentionFirst {
			if aStatus, bStatus := statusOf(a, now), statusOf(b, now); aStatus != bStatus {
				return int(aStatus) - int(bStatus)
			}
		}
		if byStart := a.StartedAt.Compare(b.StartedAt); byStart != 0 {
			return byStart
		}
		return strings.Compare(a.ID, b.ID)
	})
	return sorted
}

// items are the panels of the open tab, in display order.
func (m model) items() []item {
	return items(order(m.sessions, false, m.now), m.tab, m.attentionFirst, m.now)
}

// selectedIndex finds the selected panel. It reports false when nothing is selected, or the
// selected panel is gone.
func (m model) selectedIndex(panels []item) (int, bool) {
	if m.selectedID == "" {
		return 0, false
	}
	for index, panel := range panels {
		if panel.id == m.selectedID {
			return index, true
		}
	}
	// a session that now shares a project panel, or the other way round
	for index, panel := range panels {
		if panel.group != nil {
			for _, session := range panel.group.sessions {
				if session.ID == m.selectedID {
					return index, true
				}
			}
		} else if projectPrefix+panel.session.project() == m.selectedID {
			return index, true
		}
	}
	return 0, false
}

// settle keeps the open tab valid, and the selected panel, if any, still there and in view.
func (m *model) settle() {
	if m.tab != "" && !slices.ContainsFunc(m.sessions, func(session Session) bool { return session.project() == m.tab }) {
		m.tab = ""
	}
	panels := m.items()
	if len(panels) == 0 {
		m.selectedID, m.offset = "", 0
		if m.screen == screenDetail {
			m.screen = screenGrid
		}
		return
	}
	index, selected := m.selectedIndex(panels)
	if !selected {
		m.selectedID = ""
		if m.screen == screenDetail {
			m.screen = screenGrid
		}
		m.clampOffset(panels)
		return
	}
	m.selectedID = panels[index].id
	if panels[index].group != nil && m.screen == screenDetail {
		m.screen = screenGrid
	}
	grid := newLayout(m.width, 0)
	body := max(m.height-chrome, 1)
	top := index / grid.columns * panelHeight
	if top < m.offset {
		m.offset = top
	}
	if top+panelHeight > m.offset+body {
		m.offset = top + panelHeight - body
	}
	m.clampOffset(panels)
}

// clampOffset keeps the scroll offset within the rows of panels.
func (m *model) clampOffset(panels []item) {
	grid := newLayout(m.width, 0)
	body := max(m.height-chrome, 1)
	rows := (len(panels) + grid.columns - 1) / grid.columns
	m.offset = min(max(m.offset, 0), max(rows*panelHeight-body, 0))
}

// View draws the screen.
func (m model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.WindowTitle = "claudeview"
	return view
}

func (m model) render() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if !m.loaded {
		if m.err != nil {
			return m.theme.warn.Render("claudeview: " + termsafe.String(m.err.Error()))
		}
		return m.theme.faint.Render("claudeview: reading sessions…")
	}
	tabs, _ := m.theme.tabStrip(tabsFor(m.sessions, m.now), m.tab, m.width)
	top := m.theme.header(m.sessions, m.width, m.now) + "\n" + tabs + "\n"
	switch m.screen {
	case screenHelp:
		return top + m.theme.help(m.width, m.options.Interval)
	case screenDetail:
		panels := m.items()
		if len(panels) > 0 {
			if index, selected := m.selectedIndex(panels); selected && panels[index].group == nil {
				return top + m.theme.detail(panels[index].session, m.width, m.now)
			}
		}
	}
	return top + m.grid()
}

// grid draws the visible part of the open tab's panels, and the footer at the bottom.
func (m model) grid() string {
	body := max(m.height-chrome, 1)
	panels := m.items()
	arranged := m.theme.arrange(panels, m.width, m.selectedID, m.now)
	lines := arranged.lines[min(m.offset, len(arranged.lines)):]
	lines = lines[:min(body, len(lines))]
	if len(panels) == 0 {
		lines = []string{"", m.theme.faint.Render(fmt.Sprintf("  No live Claude sessions. Looking again every %s.", m.options.Interval))}
	}
	for len(lines) < body {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n") + "\n" + m.theme.footer(m.scrollNote(panels, arranged, body), m.width)
}

// scrollNote says how many panels are above and below the visible lines, and whether any of them
// needs a person; or why the latest refresh failed.
func (m model) scrollNote(panels []item, arranged arrangement, body int) string {
	if m.err != nil {
		return m.theme.warn.Render(m.theme.glyphs.needsYou + " refresh failed: " + termsafe.String(m.err.Error()))
	}
	var above, below, aboveWaiting, belowWaiting int
	for _, place := range arranged.panels {
		waiting := needsYou(place.panel, m.now)
		switch {
		case place.area.y+place.area.height <= m.offset:
			above++
			aboveWaiting += waiting
		case place.area.y >= m.offset+body:
			below++
			belowWaiting += waiting
		}
	}
	var notes []string
	if above > 0 {
		notes = append(notes, fmt.Sprintf("%s %d above%s", m.theme.glyphs.above, above, needing(aboveWaiting)))
	}
	if below > 0 {
		notes = append(notes, fmt.Sprintf("%s %d more below%s", m.theme.glyphs.below, below, needing(belowWaiting)))
	}
	if m.attentionFirst {
		notes = append(notes, "needs you first")
	}
	note := strings.Join(notes, "  ")
	if aboveWaiting+belowWaiting > 0 {
		return m.theme.warn.Render(note)
	}
	return m.theme.faint.Render(note)
}

// needsYou counts the sessions of a panel that need a person.
func needsYou(panel item, now time.Time) int {
	if panel.group == nil {
		if statusOf(panel.session, now) == statusNeedsYou {
			return 1
		}
		return 0
	}
	waiting := 0
	for _, session := range panel.group.sessions {
		if statusOf(session, now) == statusNeedsYou {
			waiting++
		}
	}
	return waiting
}

func needing(waiting int) string {
	if waiting == 0 {
		return ""
	}
	return fmt.Sprintf(" (%d need you)", waiting)
}
