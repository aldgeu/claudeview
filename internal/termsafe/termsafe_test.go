// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package termsafe_test

import (
	"testing"
	"unicode/utf8"

	"github.com/aldgeu/claudeview/internal/termsafe"
)

func TestString(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want string
	}{
		{name: "plain", text: "example-api · feature/login", want: "example-api · feature/login"},
		{name: "colour", text: "\x1b[31mred\x1b[0m", want: "red"},
		{name: "clear screen", text: "a\x1b[2Jb", want: "ab"},
		{name: "cursor with parameters", text: "a\x1b[10;20Hb", want: "ab"},
		{name: "window title, bell", text: "\x1b]0;owned\x07title", want: "title"},
		{name: "hyperlink, ST", text: "\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\", want: "link"},
		{name: "unterminated OSC", text: "a\x1b]52;c;payload", want: "a"},
		{name: "device control", text: "a\x1bPq#0\x1b\\b", want: "ab"},
		{name: "two-byte escape", text: "a\x1bcb", want: "ab"},
		{name: "charset escape", text: "a\x1b(Bb", want: "ab"},
		{name: "trailing escape", text: "a\x1b", want: "a"},
		{name: "C1 CSI", text: "a\u009b31mb", want: "ab"},
		{name: "C1 OSC", text: "a\u009d0;x\u009cb", want: "ab"},
		{name: "line breaks and tabs", text: "a\nb\r\nc\td", want: "a b  c d"},
		{name: "line separator", text: "a\u2028b", want: "a b"},
		{name: "other controls", text: "a\x00\x07\x08\x7fb", want: "ab"},
		{name: "bidi override", text: "a\u202egnp.exe\u202c", want: "agnp.exe"},
		{name: "invalid UTF-8", text: "a\xffb", want: "a�b"},
		{name: "wide and combining", text: "日本 é", want: "日本 é"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := termsafe.String(test.text); got != test.want {
				t.Errorf("String(%q) = %q, want %q", test.text, got, test.want)
			}
		})
	}
}

func FuzzString(f *testing.F) {
	for _, seed := range []string{"", "plain", "\x1b[31mred", "\x1b]0;t\x07", "\u009b1m", "a\xffb", "\u202e", "\x1bP\x1b\\"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		safe := termsafe.String(text)
		if !utf8.ValidString(safe) {
			t.Fatalf("String(%q) = %q: invalid UTF-8", text, safe)
		}
		for _, character := range safe {
			if character < 0x20 || character == 0x7f || (character >= 0x80 && character <= 0x9f) ||
				character == '\u202e' || character == '\u2066' || character == '\u2028' {
				t.Fatalf("String(%q) = %q: holds control %U", text, safe, character)
			}
		}
		if again := termsafe.String(safe); again != safe {
			t.Fatalf("String is not idempotent: %q, then %q", safe, again)
		}
	})
}
