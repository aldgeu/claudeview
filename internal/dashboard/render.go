// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package dashboard

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// The grid's geometry. A panel is panelHeight rows tall, never narrower than minPanelWidth, and
// at most maxColumns panels sit side by side.
const (
	panelHeight   = 9
	minPanelWidth = 38
	maxColumns    = 4
)

// layout is how the grid fits the terminal.
type layout struct {
	columns     int // panels per row
	panelWidth  int // columns of one panel, its border included
	visibleRows int // rows of panels that fit
}

func newLayout(width, height int) layout {
	columns := min(max(width/minPanelWidth, 1), maxColumns)
	return layout{
		columns:     columns,
		panelWidth:  max(width/columns, 20),
		visibleRows: max((height-2)/panelHeight, 1), // the header and footer take a row each
	}
}

// segment is a piece of a line of small text, with its style.
type segment struct {
	text  string
	style lipgloss.Style
}

// line joins segments with two spaces, leaving out those that no longer fit in width.
func line(width int, segments ...segment) string {
	var parts []string
	used := 0
	for _, part := range segments {
		if part.text == "" {
			continue
		}
		partWidth := lipgloss.Width(part.text)
		if len(parts) > 0 {
			partWidth += 2
		}
		if used+partWidth > width {
			break
		}
		parts = append(parts, part.style.Render(part.text))
		used += partWidth
	}
	return strings.Join(parts, "  ")
}

// panel draws one session: the state and how long it has lasted in large type, the context in
// bold, and the rest small.
func (theme theme) panel(session Session, title string, width int, selected bool, now time.Time) string {
	inner := max(width-4, 1)
	stateColour := theme.statusColour(session, now)
	stateStyle := lipgloss.NewStyle().Foreground(stateColour).Bold(true)
	big := [bigRows]string{"", theme.glyphs.missing, ""}
	if !session.Since.IsZero() {
		big = theme.big(duration(now.Sub(session.Since)))
	}
	labelWidth := inner - 2 - lipgloss.Width(big[0]) - 2
	label := func(text string, style lipgloss.Style) string {
		if labelWidth < 4 || text == "" {
			return ""
		}
		return "  " + style.Render(truncate(text, labelWidth, theme.glyphs.ellipsis))
	}
	rows := []string{
		"  " + stateStyle.Render(big[0]),
		stateStyle.Render(theme.sessionIcon(session, now)) + " " + stateStyle.Render(big[1]) + label(sessionWord(session, now), stateStyle),
		"  " + stateStyle.Render(big[2]) + label(sessionReason(session, now), theme.faint),
		theme.subagentLine(session, inner),
		theme.contextLine(session, inner),
		theme.identityLine(session, inner),
		theme.usageLine(session, inner, now),
	}
	border := lipgloss.RoundedBorder()
	if selected {
		border = lipgloss.ThickBorder()
	}
	return theme.frame(title, rows, width, border, theme.borderColour(session, selected, now))
}

// frame draws rows inside a border of width columns, with title in the top edge.
func (theme theme) frame(title string, rows []string, width int, border lipgloss.Border, colour color.Color) string {
	inner := max(width-4, 1)
	edge := lipgloss.NewStyle().Foreground(colour)
	title = truncate(title, inner-2, theme.glyphs.ellipsis)
	var top string
	if title == "" {
		top = edge.Render(border.TopLeft + strings.Repeat(border.Top, max(width-2, 0)) + border.TopRight)
	} else {
		fill := max(width-5-lipgloss.Width(title), 0)
		top = edge.Render(border.TopLeft+border.Top+" ") + theme.bold.Render(title) +
			edge.Render(" "+strings.Repeat(border.Top, fill)+border.TopRight)
	}
	lines := make([]string, 0, len(rows)+2)
	lines = append(lines, top)
	clip := lipgloss.NewStyle().MaxWidth(inner)
	for _, row := range rows {
		lines = append(lines, edge.Render(border.Left)+" "+pad(clip.Render(row), inner)+" "+edge.Render(border.Right))
	}
	lines = append(lines, edge.Render(border.BottomLeft+strings.Repeat(border.Bottom, max(width-2, 0))+border.BottomRight))
	return strings.Join(lines, "\n")
}

// contextLine is the medium line: how full the context window is.
func (theme theme) contextLine(session Session, width int) string {
	const label = "ctx "
	switch {
	case !session.HasTranscript:
		return theme.bold.Render(label + theme.glyphs.missing)
	case session.ContextWindow <= 0:
		return theme.bold.Render(label + count(session.ContextTokens) + " tokens")
	}
	percent := session.ContextTokens * 100 / session.ContextWindow
	suffix := fmt.Sprintf(" %d%% of %s", percent, count(session.ContextWindow))
	barWidth := min(20, width-len(label)-len(suffix))
	if barWidth < 4 {
		return theme.bold.Render(strings.TrimSpace(label + suffix))
	}
	return theme.bold.Render(label) + theme.bar(session, barWidth) + theme.bold.Render(suffix)
}

