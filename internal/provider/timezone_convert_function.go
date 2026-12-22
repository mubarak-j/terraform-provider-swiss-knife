// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"archive/zip"
	"bytes"
	"context"
	_ "embed"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/function"
)

// zoneinfoZip is lib/time/zoneinfo.zip from the Go version in go.mod, with tz database 2025b.
// The provider reads zones from this copy only, never from the system, so every machine gives the same result.
// To update it, copy "$(go env GOROOT)/lib/time/zoneinfo.zip" here and change the version in the function description.
//
//go:embed zoneinfo.zip
var zoneinfoZip []byte

var zoneFiles = sync.OnceValues(func() (map[string]*zip.File, error) {
	r, err := zip.NewReader(bytes.NewReader(zoneinfoZip), int64(len(zoneinfoZip)))
	if err != nil {
		return nil, err
	}
	files := make(map[string]*zip.File, len(r.File))
	for _, f := range r.File {
		files[f.Name] = f
	}
	return files, nil
})

var _ function.Function = TimezoneConvertFunction{}

func NewTimezoneConvertFunction() function.Function {
	return TimezoneConvertFunction{}
}

type TimezoneConvertFunction struct{}

func (f TimezoneConvertFunction) Metadata(_ context.Context, _ function.MetadataRequest, resp *function.MetadataResponse) {
	resp.Name = "timezone_convert"
}

func (f TimezoneConvertFunction) Definition(_ context.Context, _ function.DefinitionRequest, resp *function.DefinitionResponse) {
	resp.Definition = function.Definition{
		Summary: "Converts a timestamp to a named time zone, with daylight saving time",
		MarkdownDescription: "Converts `timestamp` to the time zone `zone` and returns an RFC 3339 timestamp with the offset of that zone, " +
			"for example `2026-07-01T02:00:00-06:00`. The function uses the rules of the zone on that date, so daylight saving time is correct.\n\n" +
			"* If `timestamp` has `Z` or an offset, such as `2026-07-01T08:00:00Z`, the function converts that instant to `zone`.\n" +
			"* If `timestamp` has no offset, such as `2026-07-01T02:00:00`, the function reads it as a local time in `zone`. " +
			"To get UTC, convert the result again with the zone `\"UTC\"`.\n" +
			"* If a local time does not exist, because the clocks move forward, the time moves forward by the gap. " +
			"In `America/Denver`, `2026-03-08T02:30:00` becomes `2026-03-08T03:30:00-06:00`.\n" +
			"* If a local time occurs twice, because the clocks move back, the function uses the earlier instant. " +
			"In `America/Denver`, `2026-11-01T01:30:00` becomes `2026-11-01T01:30:00-06:00`.\n" +
			"* A zero offset prints as `Z`. Fractional seconds stay, without trailing zeros.\n\n" +
			"Core `formatdate` keeps the offset of its input, so `formatdate(\"hh:mm\", result)` gives the local time.\n\n" +
			"The provider embeds version 2025b of the IANA time zone database and never reads the time zone files of the system. " +
			"So the result is the same on every machine. It can change only in a provider release that updates the database.",
		Parameters: []function.Parameter{
			function.StringParameter{
				Name:                "timestamp",
				MarkdownDescription: "An RFC 3339 timestamp, such as `2026-07-01T08:00:00Z`, or a local time without an offset, such as `2026-07-01T02:00:00`.",
			},
			function.StringParameter{
				Name:                "zone",
				MarkdownDescription: "An IANA time zone name, such as `America/Denver`, `Europe/Paris`, or `UTC`. Case matters.",
			},
		},
		Return: function.StringReturn{},
	}
}

func (f TimezoneConvertFunction) Run(ctx context.Context, req function.RunRequest, resp *function.RunResponse) {
	var timestamp, zone string

	resp.Error = req.Arguments.Get(ctx, &timestamp, &zone)
	if resp.Error != nil {
		return
	}

	result, err := convertTimezone(timestamp, zone)
	if err != nil {
		var argErr *timezoneArgError
		if errors.As(err, &argErr) {
			resp.Error = function.NewArgumentFuncError(argErr.position, err.Error())
		} else {
			resp.Error = function.NewFuncError(err.Error())
		}
		return
	}

	resp.Error = resp.Result.Set(ctx, result)
}

type timezoneArgError struct {
	position int64
	message  string
}

func (e *timezoneArgError) Error() string { return e.message }

// convertTimezone converts timestamp to zone and returns an RFC 3339 timestamp.
// The error messages do not show the values, because a value can be sensitive.
func convertTimezone(timestamp, zone string) (string, error) {
	loc, err := loadZone(zone)
	if err != nil {
		return "", err
	}

	if t, err := time.Parse(time.RFC3339Nano, timestamp); err == nil {
		return t.In(loc).Format(time.RFC3339Nano), nil
	}
	// The fraction in the layout is optional, so "2026-07-01T02:00:00" also parses.
	wall, err := time.Parse("2006-01-02T15:04:05.999999999", timestamp)
	if err != nil {
		return "", &timezoneArgError{0, `timestamp must be an RFC 3339 timestamp, such as "2026-07-01T08:00:00Z", ` +
			`or a local time without an offset, such as "2026-07-01T02:00:00"`}
	}
	return wallToInstant(wall, loc).In(loc).Format(time.RFC3339Nano), nil
}

func loadZone(zone string) (*time.Location, error) {
	files, err := zoneFiles()
	if err != nil {
		return nil, err
	}
	// An exact name lookup, so "Local", "", and a different case fail on every machine.
	f, ok := files[zone]
	if !ok {
		return nil, &timezoneArgError{1, `zone must be an IANA time zone name, such as "America/Denver" or "UTC"`}
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return nil, err
	}
	return time.LoadLocationFromTZData(zone, data)
}

// wallToInstant returns the instant at which the clocks in loc show wall, which holds the wall time in UTC fields.
// It follows the "compatible" rule of JavaScript Temporal: a repeated wall time uses the earlier instant,
// and a skipped wall time moves forward by the gap. time.Date does not promise either result.
func wallToInstant(wall time.Time, loc *time.Location) time.Time {
	offsetAt := func(t time.Time) time.Duration {
		_, offset := t.In(loc).Zone()
		return time.Duration(offset) * time.Second
	}
	// The offsets a day before and after cover every change, because no zone changes twice in a day.
	before, after := offsetAt(wall.Add(-24*time.Hour)), offsetAt(wall.Add(24*time.Hour))

	var found *time.Time
	for _, offset := range []time.Duration{before, after} {
		t := wall.Add(-offset)
		if offsetAt(t) == offset && (found == nil || t.Before(*found)) {
			found = &t
		}
	}
	if found != nil {
		return *found
	}
	// The wall time is in a gap. With the offset from before the gap, the instant is after the change by the gap length.
	return wall.Add(-before)
}
