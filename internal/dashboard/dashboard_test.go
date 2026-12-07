// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package dashboard

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var now = time.Date(2026, 12, 7, 9, 25, 0, 0, time.UTC)

// fixture is a mix of states and projects: two sessions in example-api, one each elsewhere.
func fixture() []Session {
	return []Session{
		{
			ID: "a1", Name: "login-flow", Directory: "/Users/example/code/example-api", Repository: "example-api", Branch: "feature/login",
			State: StateNeedsYou, Reason: "permission", Since: now.Add(-4 * time.Minute), StartedAt: now.Add(-134 * time.Minute),
			Entrypoint: "claude-vscode", Model: "fable-5.2", PermissionMode: "plan", HasTranscript: true, ContextTokens: 240_000, ContextWindow: 1_000_000,
			AutoCompactedAt: 367_000, Tokens: Tokens{CacheRead: 1_200_000}, TokensPerMinute: 18_000,
			CacheLifetime: time.Hour, CacheRenewedAt: now.Add(-49 * time.Minute),
			Subagents: []Subagent{
				{Type: "Explore", Description: "Find the handlers", Model: "haiku-5.5", Running: true, Background: true, Depth: 1},
				{Type: "general-purpose", Running: false, Depth: 1},
			},
		},
		{
			ID: "a2", Name: "docs", Directory: "/Users/example/code/example-api", Repository: "example-api", Branch: "main",
			State: StateWorking, Since: now.Add(-1 * time.Minute), StartedAt: now.Add(-20 * time.Minute),
			Model: "opus-5.5", HasTranscript: true, ContextTokens: 30_000, ContextWindow: 1_000_000,
		},
		{
			ID: "b1", Directory: "/Users/example/code/example-web", Repository: "example-web", Branch: "main",
			State: StateYourTurn, Since: now.Add(-12 * time.Minute), StartedAt: now.Add(-100 * time.Minute),
			HasTranscript: true, LastMessageAt: now.Add(-12 * time.Minute),
		},
		{
			ID: "c1", Directory: "/Users/example/notes", State: StateEnded, Reason: "failed", StartedAt: now.Add(-10 * time.Minute),
		},
	}
}

// plain strips the styling from rendered text.
func plain(text string) string { return ansi.ReplaceAllString(text, "") }

var ansi = regexp.MustCompile("\x1b\\[[0-9;:]*m")

// fakeSource returns fixed sessions.
type fakeSource struct{ sessions []Session }

func (source fakeSource) Collect(context.Context) ([]Session, error) { return source.sessions, nil }

// loaded builds a model that has received sessions and a window size.
func loaded(t *testing.T, sessions []Session, width, height int) model {
	t.Helper()
	m := newModel(t.Context(), fakeSource{}, Options{Now: func() time.Time { return now }})
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	next, _ = next.Update(refreshed{sessions: sessions})
	return next.(model)
}

func press(t *testing.T, m model, keys ...string) model {
	t.Helper()
	for _, key := range keys {
		next, _ := m.key(key)
		m = next.(model)
	}
	return m
}

// checkScreen fails when the screen is not exactly width by height.
func checkScreen(t *testing.T, screen string, width, height int) {
	t.Helper()
	lines := strings.Split(screen, "\n")
	if len(lines) != height {
		t.Errorf("%d lines, want %d", len(lines), height)
	}
	for number, text := range lines {
		if lineWidth := lipgloss.Width(text); lineWidth > width {
			t.Errorf("line %d is %d wide, more than %d: %q", number, lineWidth, width, text)
		}
	}
}

func TestScreenFitsTheTerminal(t *testing.T) {
	t.Parallel()
	many := fixture()
	for index := range 12 {
		many = append(many, Session{ID: fmt.Sprintf("x%02d", index), Directory: fmt.Sprintf("/Users/example/p%d", index), State: StateWorking})
	}
	for _, size := range [][2]int{{160, 24}, {120, 40}, {80, 24}, {40, 15}, {30, 10}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			m := loaded(t, many, size[0], size[1])
			checkScreen(t, m.render(), size[0], size[1])
			m = press(t, m, "end")
			checkScreen(t, m.render(), size[0], size[1])
		})
	}
}

