// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package dashboard

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// group is the sessions of one project, in display order.
type group struct {
	project  string
	sessions []Session
}

// groupByProject keeps the order of sessions, and gathers each project's sessions where its first
// one appears.
func groupByProject(sessions []Session) []group {
	var projects []string
	byProject := map[string][]Session{}
	for _, session := range sessions {
		project := session.project()
		if _, known := byProject[project]; !known {
			projects = append(projects, project)
		}
		byProject[project] = append(byProject[project], session)
	}
	groups := make([]group, 0, len(projects))
	for _, project := range projects {
		groups = append(groups, group{project: project, sessions: byProject[project]})
	}
	return groups
}

// loudest is the session of the group that most needs a person, by status (a live session before
// a dormant one, a dormant one before a dead one), then the longest in it. The project panel shows
// it in large type, and its border takes its colour.
func (group group) loudest(now time.Time) Session {
	best := group.sessions[0]
	for _, session := range group.sessions[1:] {
		if louder(session, best, now) {
			best = session
		}
	}
	return best
}

// louder reports whether session needs a person more than other.
func louder(session, other Session, now time.Time) bool {
	if current, otherStatus := statusOf(session, now), statusOf(other, now); current != otherStatus {
		return current < otherStatus
	}
	return !session.Since.IsZero() && (other.Since.IsZero() || session.Since.Before(other.Since))
}

// projectPrefix starts the ID of a project panel, which no session ID can: those have no colon.
const projectPrefix = "project:"

// item is one panel of the grid: a session, or a project with several sessions.
type item struct {
	id      string
	session Session
	group   *group // set for a project panel
}

// items are the panels of a tab. On ALL a project with several sessions is one panel, and the
// projects run A to Z by name; on a project's tab every session is its own, youngest first. With
// attentionFirst the panels that most need a person come first, each order kept within a status.
func items(sessions []Session, project string, attentionFirst bool, now time.Time) []item {
	var result []item
	for _, group := range groupByProject(sessions) {
		if project != "" && group.project != project {
			continue
		}
		if project == "" && len(group.sessions) > 1 {
			result = append(result, item{id: projectPrefix + group.project, group: &group})
			continue
		}
		for _, session := range group.sessions {
			result = append(result, item{id: session.ID, session: session})
		}
	}
	slices.SortStableFunc(result, func(a, b item) int {
		if attentionFirst {
			if aStatus, bStatus := statusOf(a.lead(now), now), statusOf(b.lead(now), now); aStatus != bStatus {
				return int(aStatus) - int(bStatus)
			}
		}
		if project == "" {
			return byName(a.lead(now).project(), b.lead(now).project())
		}
		if aStill, bStill := still(a.session, now), still(b.session, now); aStill != bStill {
			if aStill {
				return 1
			}
			return -1
		}
		return b.session.StartedAt.Compare(a.session.StartedAt) // youngest first
	})
	return result
}

// still reports whether a session is dormant or dead: on its project's tab it goes after the live
// ones.
func still(session Session, now time.Time) bool {
	current := statusOf(session, now)
	return current == statusDormant || current == statusDead
}

// lead is the session a panel is ranked by: its own, or its project's loudest.
func (panel item) lead(now time.Time) Session {
	if panel.group != nil {
		return panel.group.loudest(now)
	}
	return panel.session
}

// byName orders project names A to Z, ignoring case.
func byName(a, b string) int {
	if order := strings.Compare(strings.ToLower(a), strings.ToLower(b)); order != 0 {
		return order
	}
	return strings.Compare(a, b)
}

// box is a rectangle on the content, in columns and rows.
type box struct{ x, y, width, height int }

func (area box) contains(x, y int) bool {
	return x >= area.x && x < area.x+area.width && y >= area.y && y < area.y+area.height
}

// placed is a panel and where it is.
type placed struct {
	panel item
	area  box
}

// arrangement is the content of the grid, taller than the screen when there are many panels, and
// where every panel is on it.
type arrangement struct {
	lines  []string
	panels []placed
}

