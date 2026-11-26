package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

// timeLayouts are tried in order when decoding a timestamp.
//
// The API is not consistent: slip timestamps carry an offset
// ("2025-02-07T14:00:30+07:00") while transaction timestamps do not
// ("2026-07-08T17:38:39.744917"). A plain time.Time rejects the latter, so
// every timestamp in this package uses Time instead.
var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02",
}

// Time is an API timestamp.
//
// It embeds time.Time, so the usual methods are available directly:
//
//	result.Info.TransDateTime.Year()
//	result.Info.TransDateTime.Format(time.RFC3339)
//
// A timestamp without an offset is interpreted as UTC, matching how
// encoding/json would treat it.
type Time struct {
	time.Time
}

func (t *Time) UnmarshalJSON(raw []byte) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		t.Time = time.Time{}
		return nil
	}

	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return fmt.Errorf("timestamp is not a string: %w", err)
	}
	if value == "" {
		t.Time = time.Time{}
		return nil
	}

	for _, layout := range timeLayouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			t.Time = parsed
			return nil
		}
	}

	return fmt.Errorf("unrecognised timestamp %q", value)
}

func (t Time) MarshalJSON() ([]byte, error) {
	if t.Time.IsZero() {
		return []byte("null"), nil
	}
	return json.Marshal(t.Time.Format(time.RFC3339Nano))
}
