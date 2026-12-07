// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

// Package termsafe makes untrusted text safe to print on a terminal.
package termsafe

import (
	"strings"
	"unicode/utf8"
)

const (
	escape    = 0x1b
	bell      = 0x07
	delete    = 0x7f
	c1CSI     = 0x9b // the one-rune form of ESC [
	c1Strings = "\u0090\u0098\u009d\u009e\u009f"
)

// String returns text with every terminal control removed: escape sequences (including their
// parameters and payloads), C0 and C1 control characters, DEL and the Unicode bidirectional
// controls. Line breaks, tabs and the Unicode line and paragraph separators become spaces, so the
// result is always a single line. Invalid UTF-8 becomes U+FFFD.
func String(text string) string {
	var builder strings.Builder
	builder.Grow(len(text))
	for index := 0; index < len(text); {
		character, size := utf8.DecodeRuneInString(text[index:])
		index += size
		switch {
		case character == escape:
			index = skipEscape(text, index)
		case character == c1CSI:
			index = skipCSI(text, index)
		case strings.ContainsRune(c1Strings, character):
			index = skipString(text, index)
		case character == '\n', character == '\r', character == '\t', character == '\u2028', character == '\u2029':
			builder.WriteByte(' ')
		case character < 0x20, character == delete, character >= 0x80 && character <= 0x9f, isBidiControl(character):
			// dropped
		default:
			builder.WriteRune(character) // writes U+FFFD for invalid UTF-8
		}
	}
	return builder.String()
}

// skipEscape returns the index just past the escape sequence whose ESC ends right before index.
func skipEscape(text string, index int) int {
	if index >= len(text) {
		return index
	}
	switch introducer := text[index]; {
	case introducer == '[':
		return skipCSI(text, index+1)
	case strings.IndexByte("]PX^_", introducer) >= 0: // OSC, DCS, SOS, PM, APC: a string until ST or BEL
		return skipString(text, index+1)
	case introducer >= 0x20 && introducer <= 0x2f: // intermediate bytes, then one final byte
		for index < len(text) && text[index] >= 0x20 && text[index] <= 0x2f {
			index++
		}
		if index < len(text) && text[index] >= 0x30 && text[index] <= 0x7e {
			index++
		}
		return index
	case introducer >= 0x30 && introducer <= 0x7e: // a two-byte sequence
		return index + 1
	default:
		return index
	}
}

// skipCSI returns the index just past the parameters and final byte of a control sequence that
// starts at index.
func skipCSI(text string, index int) int {
	for index < len(text) && text[index] >= 0x20 && text[index] <= 0x3f {
		index++
	}
	if index < len(text) && text[index] >= 0x40 && text[index] <= 0x7e {
		index++
	}
	return index
}

// skipString returns the index just past the terminator of a control string that starts at index:
// BEL, ESC \ or the one-rune string terminator. An unterminated string runs to the end of text.
func skipString(text string, index int) int {
	for index < len(text) {
		switch {
		case text[index] == bell:
			return index + 1
		case text[index] == escape && index+1 < len(text) && text[index+1] == '\\':
			return index + 2
		case strings.HasPrefix(text[index:], "\u009c"):
			return index + len("\u009c")
		}
		index++
	}
	return index
}

// isBidiControl reports whether character changes the direction of the text around it.
func isBidiControl(character rune) bool {
	switch {
	case character == '\u061c', character == '\u200e', character == '\u200f':
		return true
	case character >= '\u202a' && character <= '\u202e':
		return true
	case character >= '\u2066' && character <= '\u2069':
		return true
	default:
		return false
	}
}
