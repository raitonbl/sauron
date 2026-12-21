package components

import (
	"fmt"
	"time"
)

// How long something took, to the second: 41s, 14m32s, 2h3m.
func Duration(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
}

// How long ago t was, in its largest unit: 41s, 14m, 3h, 2d.
func Age(t, now time.Time) string {
	d := max(now.Sub(t), 0)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// The time between start and end, or until now while it has not ended; empty before it started.
func Elapsed(start, end *time.Time, now time.Time) string {
	if start == nil {
		return ""
	}
	if end == nil {
		return Duration(now.Sub(*start))
	}
	return Duration(end.Sub(*start))
}
