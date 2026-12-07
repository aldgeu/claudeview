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

// glyphs are the symbols the dashboard draws with. Every one is a single column wide, and none is
// an emoji, so that columns line up in every terminal.
type glyphs struct {
	needsYou, yourTurn, working, ended, unknown string
	dormant                                     string
	model, agents, tokens, cache, age, host     string
	lastMessage                                 string
	branch, lastBranch                          string // the tree of a conversation's sub-agents
	barFull, barEmpty, barTick                  string
	above, below, separator, ellipsis, missing  string
	full, upper, lower                          string // the halves of a cell, for the large digits
}

func unicodeGlyphs() glyphs {
	return glyphs{
		needsYou: "▲", yourTurn: "✓", working: "●", ended: "✕", unknown: "?", dormant: "◌",
		model: "◆", agents: "⋔", tokens: "Σ", cache: "◔", age: "◷", host: "▣", lastMessage: "✎",
		branch: "├", lastBranch: "└",
		barFull: "▓", barEmpty: "░", barTick: "┃",
		above: "▲", below: "▼", separator: "·", ellipsis: "…", missing: "–",
		full: "█", upper: "▀", lower: "▄",
	}
}

func asciiGlyphs() glyphs {
	return glyphs{
		needsYou: "!", yourTurn: "v", working: "*", ended: "x", unknown: "?", dormant: "o",
		model: "m", agents: "a", tokens: "t", cache: "c", age: "u", host: "h", lastMessage: "l",
		branch: "|", lastBranch: "`",
		barFull: "#", barEmpty: ".", barTick: "|",
		above: "^", below: "v", separator: "-", ellipsis: "~", missing: "-",
		full: "#", upper: `"`, lower: "_",
	}
}

// The colours: a tropical sunset, from pale yellow through peach, coral and pink to lavender, a
// lagoon blue for work in progress, and greys for what is still. Bubble Tea lowers them to what
// the terminal can show, or drops them when NO_COLOR is set. A session's colour comes from its
// status, through status.colour alone.
var (
	colourQuiet    = lipgloss.Color("#8A8A8A") // grey: small text
	colourFrame    = lipgloss.Color("#5E5873") // dusky lavender: the tab strip
	colourSelected = lipgloss.Color("#F25AAA") // hibiscus pink: the selection
	colourWarning  = lipgloss.Color("#FFAA50") // peach: plan mode, a cache about to expire
	colourWorking  = statusWorking.colour()
	colourNeedsYou = statusNeedsYou.colour()
)

// status is how a session looks: its state, unless it has gone dormant or dead.
type status int

// The statuses, loudest first.
const (
	statusNeedsYou status = iota
	statusYourTurn
	statusWorking
	statusDormant // no message for dormantAfter, or the prompt cache expired
	statusDead    // ended, not known, or no message for deadAfter
)

// colour is the one mapping from status to colour. The large number, the state icon and word, the
// panel's border and the session's cell in a project panel all take their colour from here.
func (current status) colour() color.Color {
	switch current {
	case statusNeedsYou:
		return lipgloss.Color("#FF6E6E") // coral
	case statusYourTurn:
		return lipgloss.Color("#FFD27A") // sunshine yellow
	case statusWorking:
		return lipgloss.Color("#4FC3F7") // lagoon blue
	case statusDormant:
		return lipgloss.Color("#7E7799") // dusky lavender grey
	default:
		return lipgloss.Color("#5C5C5C") // dark grey: dead
	}
}

// stateStatus is the status of a state, before dormancy is taken into account.
func stateStatus(state State) status {
	switch state {
	case StateNeedsYou:
		return statusNeedsYou
	case StateYourTurn:
		return statusYourTurn
	case StateWorking:
		return statusWorking
	default:
		return statusDead
	}
}

// statusOf is the status of a session at now. The checks run in this order:
//  1. ended or not known: dead;
//  2. working, or with a sub-agent at work: live, whatever the time since its last message,
//     because a long tool call writes nothing, and the session list says it is busy;
//  3. silent for over deadAfter (or never prompted for that long): dead;
//  4. silent for over dormantAfter, or its prompt cache expired: dormant;
//  5. otherwise its state: needs you or your turn.
func statusOf(session Session, now time.Time) status {
	switch {
	case session.State == StateEnded, session.State == StateUnknown:
		return statusDead
	case session.State == StateWorking, session.RunningSubagents() > 0:
		return stateStatus(session.State)
	case session.Dead(now):
		return statusDead
	case session.Dormant(now):
		return statusDormant
	default:
		return stateStatus(session.State)
	}
}

