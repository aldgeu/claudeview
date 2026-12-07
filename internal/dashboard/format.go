// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package dashboard

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

// count shows a token count in at most four characters: 950, 1.2k, 368k, 1.2M, 14M.
func count(n int64) string {
	switch {
	case n < 1_000:
		return strconv.FormatInt(max(n, 0), 10)
	case n < 10_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e3)) + "k"
	case n < 999_500:
		return strconv.FormatInt((n+500)/1_000, 10) + "k"
	case n < 9_950_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1e6)) + "M"
	default:
		return strconv.FormatInt((n+500_000)/1_000_000, 10) + "M"
	}
}

func trimZero(number string) string { return strings.TrimSuffix(number, ".0") }

// duration shows a span in minutes, hours and days: 0m, 14m, 2h05m, 3d04h. Under a minute is 0m,
// so the display does not tick every second.
func duration(span time.Duration) string {
	minutes := int64(max(span, 0) / time.Minute)
	switch {
	case minutes < 60:
		return fmt.Sprintf("%dm", minutes)
	case minutes < 24*60:
		return fmt.Sprintf("%dh%02dm", minutes/60, minutes%60)
	default:
		return fmt.Sprintf("%dd%02dh", minutes/(24*60), minutes%(24*60)/60)
	}
}

// truncate shortens text to width columns, ending it with ellipsis when it is cut.
func truncate(text string, width int, ellipsis string) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(text) <= width {
		return text
	}
	room := width - lipgloss.Width(ellipsis)
	var builder strings.Builder
	used := 0
	for _, character := range text {
		characterWidth := lipgloss.Width(string(character))
		if used+characterWidth > room {
			break
		}
		builder.WriteRune(character)
		used += characterWidth
	}
	if room < 0 {
		return builder.String()
	}
	return builder.String() + ellipsis
}

// pad fills a styled line with spaces up to width columns.
func pad(line string, width int) string {
	if gap := width - lipgloss.Width(line); gap > 0 {
		return line + strings.Repeat(" ", gap)
	}
	return line
}

// plural counts things: "1 session", "3 sessions".
func plural(number int, thing string) string {
	if number == 1 {
		return "1 " + thing
	}
	return strconv.Itoa(number) + " " + thing + "s"
}