func TestAllGroupsAProjectsSessions(t *testing.T) {
	t.Parallel()
	m := loaded(t, fixture(), 160, 24)
	panels := m.items()
	if len(panels) != 3 {
		t.Fatalf("%d panels on ALL, want 3: example-api as one, example-web, notes", len(panels))
	}
	if panels[0].group == nil || panels[0].group.project != "example-api" || len(panels[0].group.sessions) != 2 {
		t.Errorf("first panel %+v, want the example-api project", panels[0])
	}
	screen := plain(m.render())
	for _, want := range []string{"ALL 4", "example-api 2", "NEEDS YOU", "1 need you", "1 working", "example-web", "YOUR TURN", "ENDED"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen does not show %q", want)
		}
	}
}

func TestProjectTab(t *testing.T) {
	t.Parallel()
	m := loaded(t, fixture(), 160, 24)
	if m.selectedID != "" {
		t.Fatalf("selected %q at start, want nothing", m.selectedID)
	}
	m = press(t, m, "enter")
	if m.tab != "" || m.screen != screenGrid {
		t.Fatalf("enter with nothing selected opened tab %q, screen %v", m.tab, m.screen)
	}
	m = press(t, m, "right", "enter") // the first key selects the first panel: example-api
	if m.tab != "example-api" {
		t.Fatalf("tab %q after enter on a project panel, want example-api", m.tab)
	}
	screen := plain(m.render())
	for _, want := range []string{"feature/login", "PLAN", "24% of 1M", "└⋔ 1 sub-agent running  Explore", "▣ VS Code", "fable-5.2", "◔ 11m"} {
		if !strings.Contains(screen, want) {
			t.Errorf("project tab does not show %q", want)
		}
	}
	if m.selectedID != "" {
		t.Errorf("selected %q after switching tab, want nothing", m.selectedID)
	}
	m = press(t, m, "down", "right", "enter") // youngest first: the login session is second
	if m.screen != screenDetail {
		t.Fatalf("enter on a session does not show its detail")
	}
	detail := plain(m.render())
	for _, want := range []string{
		"last automatic compaction at 367k", "VS Code (claude-vscode)", "sub-agents 1 running, 1 done",
		"├ ● Explore  haiku-5.5 · background · Find the handlers", "└ ✕ general-purpose",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail does not show %q", want)
		}
	}
	m = press(t, m, "esc", "esc", "esc") // the detail, the selection, the tab
	if m.tab != "" || m.selectedID != "" {
		t.Errorf("esc three times: tab %q, selected %q; want ALL with nothing selected", m.tab, m.selectedID)
	}
	m = press(t, m, "tab", "tab")
	if m.tab != "example-web" {
		t.Errorf("tab twice: %q, want example-web", m.tab)
	}
	m = press(t, m, "0")
	if m.tab != "" {
		t.Errorf("0: tab %q, want ALL", m.tab)
	}
	m = press(t, m, "right", "right", "enter") // example-web: a project with one session
	if m.tab != "example-web" || m.screen != screenGrid {
		t.Errorf("enter on a one-session project on ALL: tab %q, screen %v; want its tab", m.tab, m.screen)
	}
}

