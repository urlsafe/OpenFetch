package sysinfo

import (
	"fmt"
	"math"
	"time"
)

// HumanBytes formats a byte count using IEC units, e.g. "7.6 GiB".
func HumanBytes(b uint64) string {
	const unit = 1024.0
	if b < 1024 {
		return fmt.Sprintf("%d B", b)
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB"}
	v := float64(b)
	i := -1
	for v >= unit && i < len(units)-1 {
		v /= unit
		i++
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[i])
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// UptimeLong formats uptime like fastfetch: "3 hours, 12 mins".
func UptimeLong(sec float64) string {
	s := int64(sec)
	if s < 0 {
		s = 0
	}
	days := s / 86400
	hours := (s % 86400) / 3600
	mins := (s % 3600) / 60
	secs := s % 60
	plural := func(n int64, word string) string {
		if n == 1 {
			return fmt.Sprintf("%d %s", n, word)
		}
		return fmt.Sprintf("%d %ss", n, word)
	}
	switch {
	case days > 0:
		return fmt.Sprintf("%s, %s", plural(days, "day"), plural(hours, "hour"))
	case hours > 0:
		return fmt.Sprintf("%s, %s", plural(hours, "hour"), plural(mins, "min"))
	case mins > 0:
		return fmt.Sprintf("%s, %s", plural(mins, "min"), plural(secs, "sec"))
	default:
		return plural(secs, "sec")
	}
}

// UptimeShort formats uptime compactly: "3h 12m".
func UptimeShort(sec float64) string {
	s := int64(sec)
	if s < 0 {
		s = 0
	}
	days := s / 86400
	hours := (s % 86400) / 3600
	mins := (s % 3600) / 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}

// FormatClock formats seconds as mm:ss (or h:mm:ss for long media).
func FormatClock(sec float64) string {
	if math.IsNaN(sec) || sec < 0 {
		sec = 0
	}
	s := int(sec)
	h := s / 3600
	m := (s % 3600) / 60
	ss := s % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, ss)
	}
	return fmt.Sprintf("%02d:%02d", m, ss)
}

// Pct returns a rounded percentage 0..100 from part/total.
func Pct(part, total uint64) int {
	if total == 0 {
		return 0
	}
	p := float64(part) / float64(total) * 100
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return int(math.Round(p))
}

// Frac returns part/total clamped to [0,1].
func Frac(part, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return math.Min(1, math.Max(0, float64(part)/float64(total)))
}

// ClockNow returns the current time; it exists so callers can format timestamps.
func ClockNow() time.Time { return time.Now() }
