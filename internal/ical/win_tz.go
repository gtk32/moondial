package ical

import (
	"strings"
	"time"
)

// windowsToIANA maps common Windows/Outlook TZID values to canonical IANA
// timezone names (CLDR subset).
var windowsToIANA = map[string]string{
	"UTC":                            "UTC",
	"Coordinated Universal Time":     "UTC",
	"GMT Standard Time":              "Europe/London",
	"Greenwich Standard Time":        "Atlantic/Reykjavik",
	"W. Europe Standard Time":        "Europe/Amsterdam",
	"Romance Standard Time":          "Europe/Paris",
	"Central Europe Standard Time":   "Europe/Budapest",
	"Central European Standard Time": "Europe/Warsaw",
	"FLE Standard Time":              "Europe/Helsinki",
	"GTB Standard Time":              "Europe/Bucharest",
	"E. Europe Standard Time":        "Europe/Chisinau",
	"Russian Standard Time":          "Europe/Moscow",
	"Turkey Standard Time":           "Europe/Istanbul",
	"Israel Standard Time":           "Asia/Jerusalem",
	"South Africa Standard Time":     "Africa/Johannesburg",
	"Arabian Standard Time":          "Asia/Dubai",
	"India Standard Time":            "Asia/Kolkata",
	"SE Asia Standard Time":          "Asia/Bangkok",
	"Singapore Standard Time":        "Asia/Singapore",
	"China Standard Time":            "Asia/Shanghai",
	"Tokyo Standard Time":            "Asia/Tokyo",
	"Korea Standard Time":            "Asia/Seoul",
	"AUS Eastern Standard Time":      "Australia/Sydney",
	"New Zealand Standard Time":      "Pacific/Auckland",
	"Atlantic Standard Time":         "America/Halifax",
	"Eastern Standard Time":          "America/New_York",
	"US Eastern Standard Time":       "America/Indianapolis",
	"Central Standard Time":          "America/Chicago",
	"Mountain Standard Time":         "America/Denver",
	"US Mountain Standard Time":      "America/Phoenix",
	"Pacific Standard Time":          "America/Los_Angeles",
	"Alaskan Standard Time":          "America/Anchorage",
	"Hawaiian Standard Time":         "Pacific/Honolulu",
	"E. South America Standard Time": "America/Sao_Paulo",
	"Argentina Standard Time":        "America/Argentina/Buenos_Aires",
}

// ResolveLocation converts an iCalendar TZID parameter into a *time.Location.
// It tries IANA names directly, strips common client vendor prefixes, checks
// the Windows timezone mapping table, and falls back to fallback (or time.Local).
func ResolveLocation(tzid string, fallback *time.Location) *time.Location {
	if fallback == nil {
		fallback = time.Local
	}

	clean := strings.Trim(strings.TrimSpace(tzid), `"`)
	if clean == "" {
		return fallback
	}

	if strings.EqualFold(clean, "UTC") || strings.EqualFold(clean, "Z") {
		return time.UTC
	}

	if loc, err := time.LoadLocation(clean); err == nil {
		return loc
	}

	if iana, ok := windowsToIANA[clean]; ok {
		if loc, err := time.LoadLocation(iana); err == nil {
			return loc
		}
	}

	// Some clients emit vendor-prefixed TZIDs like "/mozilla.org/20050126_1/Europe/Amsterdam".
	if stripped := stripVendorTZPrefix(clean); stripped != clean {
		if loc, err := time.LoadLocation(stripped); err == nil {
			return loc
		}
	}

	return fallback
}

func stripVendorTZPrefix(tzid string) string {
	// Look for standard IANA region prefixes inside slash-delimited vendor strings.
	regions := []string{
		"Africa/", "America/", "Antarctica/", "Arctic/", "Asia/",
		"Atlantic/", "Australia/", "Europe/", "Indian/", "Pacific/", "Etc/",
	}
	for _, region := range regions {
		if idx := strings.Index(tzid, region); idx > 0 {
			return tzid[idx:]
		}
	}
	return tzid
}