// arrange lays the panels out in rows that fill width.
func (theme theme) arrange(panels []item, width int, selectedID string, now time.Time) arrangement {
	grid := newLayout(width, 0)
	var result arrangement
	for start := 0; start < len(panels); start += grid.columns {
		var row []string
		for column, panel := range panels[start:min(start+grid.columns, len(panels))] {
			selected := panel.id == selectedID
			if panel.group != nil {
				row = append(row, theme.projectPanel(*panel.group, grid.panelWidth, selected, now))
			} else {
				row = append(row, theme.panel(panel.session, panel.session.label(), grid.panelWidth, selected, now))
			}
			result.panels = append(result.panels, placed{
				panel: panel,
				area:  box{x: column * grid.panelWidth, y: start / grid.columns * panelHeight, width: grid.panelWidth, height: panelHeight},
			})
		}
		result.lines = append(result.lines, strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, row...), "\n")...)
	}
	return result
}

// projectPanel draws a project with several sessions: the session that most needs a person in
// large type, a cell per session beside it, then counts.
func (theme theme) projectPanel(group group, width int, selected bool, now time.Time) string {
	inner := max(width-4, 1)
	loudest := group.loudest(now)
	stateStyle := lipgloss.NewStyle().Foreground(theme.statusColour(loudest, now)).Bold(true)
	big := [bigRows]string{"", theme.glyphs.missing, ""}
	if !loudest.Since.IsZero() {
		big = theme.big(duration(now.Sub(loudest.Since)))
	}
	cells := theme.cells(group.sessions, now)
	labelWidth := inner - 2 - lipgloss.Width(big[0]) - 2 - lipgloss.Width(cells[0]) - 2
	label := func(text string, style lipgloss.Style) string {
		if labelWidth < 4 || text == "" {
			return ""
		}
		return "  " + style.Render(truncate(text, labelWidth, theme.glyphs.ellipsis))
	}
	withCells := func(left string, row int) string {
		return pad(left, inner-lipgloss.Width(cells[row])) + cells[row]
	}

	var tokens, rate int64
	subagents := 0
	for _, session := range group.sessions {
		tokens += session.Tokens.Total()
		rate += session.TokensPerMinute
		subagents += session.RunningSubagents()
	}
	countSegments := theme.statusCounts(group.sessions, now)
	rows := []string{
		withCells("  "+stateStyle.Render(big[0]), 0),
		withCells(stateStyle.Render(theme.sessionIcon(loudest, now))+" "+stateStyle.Render(big[1])+label(sessionWord(loudest, now), stateStyle), 1),
		withCells("  "+stateStyle.Render(big[2])+label(loudest.labelInProject(), theme.faint), 2),
		"",
		line(inner, countSegments...),
		line(inner,
			segment{text: plural(len(group.sessions), "session"), style: theme.faint},
			segment{text: theme.glyphs.agents + " " + plural(subagents, "sub-agent") + " running", style: theme.faint},
		),
		line(inner,
			segment{text: theme.glyphs.tokens + " " + count(tokens), style: theme.faint},
			segment{text: count(rate) + "/min", style: theme.faint},
			segment{text: "enter: open", style: theme.faint},
		),
	}
	border := lipgloss.DoubleBorder() // a project, not a session
	if selected {
		border = lipgloss.ThickBorder()
	}
	return theme.frame(group.project, rows, width, border, theme.borderColour(loudest, selected, now))
}

// The mini grid of a project panel holds at most maxCells cells; the last one counts the rest.
const maxCells = 9

// cells draws a cell per session, in the state's colour (grey once dormant) with its icon: two across for up to four
// sessions, three across beyond. The three rows are equally wide.
func (theme theme) cells(sessions []Session, now time.Time) [bigRows]string {
	across := 2
	if len(sessions) > 4 {
		across = 3
	}
	var rows [bigRows]string
	for index, session := range sessions {
		if index >= maxCells {
			break
		}
		text := " " + theme.sessionIcon(session, now) + " "
		style := lipgloss.NewStyle().Background(theme.statusColour(session, now)).Foreground(lipgloss.Color("16")).Bold(true)
		if index == maxCells-1 && len(sessions) > maxCells {
			text = fmt.Sprintf("+%-2d", len(sessions)-maxCells+1)
			style = theme.faint
		}
		row := index / across
		if index%across > 0 {
			rows[row] += " "
		}
		rows[row] += style.Render(text)
	}
	width := across*3 + across - 1
	for row := range rows {
		rows[row] = pad(rows[row], width)
	}
	return rows
}

// tab is one tab: all sessions, or one project's.
type tab struct {
	project string // "" for all
	label   string
	count   int
	waiting int // sessions that need a person
}