func TestClicks(t *testing.T) {
	t.Parallel()
	m := loaded(t, fixture(), 160, 24)
	_, places := m.theme.tabStrip(tabsFor(m.sessions, now), m.tab, m.width)
	if len(places) < 3 {
		t.Fatalf("%d tabs placed, want at least 3", len(places))
	}
	next, _ := m.click(tea.Mouse{X: places[2].from, Y: tabTop + 1, Button: tea.MouseLeft})
	m = next.(model)
	if m.tab != places[2].project {
		t.Fatalf("clicking tab %q opened %q", places[2].project, m.tab)
	}
	m = press(t, m, "0")
	// The second panel of the first row: example-web.
	next, _ = m.click(tea.Mouse{X: newLayout(160, 0).panelWidth + 3, Y: bodyTop + 3, Button: tea.MouseLeft})
	m = next.(model)
	if m.selectedID != "b1" {
		t.Errorf("click selected %q, want b1", m.selectedID)
	}
	next, _ = m.click(tea.Mouse{X: newLayout(160, 0).panelWidth + 3, Y: bodyTop + 3, Button: tea.MouseLeft})
	if m = next.(model); m.tab != "example-web" || m.screen != screenGrid {
		t.Errorf("a second click on a panel on ALL: tab %q, screen %v; want example-web's tab", m.tab, m.screen)
	}
	// On the project's tab the session is the first panel; two clicks open its detail.
	for range 2 {
		next, _ = m.click(tea.Mouse{X: 3, Y: bodyTop + 3, Button: tea.MouseLeft})
		m = next.(model)
	}
	if m.screen != screenDetail {
		t.Error("a second click on a session on its project's tab does not open its detail")
	}
}

func TestSessionTextIsMadeSafe(t *testing.T) {
	t.Parallel()
	sessions := fixture()
	sessions[0].Branch = "evil\x1b]0;owned\x07\x1b[2J"
	sessions[0].Name = "name\x1b[31m"
	m := press(t, loaded(t, sessions, 160, 24), "right", "enter", "down", "right", "enter") // the login session, second on its tab
	if m.screen != screenDetail || m.selectedID != "a1" {
		t.Fatalf("setup: screen %v, selected %q; want the detail of a1", m.screen, m.selectedID)
	}
	for _, screen := range []string{m.render(), press(t, m, "esc").render()} {
		if strings.Contains(screen, "\x1b]") || strings.Contains(screen, "[2J") || strings.Contains(screen, "owned") {
			t.Errorf("session text reached the terminal unfiltered: %q", screen)
		}
	}
	var list bytes.Buffer
	if err := WriteList(&list, sessions, now); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(list.String(), '\x1b') {
		t.Errorf("list holds an escape character: %q", list.String())
	}
}

func TestAttentionFirst(t *testing.T) {
	t.Parallel()
	sessions := fixture()
	sessions[0], sessions[2] = sessions[2], sessions[0]
	sessions[0].StartedAt, sessions[2].StartedAt = sessions[2].StartedAt, sessions[0].StartedAt
	m := press(t, loaded(t, sessions, 160, 24), "s")
	panels := m.items()
	if len(panels) == 0 {
		t.Fatal("no panels")
	}
	if first := panels[0]; first.group == nil || first.group.project != "example-api" {
		t.Errorf("first panel %+v with needs-you-first, want the project that needs you", first)
	}
}

func TestDormant(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		session Session
		want    bool
	}{
		{name: "nothing known", session: Session{}, want: false},
		{name: "recent message, warm cache", session: Session{LastMessageAt: now.Add(-5 * time.Minute), CacheLifetime: time.Hour, CacheRenewedAt: now.Add(-5 * time.Minute)}, want: false},
		{name: "no message for 31 minutes", session: Session{LastMessageAt: now.Add(-31 * time.Minute)}, want: true},
		{name: "cache expired", session: Session{LastMessageAt: now.Add(-6 * time.Minute), CacheLifetime: 5 * time.Minute, CacheRenewedAt: now.Add(-6 * time.Minute)}, want: true},
	}
	for _, test := range tests {
		if got := test.session.Dormant(now); got != test.want {
			t.Errorf("%s: dormant %v, want %v", test.name, got, test.want)
		}
	}
	session := Session{ID: "d", State: StateNeedsYou, Since: now.Add(-40 * time.Minute), LastMessageAt: now.Add(-40 * time.Minute)}
	theme := newTheme(false)
	if theme.statusColour(session, now) != statusDormant.colour() {
		t.Error("a dormant session that needs you is not drawn grey")
	}
	if panel := plain(theme.panel(session, "x", 40, false, now)); !strings.Contains(panel, "✎ 40m") {
		t.Errorf("the panel does not show the time since the last message:\n%s", panel)
	}
}

