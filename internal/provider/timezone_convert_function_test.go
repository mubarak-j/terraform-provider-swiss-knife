// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
)

func TestConvertTimezone(t *testing.T) {
	// The 2026 daylight saving time changes: America/Denver on March 8 and November 1,
	// Australia/Lord_Howe (30 minutes) on October 4, Australia/Sydney on April 5.
	cases := []struct{ timestamp, zone, want string }{
		// An instant converts to the zone.
		{"2026-07-01T08:00:00Z", "America/Denver", "2026-07-01T02:00:00-06:00"},
		{"2026-01-15T08:00:00Z", "America/Denver", "2026-01-15T01:00:00-07:00"},
		{"2026-07-01T02:00:00-06:00", "UTC", "2026-07-01T08:00:00Z"},
		{"2026-07-01T08:00:00.5Z", "Asia/Kolkata", "2026-07-01T13:30:00.5+05:30"},
		{"2026-07-01T08:00:00Z", "Asia/Kathmandu", "2026-07-01T13:45:00+05:45"},
		{"2026-07-01T20:00:00Z", "Pacific/Kiritimati", "2026-07-02T10:00:00+14:00"},
		{"2026-07-01T08:00:00Z", "Asia/Tokyo", "2026-07-01T17:00:00+09:00"},
		{"2026-07-01T08:00:00Z", "Etc/UTC", "2026-07-01T08:00:00Z"},
		// A wall time without an offset is read in the zone.
		{"2026-07-01T02:00:00", "America/Denver", "2026-07-01T02:00:00-06:00"},
		{"2026-01-15T02:00:00", "America/Denver", "2026-01-15T02:00:00-07:00"},
		{"2026-07-01T02:00:00", "UTC", "2026-07-01T02:00:00Z"},
		{"2026-07-01T02:00:00.25", "Asia/Tokyo", "2026-07-01T02:00:00.25+09:00"},
		// A skipped wall time moves forward by the gap.
		{"2026-03-08T02:30:00", "America/Denver", "2026-03-08T03:30:00-06:00"},
		{"2026-03-08T02:00:00", "America/Denver", "2026-03-08T03:00:00-06:00"},
		{"2026-10-04T02:15:00", "Australia/Lord_Howe", "2026-10-04T02:45:00+11:00"},
		// A repeated wall time uses the earlier instant.
		{"2026-11-01T01:30:00", "America/Denver", "2026-11-01T01:30:00-06:00"},
		{"2026-04-05T02:30:00", "Australia/Sydney", "2026-04-05T02:30:00+11:00"},
		// The wall times next to each change have one answer.
		{"2026-03-08T01:59:59", "America/Denver", "2026-03-08T01:59:59-07:00"},
		{"2026-03-08T03:00:00", "America/Denver", "2026-03-08T03:00:00-06:00"},
		{"2026-11-01T00:59:59", "America/Denver", "2026-11-01T00:59:59-06:00"},
		{"2026-11-01T02:00:00", "America/Denver", "2026-11-01T02:00:00-07:00"},
	}
	for _, tc := range cases {
		got, err := convertTimezone(tc.timestamp, tc.zone)
		if err != nil {
			t.Errorf("convertTimezone(%q, %q) failed: %v", tc.timestamp, tc.zone, err)
			continue
		}
		if got != tc.want {
			t.Errorf("convertTimezone(%q, %q) = %q, want %q", tc.timestamp, tc.zone, got, tc.want)
		}
	}
}

func TestConvertTimezoneErrors(t *testing.T) {
	cases := []struct{ timestamp, zone, want string }{
		{"2026-07-01T08:00:00Z", "Local", "zone"},
		{"2026-07-01T08:00:00Z", "", "zone"},
		{"2026-07-01T08:00:00Z", "Mars/Base", "zone"},
		// Case matters, so the result does not depend on the file system of the machine.
		{"2026-07-01T08:00:00Z", "america/denver", "zone"},
		{"2026-07-01T08:00:00Z", "../zoneinfo.zip", "zone"},
		{"2026-07-01", "UTC", "timestamp"},
		{"2026-07-01 08:00:00Z", "UTC", "timestamp"},
		{"2026-02-30T00:00:00Z", "UTC", "timestamp"},
		{"2026-07-01T08:00Z", "UTC", "timestamp"},
		{"not a time", "UTC", "timestamp"},
	}
	for _, tc := range cases {
		_, err := convertTimezone(tc.timestamp, tc.zone)
		if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
			t.Errorf("convertTimezone(%q, %q) error = %v, want an error about %s", tc.timestamp, tc.zone, err, tc.want)
		}
	}
}

