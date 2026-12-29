package ical

import (
	"regexp"
	"strings"
	"unicode"
)

// ansiSequenceRE strips terminal CSI, OSC, and 2-byte ESC escape sequences
// so untrusted external .ics invites can never inject terminal control codes.
var ansiSequenceRE = regexp.MustCompile(
	`\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)` + // OSC sequences (e.g. clipboard/title)
		`|\x1b\[[0-9:;<=>?]*[ -/]*[@-~]` + // CSI sequences (ECMA-48 full parameter range)
		`|\x1b[@-Z\\-_]`, // 2-byte ESC sequences
)

// SanitizeText strips terminal escape sequences and unsafe control characters
// from untrusted calendar text. When allowNewlines is true, \n and \t are kept
// (for multiline descriptions); otherwise they are collapsed to spaces.
func SanitizeText(s string, allowNewlines bool) string {
	if s == "" {
		return ""
	}

	cleaned := ansiSequenceRE.ReplaceAllString(s, "")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")

	var b strings.Builder
	b.Grow(len(cleaned))

	for _, r := range cleaned {
		switch r {
		case '\n', '\t':
			if allowNewlines {
				b.WriteRune(r)
			} else {
				b.WriteByte(' ')
			}
		default:
			if unicode.IsControl(r) || isBiDiControl(r) {
				continue
			}
			b.WriteRune(r)
		}
	}

	if !allowNewlines {
		return strings.TrimSpace(b.String())
	}
	return b.String()
}

func isBiDiControl(r rune) bool {
	return r == 0x061C ||
		(r >= 0x200E && r <= 0x200F) ||
		(r >= 0x202A && r <= 0x202E) ||
		(r >= 0x2066 && r <= 0x2069)
}