func TestLoudestFollowsStatus(t *testing.T) {
	t.Parallel()
	asleep := Session{ID: "asleep", Repository: "p", State: StateYourTurn, Since: now.Add(-3 * time.Hour), LastMessageAt: now.Add(-3 * time.Hour)}
	working := Session{
		ID: "working", Repository: "p", State: StateWorking, Since: now.Add(-time.Minute), LastMessageAt: now.Add(-10 * time.Second),
		Subagents: []Subagent{{Type: "Explore", Running: true}},
	}
	group := group{project: "p", sessions: []Session{asleep, working}}
	if got := group.loudest(now); got.ID != "working" {
		t.Errorf("loudest %q, want the working session over the dormant one", got.ID)
	}
	if colour := newTheme(false).borderColour(group.loudest(now), false, now); colour != statusWorking.colour() {
		t.Errorf("project frame %v, want the working blue", colour)
	}
	needsYou := Session{ID: "needs", Repository: "p", State: StateNeedsYou, Since: now.Add(-time.Minute), LastMessageAt: now.Add(-time.Minute)}
	group.sessions = append(group.sessions, needsYou)
	if got := group.loudest(now); got.ID != "needs" {
		t.Errorf("loudest %q, want the live session that needs you", got.ID)
	}
}

func TestDead(t *testing.T) {
	t.Parallel()
	session := Session{ID: "d", State: StateYourTurn, Since: now.Add(-3 * time.Hour), LastMessageAt: now.Add(-3 * time.Hour)}
	theme := newTheme(false)
	if !session.Dead(now) || theme.borderColour(session, false, now) != statusDead.colour() {
		t.Error("a session silent for three hours is not drawn dead")
	}
	panel := plain(theme.panel(session, "x", 40, false, now))
	for _, want := range []string{"✕", "DEAD", "was your turn"} {
		if !strings.Contains(panel, want) {
			t.Errorf("dead panel does not show %q:\n%s", want, panel)
		}
	}
	session.LastMessageAt = now.Add(-45 * time.Minute)
	if session.Dead(now) || !session.Dormant(now) || theme.borderColour(session, false, now) != statusDormant.colour() {
		t.Error("a session silent for 45 minutes is not dormant")
	}
	if (Session{State: StateEnded, LastMessageAt: now.Add(-3 * time.Hour)}).Dead(now) {
		t.Error("an ended session counts as dead")
	}
}

func TestBorderAndCellShareTheStatusColour(t *testing.T) {
	t.Parallel()
	theme := newTheme(false)
	sessions := []Session{
		{State: StateNeedsYou, LastMessageAt: now.Add(-time.Minute)},
		{State: StateYourTurn, LastMessageAt: now.Add(-time.Minute)},
		{State: StateWorking, LastMessageAt: now.Add(-time.Minute)},
		{State: StateYourTurn, LastMessageAt: now.Add(-40 * time.Minute)},
		{State: StateYourTurn, LastMessageAt: now.Add(-3 * time.Hour)},
		{State: StateEnded},
	}
	for _, session := range sessions {
		red, green, blue, _ := theme.statusColour(session, now).RGBA()
		want := fmt.Sprintf("48;2;%d;%d;%dm", red>>8, green>>8, blue>>8)
		cell := theme.cells([]Session{session}, now)[0]
		if !strings.Contains(cell, want) {
			t.Errorf("state %v: cell %q does not use the status colour", session.State, cell)
		}
		if theme.borderColour(session, false, now) != theme.statusColour(session, now) {
			t.Errorf("state %v: border and status colour differ", session.State)
		}
	}
}

func TestUnusedSession(t *testing.T) {
	t.Parallel()
	theme := newTheme(false)
	tests := []struct {
		name    string
		started time.Duration
		want    []string
		status  status
	}{
		{name: "just opened", started: 5 * time.Minute, want: []string{"YOUR TURN", "no messages yet"}, status: statusYourTurn},
		{name: "opened days ago", started: 97 * time.Hour, want: []string{"DEAD", "never used"}, status: statusDead},
	}
	for _, test := range tests {
		session := Session{ID: "u", State: StateYourTurn, StartedAt: now.Add(-test.started), Since: now.Add(-test.started)}
		panel := plain(theme.panel(session, "x", 40, false, now))
		for _, want := range test.want {
			if !strings.Contains(panel, want) {
				t.Errorf("%s: panel does not show %q:\n%s", test.name, want, panel)
			}
		}
		if got := statusOf(session, now); got != test.status {
			t.Errorf("%s: status %v, want %v", test.name, got, test.status)
		}
	}
}

