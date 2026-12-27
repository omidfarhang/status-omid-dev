package store

import (
	"fmt"
	"time"
	_ "time/tzdata"
)

func DisplayLocation(zone string) (*time.Location, error) {
	if zone == "Local" || len(zone) > 128 {
		return nil, fmt.Errorf("invalid timezone")
	}
	return time.LoadLocation(zone)
}

func sqlGroupDuration(duration time.Duration, start, end time.Time) time.Duration {
	if start.Location() == time.UTC {
		return duration
	}
	for current := start; current.Before(end); {
		_, offset := current.Zone()
		if offset%3600 != 0 {
			return time.Minute
		}
		_, until := current.ZoneBounds()
		if until.IsZero() {
			break
		}
		current = until
	}
	return min(duration, time.Hour)
}

func calendarDay(at time.Time) time.Time {
	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, at.Location())
}

func NextBucket(at time.Time, duration time.Duration) time.Time {
	if duration == 24*time.Hour {
		return at.AddDate(0, 0, 1)
	}
	return at.Add(duration)
}

func LocalBucket(at time.Time, duration time.Duration) time.Time {
	if duration == 24*time.Hour {
		return calendarDay(at)
	}
	_, offset := at.Zone()
	shift := time.Duration(offset) * time.Second
	return at.Add(shift).Truncate(duration).Add(-shift)
}
