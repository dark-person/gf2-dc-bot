package calendar

import (
	"fmt"
	"strings"
	"time"
)

// ParseDateRange parses start and end date strings in 'yyyyMMdd' format,
// validates that both dates are real calendar dates and start date is not after end date,
// and returns them in integer database format.
func ParseDateRange(startStr string, endStr string) (int, int, error) {
	startStr = strings.TrimSpace(startStr)
	endStr = strings.TrimSpace(endStr)

	// Validate exact length for yyyyMMdd format
	if len(startStr) != 8 || len(endStr) != 8 {
		return -1, -1, fmt.Errorf("date must be 8 digits in yyyyMMdd format")
	}

	// Parse start date with local timezone
	startTime, err := time.ParseInLocation("20060102", startStr, time.Local)
	if err != nil {
		return -1, -1, fmt.Errorf("invalid start date '%s'", startStr)
	}

	// Parse end date with local timezone
	endTime, err := time.ParseInLocation("20060102", endStr, time.Local)
	if err != nil {
		return -1, -1, fmt.Errorf("invalid end date '%s'", endStr)
	}

	// Ensure start date is not after end date
	if startTime.After(endTime) {
		return -1, -1, fmt.Errorf("start date (%s) cannot be after end date (%s)", startStr, endStr)
	}

	return ConvertTimeToInt(startTime), ConvertTimeToInt(endTime), nil
}

// Convert time to database format.
func ConvertTimeToInt(t time.Time) int {
	year := t.Year()
	month := t.Month()
	day := t.Day()

	return year*10000 + int(month)*100 + day
}

// Convert database format to time, with system timezone.
func ConvertIntToTime(date int) time.Time {
	year := date / 10000
	month := (date % 10000) / 100
	day := date % 100

	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.Local)
}