func TestStatusOrder(t *testing.T) {
	t.Parallel()
	long := now.Add(-3 * time.Hour)
	tests := []struct {
		name    string
		session Session
		want    status
	}{
		{name: "needs you, live", session: Session{State: StateNeedsYou, LastMessageAt: now.Add(-time.Minute)}, want: statusNeedsYou},
		{name: "needs you, silent for hours", session: Session{State: StateNeedsYou, LastMessageAt: long}, want: statusDead},
		{name: "working on a long tool call", session: Session{State: StateWorking, LastMessageAt: long}, want: statusWorking},
		{name: "working, cache expired", session: Session{State: StateWorking, LastMessageAt: now, CacheLifetime: 5 * time.Minute, CacheRenewedAt: long}, want: statusWorking},
		{name: "your turn with a sub-agent at work", session: Session{State: StateYourTurn, LastMessageAt: long, Subagents: []Subagent{{Running: true}}}, want: statusYourTurn},
		{name: "your turn, cache expired", session: Session{State: StateYourTurn, LastMessageAt: now.Add(-6 * time.Minute), CacheLifetime: 5 * time.Minute, CacheRenewedAt: now.Add(-6 * time.Minute)}, want: statusDormant},
		{name: "ended, recent", session: Session{State: StateEnded, LastMessageAt: now}, want: statusDead},
		{name: "unknown", session: Session{State: StateUnknown}, want: statusDead},
	}
	for _, test := range tests {
		if got := statusOf(test.session, now); got != test.want {
			t.Errorf("%s: status %v, want %v", test.name, got, test.want)
		}
	}
	sessions := []Session{
		{State: StateYourTurn, LastMessageAt: long}, {State: StateYourTurn, LastMessageAt: long}, {State: StateYourTurn, LastMessageAt: now},
	}
	header := plain(newTheme(false).header(sessions, 120, now))
	if !strings.Contains(header, "1 your turn") || !strings.Contains(header, "2 dead") {
		t.Errorf("header counts raw states, not statuses: %q", header)
	}
}

func TestEscClearsTheSelectionFirst(t *testing.T) {
	t.Parallel()
	m := loaded(t, fixture(), 160, 24)
	m = press(t, m, "tab", "right")
	if m.tab == "" || m.selectedID == "" {
		t.Fatalf("setup: tab %q, selected %q", m.tab, m.selectedID)
	}
	m = press(t, m, "esc")
	if m.tab == "" || m.selectedID != "" {
		t.Errorf("first esc: tab %q, selected %q; want the tab kept and nothing selected", m.tab, m.selectedID)
	}
	m = press(t, m, "esc")
	if m.tab != "" {
		t.Errorf("second esc: tab %q, want ALL", m.tab)
	}
}