// bar draws the share of the context window in use, with a tick where the latest automatic
// compaction ran.
func (theme theme) bar(session Session, width int) string {
	filled := int(min(session.ContextTokens*int64(width)/session.ContextWindow, int64(width)))
	if filled == 0 && session.ContextTokens > 0 {
		filled = 1
	}
	tick := -1
	if session.AutoCompactedAt > 0 {
		tick = int(min(session.AutoCompactedAt*int64(width)/session.ContextWindow, int64(width-1)))
	}
	var builder strings.Builder
	for cell := range width {
		switch {
		case cell == tick:
			builder.WriteString(theme.warn.Render(theme.glyphs.barTick))
		case cell < filled:
			builder.WriteString(theme.bold.Render(theme.glyphs.barFull))
		default:
			builder.WriteString(theme.faint.Render(theme.glyphs.barEmpty))
		}
	}
	return builder.String()
}

// identityLine is small: the model, plan mode, and the app the session runs in.
func (theme theme) identityLine(session Session, width int) string {
	model := session.Model
	if model == "" {
		model = theme.glyphs.missing
	}
	var plan, host segment
	if session.PlanMode() {
		plan = segment{text: "PLAN", style: theme.warn}
	}
	if name := session.Host(); name != "" {
		host = segment{text: theme.glyphs.host + " " + name, style: theme.faint}
	}
	return line(width,
		segment{text: theme.glyphs.model + " " + model, style: theme.faint},
		plan,
		host,
	)
}

// subagentLine hangs the main conversation's running sub-agents below it: how many, and of which
// types. It is empty when the conversation has none.
func (theme theme) subagentLine(session Session, width int) string {
	if len(session.Subagents) == 0 {
		return ""
	}
	running := session.RunningSubagents()
	done := len(session.Subagents) - running
	lead := theme.faint.Render(theme.glyphs.lastBranch+theme.glyphs.agents) + " "
	if running == 0 {
		return lead + theme.faint.Render(truncate(plural(done, "sub-agent")+" done", width-3, theme.glyphs.ellipsis))
	}
	text := plural(running, "sub-agent") + " running"
	types := strings.Join(session.RunningTypes(), ", ")
	rendered := lipgloss.NewStyle().Foreground(colourWorking).Render(text)
	if room := width - 3 - lipgloss.Width(text) - 2; types != "" && room >= 4 {
		rendered += "  " + theme.faint.Render(truncate(types, room, theme.glyphs.ellipsis))
	}
	return lead + rendered
}

// usageLine is small: tokens, the prompt cache, and the session's age.
func (theme theme) usageLine(session Session, width int, now time.Time) string {
	tokens := theme.glyphs.missing
	if session.HasTranscript {
		tokens = count(session.Tokens.Total())
	}
	var age, last segment
	if !session.StartedAt.IsZero() {
		age = segment{text: theme.glyphs.age + " " + duration(now.Sub(session.StartedAt)), style: theme.faint}
	}
	if !session.LastMessageAt.IsZero() {
		last = segment{text: theme.glyphs.lastMessage + " " + duration(now.Sub(session.LastMessageAt)), style: theme.faint}
	}
	return line(width,
		segment{text: theme.glyphs.tokens + " " + tokens, style: theme.faint},
		theme.cacheSegment(session, now),
		last,
		age,
	)
}

// cacheSegment shows how long the prompt cache stays warm. While a session works, every request
// renews it, so it is shown only while the session waits.
func (theme theme) cacheSegment(session Session, now time.Time) segment {
	if session.State == StateWorking || session.CacheLifetime <= 0 || session.CacheRenewedAt.IsZero() {
		return segment{}
	}
	left := session.CacheRenewedAt.Add(session.CacheLifetime).Sub(now)
	switch {
	case left <= 0:
		return segment{text: theme.glyphs.cache + " cold", style: theme.faint}
	case left < session.CacheLifetime/4:
		return segment{text: theme.glyphs.cache + " " + duration(left+time.Minute-1), style: theme.warn}
	default:
		return segment{text: theme.glyphs.cache + " " + duration(left+time.Minute-1), style: theme.faint}
	}
}