// tabsFor lists the ALL tab, then a tab per project, A to Z, as the panels on ALL are.
func tabsFor(sessions []Session, now time.Time) []tab {
	tabs := []tab{{label: "ALL"}}
	groups := groupByProject(sessions)
	slices.SortStableFunc(groups, func(a, b group) int { return byName(a.project, b.project) })
	for _, group := range groups {
		tabs = append(tabs, tab{project: group.project, label: group.project})
	}
	for _, session := range sessions {
		for index := range tabs {
			if tabs[index].project == "" || tabs[index].project == session.project() {
				tabs[index].count++
				if statusOf(session, now) == statusNeedsYou {
					tabs[index].waiting++
				}
			}
		}
	}
	return tabs
}

// placedTab is where a tab is in the tab strip.
type placedTab struct {
	project string
	from    int // first column
	to      int // one past the last column
}

// tabRows is the height of the tab strip.
const tabRows = 3

// tabBorder is a tab's border, after Charm's own tab examples: an inactive tab stands on the
// strip's baseline, and the active one is open at the bottom, joined to the content below.
func tabBorder(active bool) lipgloss.Border {
	border := lipgloss.RoundedBorder()
	if active {
		border.BottomLeft, border.Bottom, border.BottomRight = "┘", " ", "└"
	} else {
		border.BottomLeft, border.Bottom, border.BottomRight = "┴", "─", "┴"
	}
	return border
}

// tabLabel is the longest label a tab shows.
const tabLabel = 28

// tab draws one tab: its project, how many sessions it has, and how many of those need a person.
func (theme theme) tab(item tab, active bool) string {
	label, border := theme.faint, colourFrame
	if item.waiting > 0 {
		label = lipgloss.NewStyle().Foreground(colourNeedsYou).Bold(true)
	}
	if active {
		label, border = lipgloss.NewStyle().Bold(true), colourSelected
	}
	content := label.Render(truncate(item.label, tabLabel, theme.glyphs.ellipsis)) + theme.faint.Render(" "+strconv.Itoa(item.count))
	if item.waiting > 0 {
		content += " " + lipgloss.NewStyle().Foreground(colourNeedsYou).Bold(true).Render(theme.glyphs.needsYou+strconv.Itoa(item.waiting))
	}
	return lipgloss.NewStyle().Border(tabBorder(active)).BorderForeground(border).Padding(0, 1).Render(content)
}

// tabStrip draws the tabs on a baseline as wide as the screen, and where each one is. When they
// do not all fit, the strip scrolls to keep the active tab in view and counts the ones left out.
func (theme theme) tabStrip(tabs []tab, active string, width int) (string, []placedTab) {
	rendered := make([]string, len(tabs))
	widths := make([]int, len(tabs))
	activeIndex := 0
	for index, item := range tabs {
		rendered[index] = theme.tab(item, item.project == active)
		widths[index] = lipgloss.Width(rendered[index])
		if item.project == active {
			activeIndex = index
		}
	}
	const lead, note = 1, 8 // a column of baseline before the first tab; room for "+N more"
	room := width - lead - note
	sum := func(from, to int) int {
		total := 0
		for _, tabWidth := range widths[from:to] {
			total += tabWidth
		}
		return total
	}
	first := 0
	for first < activeIndex && sum(first, activeIndex+1) > room {
		first++
	}
	last := first
	for last < len(tabs) && sum(first, last+1) <= room {
		last++
	}
	last = max(last, min(first+1, len(tabs)))

	edge := lipgloss.NewStyle().Foreground(colourFrame)
	parts := []string{" \n \n" + edge.Render("─")}
	places := make([]placedTab, 0, last-first)
	column := lead
	for index := first; index < last; index++ {
		parts = append(parts, rendered[index])
		places = append(places, placedTab{project: tabs[index].project, from: column, to: column + widths[index]})
		column += widths[index]
	}
	gapWidth := max(width-column, 0)
	middle := ""
	if hidden := first + len(tabs) - last; hidden > 0 {
		middle = fmt.Sprintf(" +%d more", hidden)
	}
	if hint := "tab " + theme.glyphs.separator + " shift+tab "; lipgloss.Width(middle)+lipgloss.Width(hint) <= gapWidth {
		middle = pad(middle, gapWidth-lipgloss.Width(hint)) + hint
	}
	middle = truncate(middle, gapWidth, "")
	parts = append(parts, strings.Repeat(" ", gapWidth)+"\n"+theme.faint.Render(pad(middle, gapWidth))+"\n"+edge.Render(strings.Repeat("─", gapWidth)))
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...), places
}