func TestSortOrder(t *testing.T) {
	t.Parallel()
	sessions := []Session{
		{ID: "z-old", Repository: "zeta", StartedAt: now.Add(-3 * time.Hour), State: StateWorking},
		{ID: "a-old", Repository: "Alpha", StartedAt: now.Add(-2 * time.Hour), State: StateWorking},
		{ID: "a-young", Repository: "Alpha", StartedAt: now.Add(-time.Hour), State: StateWorking},
		{ID: "m", Repository: "mid", StartedAt: now.Add(-4 * time.Hour), State: StateWorking},
	}
	var all []string
	for _, panel := range items(sessions, "", false, now) {
		all = append(all, panel.id)
	}
	if want := []string{projectPrefix + "Alpha", "m", "z-old"}; !slices.Equal(all, want) {
		t.Errorf("ALL: %v, want projects A to Z %v", all, want)
	}
	var tab []string
	for _, panel := range items(sessions, "Alpha", false, now) {
		tab = append(tab, panel.id)
	}
	if want := []string{"a-young", "a-old"}; !slices.Equal(tab, want) {
		t.Errorf("project tab: %v, want youngest first %v", tab, want)
	}
	sessions = append(sessions,
		Session{ID: "a-dead-young", Repository: "Alpha", StartedAt: now.Add(-10 * time.Minute), State: StateYourTurn, LastMessageAt: now.Add(-2 * time.Hour)},
		Session{ID: "a-dormant-old", Repository: "Alpha", StartedAt: now.Add(-5 * time.Hour), State: StateYourTurn, LastMessageAt: now.Add(-40 * time.Minute)},
		Session{ID: "a-live-old", Repository: "Alpha", StartedAt: now.Add(-6 * time.Hour), State: StateYourTurn, LastMessageAt: now.Add(-time.Minute)},
	)
	tab = nil
	for _, panel := range items(sessions, "Alpha", false, now) {
		tab = append(tab, panel.id)
	}
	if want := []string{"a-young", "a-old", "a-live-old", "a-dead-young", "a-dormant-old"}; !slices.Equal(tab, want) {
		t.Errorf("project tab: %v, want live ones youngest first, then the still ones youngest first: %v", tab, want)
	}
	var labels []string
	for _, item := range tabsFor(sessions, now) {
		labels = append(labels, item.label)
	}
	if want := []string{"ALL", "Alpha", "mid", "zeta"}; !slices.Equal(labels, want) {
		t.Errorf("tabs: %v, want %v", labels, want)
	}
}

func TestHost(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"": "", "cli": "terminal", "claude-vscode": "VS Code", "claude-desktop": "Desktop", "sdk-ts": "SDK", "claude-jetbrains": "jetbrains",
	}
	for entrypoint, want := range tests {
		if got := (Session{Entrypoint: entrypoint}).Host(); got != want {
			t.Errorf("Host of %q: %q, want %q", entrypoint, got, want)
		}
	}
}

func TestBig(t *testing.T) {
	t.Parallel()
	theme := newTheme(false)
	tests := []struct {
		text string
		want [bigRows]string
	}{
		{text: "0", want: [bigRows]string{"▄▄▄", "█ █", "█▄█"}},
		{text: "2h", want: [bigRows]string{"▄▄▄ ", "▄▄█ ", "█▄▄h"}},
		{text: "14m", want: [bigRows]string{" ▄  ▄ ▄ ", "▀█  █▄█ ", "▄█▄   █m"}},
	}
	for _, test := range tests {
		if got := theme.big(test.text); got != test.want {
			t.Errorf("big(%q) =\n%q\nwant\n%q", test.text, got, test.want)
		}
	}
}

func TestCount(t *testing.T) {
	t.Parallel()
	tests := map[int64]string{0: "0", 950: "950", 1_234: "1.2k", 9_999: "10k", 367_732: "368k", 999_600: "1M", 1_200_000: "1.2M", 14_200_000: "14M", -5: "0"}
	for n, want := range tests {
		if got := count(n); got != want {
			t.Errorf("count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestDuration(t *testing.T) {
	t.Parallel()
	tests := map[time.Duration]string{
		-time.Minute: "0m", 59 * time.Second: "0m", 14 * time.Minute: "14m",
		125 * time.Minute: "2h05m", 27 * time.Hour: "1d03h",
	}
	for span, want := range tests {
		if got := duration(span); got != want {
			t.Errorf("duration(%v) = %q, want %q", span, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text  string
		width int
		want  string
	}{
		{"example-api", 20, "example-api"},
		{"example-api", 8, "example…"},
		{"日本語のブランチ", 7, "日本語…"},
		{"anything", 0, ""},
	}
	for _, test := range tests {
		if got := truncate(test.text, test.width, "…"); got != test.want {
			t.Errorf("truncate(%q, %d) = %q, want %q", test.text, test.width, got, test.want)
		}
	}
}