// label names a status in a count, such as "3 your turn".
func (current status) label() string {
	switch current {
	case statusNeedsYou:
		return "need you"
	case statusYourTurn:
		return "your turn"
	case statusWorking:
		return "working"
	case statusDormant:
		return "dormant"
	default:
		return "dead"
	}
}

// statuses lists the statuses, loudest first.
var statuses = []status{statusNeedsYou, statusYourTurn, statusWorking, statusDormant, statusDead}

// statusIcon is the icon of a status in a count.
func (theme theme) statusIcon(current status) string {
	switch current {
	case statusNeedsYou:
		return theme.glyphs.needsYou
	case statusYourTurn:
		return theme.glyphs.yourTurn
	case statusWorking:
		return theme.glyphs.working
	case statusDormant:
		return theme.glyphs.dormant
	default:
		return theme.glyphs.ended
	}
}

// statusCounts counts the sessions per status, as coloured segments, loudest first.
func (theme theme) statusCounts(sessions []Session, now time.Time) []segment {
	counts := map[status]int{}
	for _, session := range sessions {
		counts[statusOf(session, now)]++
	}
	var segments []segment
	for _, current := range statuses {
		if counts[current] > 0 {
			style := lipgloss.NewStyle().Foreground(current.colour())
			if current == statusNeedsYou {
				style = style.Bold(true)
			}
			segments = append(segments, segment{text: fmt.Sprintf("%s %d %s", theme.statusIcon(current), counts[current], current.label()), style: style})
		}
	}
	return segments
}

// statusColour is the colour of a session: of its state, or of its dormancy or death.
func (theme theme) statusColour(session Session, now time.Time) color.Color {
	return statusOf(session, now).colour()
}

// borderColour is the border of a session's panel: its status colour, or the selection's pink for
// a selected panel that is dormant or dead, which would otherwise be hard to find.
func (theme theme) borderColour(session Session, selected bool, now time.Time) color.Color {
	if selected {
		if current := statusOf(session, now); current == statusDormant || current == statusDead {
			return colourSelected
		}
	}
	return theme.statusColour(session, now)
}

// sunset is the gradient the app's name is drawn in.
var sunset = [][3]float64{
	{255, 240, 140}, // pale yellow
	{255, 170, 80},  // peach
	{255, 110, 110}, // coral
	{240, 90, 170},  // pink
	{150, 90, 220},  // lavender
}

// sunsetAt is the colour at position (0 to 1) along the sunset gradient.
func sunsetAt(position float64) color.Color {
	position = min(max(position, 0), 1) * float64(len(sunset)-1)
	stop := min(int(position), len(sunset)-2)
	fraction := position - float64(stop)
	from, to := sunset[stop], sunset[stop+1]
	mix := func(channel int) int {
		return int(from[channel] + (to[channel]-from[channel])*fraction + 0.5)
	}
	return lipgloss.Color(fmt.Sprintf("#%02X%02X%02X", mix(0), mix(1), mix(2)))
}

// gradient draws text in bold, its letters running through the sunset.
func gradient(text string) string {
	letters := []rune(text)
	var result strings.Builder
	for index, letter := range letters {
		position := 0.0
		if len(letters) > 1 {
			position = float64(index) / float64(len(letters)-1)
		}
		result.WriteString(lipgloss.NewStyle().Foreground(sunsetAt(position)).Bold(true).Render(string(letter)))
	}
	return result.String()
}

// How long a session can go without a message before its state is drawn grey (dormant), and before
// it is shown as dead.
const (
	dormantAfter = 30 * time.Minute
	deadAfter    = time.Hour
)

// theme draws the dashboard's parts.
type theme struct {
	glyphs glyphs
	bold   lipgloss.Style
	faint  lipgloss.Style
	warn   lipgloss.Style
}

func newTheme(ascii bool) theme {
	symbols := unicodeGlyphs()
	if ascii {
		symbols = asciiGlyphs()
	}
	return theme{
		glyphs: symbols,
		bold:   lipgloss.NewStyle().Bold(true),
		faint:  lipgloss.NewStyle().Foreground(colourQuiet),
		warn:   lipgloss.NewStyle().Foreground(colourWarning).Bold(true),
	}
}