// header counts the sessions per status, and the combined token rate.
func (theme theme) header(sessions []Session, width int, now time.Time) string {
	var rate int64
	for _, session := range sessions {
		rate += session.TokensPerMinute
	}
	parts := append([]segment{{text: gradient("claudeview")}}, theme.statusCounts(sessions, now)...)
	left := line(width, parts...)
	right := theme.faint.Render(theme.glyphs.tokens + " " + count(rate) + "/min")
	if lipgloss.Width(left)+2+lipgloss.Width(right) > width {
		return left
	}
	return pad(left, width-lipgloss.Width(right)) + right
}

// footer says what is outside the visible rows, and which keys there are.
func (theme theme) footer(left string, width int) string {
	keys := theme.faint.Render("arrows move " + theme.glyphs.separator + " enter open " + theme.glyphs.separator +
		" tab project " + theme.glyphs.separator + " s sort " + theme.glyphs.separator + " ? help " + theme.glyphs.separator + " q quit")
	if lipgloss.Width(left)+2+lipgloss.Width(keys) > width {
		return truncate(left, width, theme.glyphs.ellipsis)
	}
	return pad(left, width-lipgloss.Width(keys)) + keys
}

// detail shows everything known about one session.
func (theme theme) detail(session Session, width int, now time.Time) string {
	width = min(width, 100)
	inner := max(width-4, 1)
	unknown := theme.glyphs.missing
	or := theme.orMissing
	state := theme.sessionIcon(session, now) + " " + strings.ToLower(sessionWord(session, now))
	if reason := sessionReason(session, now); reason != "" {
		state += " " + theme.glyphs.separator + " " + reason
	}
	if !session.Since.IsZero() {
		state += " " + theme.glyphs.separator + " for " + duration(now.Sub(session.Since))
	}
	started := unknown
	if !session.StartedAt.IsZero() {
		started = session.StartedAt.Local().Format("Mon 15:04") + " (" + duration(now.Sub(session.StartedAt)) + " ago)"
	}
	model := or(session.Model)
	if session.ModelID != "" && session.ModelID != session.Model {
		model += " (" + session.ModelID + ")"
	}
	contextText, tokensText, rateText, cacheText := unknown, unknown, unknown, unknown
	if session.HasTranscript {
		contextText = count(session.ContextTokens) + " tokens"
		if session.ContextWindow > 0 {
			contextText += fmt.Sprintf(" of %s (%d%%)", count(session.ContextWindow), session.ContextTokens*100/session.ContextWindow)
		}
		if session.AutoCompactedAt > 0 {
			contextText += " " + theme.glyphs.separator + " last automatic compaction at " + count(session.AutoCompactedAt)
		}
		tokens := session.Tokens
		tokensText = fmt.Sprintf("%s: input %s, output %s, cache read %s, cache write %s",
			count(tokens.Total()), count(tokens.Input), count(tokens.Output), count(tokens.CacheRead), count(tokens.CacheWrite))
		rateText = count(session.TokensPerMinute) + " tokens a minute, over the last 5 minutes"
	}
	if session.CacheLifetime > 0 && !session.CacheRenewedAt.IsZero() {
		expires := session.CacheRenewedAt.Add(session.CacheLifetime)
		cacheText = lifetime(session.CacheLifetime) + " lifetime " + theme.glyphs.separator + " "
		if left := expires.Sub(now); left > 0 {
			cacheText += "warm until " + expires.Local().Format("15:04") + " (" + duration(left+time.Minute-1) + ")"
		} else {
			cacheText += "cold since " + expires.Local().Format("15:04")
		}
	}
	lastMessage := unknown
	if !session.LastMessageAt.IsZero() {
		lastMessage = session.LastMessageAt.Local().Format("Mon 15:04") + " (" + duration(now.Sub(session.LastMessageAt)) + " ago)"
		if session.Dormant(now) {
			lastMessage += " " + theme.glyphs.separator + " dormant"
		}
	}
	running := session.RunningSubagents()
	subagents := fmt.Sprintf("%d running, %d done", running, len(session.Subagents)-running)
	if len(session.Subagents) == 0 {
		subagents = "none"
	}
	host := or(session.Host())
	if session.Entrypoint != "" && session.Host() != session.Entrypoint {
		host += " (" + session.Entrypoint + ")"
	}
	fields := [][2]string{
		{"state", state},
		{"name", or(session.Name)},
		{"title", or(session.Title)},
		{"directory", or(session.Directory)},
		{"session", or(session.ID)},
		{"runs in", host},
		{"started", started},
		{"last msg", lastMessage},
		{"model", model},
		{"mode", or(session.PermissionMode)},
		{"context", contextText},
		{"tokens", tokensText},
		{"rate", rateText},
		{"cache", cacheText},
		{"sub-agents", subagents},
	}
	rows := make([]string, 0, len(fields)+len(session.Subagents)+1)
	for _, field := range fields {
		rows = append(rows, theme.faint.Render(fmt.Sprintf("%-10s", field[0]))+" "+truncate(field[1], inner-11, theme.glyphs.ellipsis))
	}
	rows = append(rows, theme.subagentTree(session.Subagents, inner)...)
	rows = append(rows, "", theme.faint.Render("esc back "+theme.glyphs.separator+" q quit"))
	return theme.frame(session.label(), rows, width, lipgloss.RoundedBorder(), theme.statusColour(session, now))
}