func TestTimezoneConvertFunction_Instant(t *testing.T) {
	outputTest(t,
		outputConfig(`provider::swiss-knife::timezone_convert("2026-07-01T08:00:00Z", "America/Denver")`),
		knownvalue.StringExact("2026-07-01T02:00:00-06:00"),
	)
}

// A local wall time converts to UTC with two calls, and core formatdate keeps the offset of its input.
func TestTimezoneConvertFunction_WallTimeToUTC(t *testing.T) {
	outputTest(t,
		outputConfig(`formatdate("hh:mm", provider::swiss-knife::timezone_convert(provider::swiss-knife::timezone_convert("2026-11-02T02:00:00", "America/Denver"), "UTC"))`),
		knownvalue.StringExact("09:00"),
	)
}

func TestTimezoneConvertFunction_BadZone(t *testing.T) {
	errorTest(t,
		outputConfig(`provider::swiss-knife::timezone_convert("2026-07-01T08:00:00Z", "Mars/Base")`),
		`(failed|parameter):\s+zone\s+must\s+be\s+an\s+IANA\s+time\s+zone\s+name`,
	)
}

func TestTimezoneConvertFunction_BadTimestamp(t *testing.T) {
	errorTest(t,
		outputConfig(`provider::swiss-knife::timezone_convert("2026-07-01", "UTC")`),
		`(failed|parameter):\s+timestamp\s+must\s+be\s+an\s+RFC\s+3339\s+timestamp`,
	)
}

func TestTimezoneConvertFunction_Null(t *testing.T) {
	errorTest(t, outputConfig(`provider::swiss-knife::timezone_convert(null, "UTC")`), `argument\s+must\s+not\s+be\s+null`)
}

func TestTimezoneConvertFunction_Unknown(t *testing.T) {
	unknownAtPlanOutputTest(t,
		`
resource "terraform_data" "test" {
  input = "2026-07-01T08:00:00Z"
}
`+outputConfig(`provider::swiss-knife::timezone_convert(terraform_data.test.output, "Asia/Tokyo")`),
		knownvalue.StringExact("2026-07-01T17:00:00+09:00"),
	)
}

// TestWallToInstantBruteForce checks every 15-minute wall time in 2026 against a search over every offset from -12:00 to +14:00.
func TestWallToInstantBruteForce(t *testing.T) {
	for _, zone := range []string{"America/Denver", "Europe/London", "Australia/Lord_Howe", "America/Santiago", "Asia/Kathmandu"} {
		loc, err := loadZone(zone)
		if err != nil {
			t.Fatal(err)
		}
		for wall := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); wall.Year() == 2026; wall = wall.Add(15 * time.Minute) {
			var earliest *time.Time
			for offset := 14 * time.Hour; offset >= -12*time.Hour; offset -= 15 * time.Minute {
				i := wall.Add(-offset)
				if _, o := i.In(loc).Zone(); time.Duration(o)*time.Second == offset && (earliest == nil || i.Before(*earliest)) {
					earliest = &i
				}
			}
			got := wallToInstant(wall, loc)
			if earliest != nil {
				if !got.Equal(*earliest) {
					t.Errorf("%s %s: got %s, want %s", zone, wall.Format("2006-01-02T15:04"), got, *earliest)
				}
				continue
			}
			// A skipped wall time moves forward by the gap, so the local time is later than wall by the size of the change.
			_, before := wall.Add(-24 * time.Hour).In(loc).Zone()
			_, after := wall.Add(24 * time.Hour).In(loc).Zone()
			local := got.In(loc)
			shown := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, time.UTC)
			if after <= before || shown.Sub(wall) != time.Duration(after-before)*time.Second {
				t.Errorf("%s %s in a gap: got %s", zone, wall.Format("2006-01-02T15:04"), local)
			}
		}
	}
}