// colour is the colour of a state, as the header and the counts show it.
func (theme theme) colour(state State) color.Color {
	return stateStatus(state).colour()
}

func (theme theme) icon(state State) string {
	switch state {
	case StateNeedsYou:
		return theme.glyphs.needsYou
	case StateYourTurn:
		return theme.glyphs.yourTurn
	case StateWorking:
		return theme.glyphs.working
	case StateEnded:
		return theme.glyphs.ended
	default:
		return theme.glyphs.unknown
	}
}

// diedSilent reports whether a listed session shows as dead because it has been silent too long.
func (session Session) diedSilent(now time.Time) bool {
	return statusOf(session, now) == statusDead && session.State != StateEnded && session.State != StateUnknown
}

// sessionIcon is the icon of a session's state; a dead session has the ended icon.
func (theme theme) sessionIcon(session Session, now time.Time) string {
	if session.diedSilent(now) {
		return theme.glyphs.ended
	}
	return theme.icon(session.State)
}

// sessionWord names a session's state in a panel: DEAD for a dead session.
func sessionWord(session Session, now time.Time) string {
	if session.diedSilent(now) {
		return "DEAD"
	}
	return word(session.State)
}

// sessionReason is what a panel shows below the state word: for a dead session the state it died
// in, as "was your turn", and for a session never prompted that it has no messages.
func sessionReason(session Session, now time.Time) string {
	switch {
	case session.diedSilent(now) && session.Unused():
		return "never used"
	case session.Unused() && session.Reason == "":
		return "no messages yet"
	case !session.diedSilent(now):
		return session.Reason
	}
	reason := "was " + strings.ToLower(word(session.State))
	if session.Reason != "" {
		reason += ": " + session.Reason
	}
	return reason
}

// word names a state in a panel.
func word(state State) string {
	switch state {
	case StateNeedsYou:
		return "NEEDS YOU"
	case StateYourTurn:
		return "YOUR TURN"
	case StateWorking:
		return "WORKING"
	case StateEnded:
		return "ENDED"
	default:
		return "UNKNOWN"
	}
}

// digits are the large digits: 3 columns by 5 rows, # for a lit cell.
var digits = [10][5]string{
	{"###", "#.#", "#.#", "#.#", "###"},
	{".#.", "##.", ".#.", ".#.", "###"},
	{"###", "..#", "###", "#..", "###"},
	{"###", "..#", "###", "..#", "###"},
	{"#.#", "#.#", "###", "..#", "..#"},
	{"###", "#..", "###", "..#", "###"},
	{"###", "#..", "###", "#.#", "###"},
	{"###", "..#", "..#", "..#", "..#"},
	{"###", "#.#", "###", "#.#", "###"},
	{"###", "#.#", "###", "..#", "###"},
}

// bigRows is the height of large text, in terminal rows.
const bigRows = 3

// big draws text three rows tall: digits in half-block cells, so that each row holds two rows of a
// digit, and anything else (the units of a duration) in normal size on the bottom row, where it
// lines up with the digits' foot. All rows are equally wide.
func (theme theme) big(text string) [bigRows]string {
	var rows [bigRows]string
	for index, character := range text {
		isDigit := character >= '0' && character <= '9'
		if index > 0 && isDigit { // a gap before every digit but the first; a unit hugs its number
			for row := range rows {
				rows[row] += " "
			}
		}
		if !isDigit {
			rows[0] += " "
			rows[1] += " "
			rows[2] += string(character)
			continue
		}
		// The glyph sits in pixel rows 1 to 5 of 6, so its foot is the bottom of the last row.
		pixels := append([]string{"..."}, digits[character-'0'][:]...)
		for row := range rows {
			top, bottom := pixels[2*row], pixels[2*row+1]
			for column := range 3 {
				rows[row] += theme.cell(top[column] == '#', bottom[column] == '#')
			}
		}
	}
	return rows
}

// cell is the half-block character for a cell whose top and bottom halves are lit or not.
func (theme theme) cell(top, bottom bool) string {
	switch {
	case top && bottom:
		return theme.glyphs.full
	case top:
		return theme.glyphs.upper
	case bottom:
		return theme.glyphs.lower
	default:
		return " "
	}
}