// orMissing is text, or the sign for an unknown value when it is empty.
func (theme theme) orMissing(text string) string {
	if text == "" {
		return theme.glyphs.missing
	}
	return text
}

// subagentTree draws the main conversation's sub-agents as its branches, a sub-agent's own below
// it: state, type, model, whether it runs in the background, and its task.
func (theme theme) subagentTree(subagents []Subagent, width int) []string {
	rows := make([]string, 0, len(subagents))
	for index, subagent := range subagents {
		branch := theme.glyphs.branch
		if index == len(subagents)-1 {
			branch = theme.glyphs.lastBranch
		}
		icon, style := theme.icon(StateEnded), theme.faint
		if subagent.Running {
			icon, style = theme.icon(StateWorking), lipgloss.NewStyle().Foreground(colourWorking)
		}
		indent := strings.Repeat("  ", max(subagent.Depth-1, 0))
		details := theme.orMissing(subagent.Model)
		if subagent.Background {
			details += " " + theme.glyphs.separator + " background"
		}
		if subagent.Description != "" {
			details += " " + theme.glyphs.separator + " " + subagent.Description
		}
		lead := strings.Repeat(" ", 11) + indent + theme.faint.Render(branch) + " " + style.Render(icon) + " "
		rows = append(rows, lead+truncate(theme.orMissing(subagent.Type)+"  "+theme.faint.Render(details), width-lipgloss.Width(lead), theme.glyphs.ellipsis))
	}
	return rows
}

// help explains the symbols and keys.
func (theme theme) help(width int, interval time.Duration) string {
	width = min(width, 72)
	symbols := theme.glyphs
	rows := []string{
		theme.bold.Render("States, loudest first"),
		lipgloss.NewStyle().Foreground(colourNeedsYou).Render(symbols.needsYou) + "  needs you: waiting for a permission or an answer",
		lipgloss.NewStyle().Foreground(theme.colour(StateYourTurn)).Render(symbols.yourTurn) + "  your turn: finished, waiting for the next prompt",
		lipgloss.NewStyle().Foreground(colourWorking).Render(symbols.working) + "  working",
		theme.faint.Render(symbols.ended) + "  ended: a background session that stopped",
		"   The large number is how long the session has been in its state. It turns",
		"   grey when the session is dormant: no message for 30 minutes, or its prompt",
		"   cache has expired.",
		"",
		theme.bold.Render("Projects"),
		"On ALL a project with several sessions is one panel (double border): the",
		"session that most needs you in large type, a coloured cell per session, and",
		"counts. On ALL, opening any panel goes to its project's tab; there, opening",
		"a session shows its detail.",
		"",
		theme.bold.Render("In a panel"),
		"ctx  share of the model's context window in use; " + symbols.barTick + " marks the last",
		"     automatic compaction",
		symbols.model + "    model     PLAN  plan mode     " + symbols.host + "  the app it runs in",
		symbols.lastBranch + symbols.agents + "   the main conversation's sub-agents: how many run, and their types",
		symbols.tokens + "    tokens processed, sub-agents included",
		symbols.cache + "    prompt cache: time until it expires, shown while waiting",
		symbols.lastMessage + "    time since the last message, sub-agents included",
		symbols.age + "    session age          " + symbols.missing + "  not known",
		"",
		theme.bold.Render("Keys"),
		"arrows or hjkl  move        enter  open        s  needs-you-first",
		"tab, shift+tab  next tab    0-9    go to tab   ?  help",
		"pgup pgdn       page        click  select, switch tab   q  quit",
		"double click, o a VS Code session: bring its window to the front;",
		"                a project panel: open its tab",
		"",
		theme.faint.Render(fmt.Sprintf("Refreshes every %s. Reads only; starts VS Code only when you ask.", interval)),
	}
	return theme.frame("help", rows, width, lipgloss.RoundedBorder(), colourSelected)
}

// lifetime shows a cache lifetime, which is a whole number of hours or minutes: 1h, 5m.
func lifetime(span time.Duration) string {
	if span%time.Hour == 0 {
		return fmt.Sprintf("%dh", span/time.Hour)
	}
	return duration(span)
}
