package calendar

import (
	"fmt"
	"slices"
	"time"
)

// Get latest activity from database.
func (c *Calendar) getLatestRangedActivity() ([]CalendarItem, error) {
	return c.getCalendarItems(
		`SELECT schedule_name, start_at, end_at, is_predicted FROM (
			SELECT schedule_name, start_at, end_at, is_predicted FROM calendar_ranged ORDER BY start_at DESC
		) GROUP BY schedule_name`,
	)
}

// Get latest deadline for cycled event item from database.
func (c *Calendar) getLatestDeadline() ([]CycledEventItem, error) {
	return c.getCycledEventItem(
		`SELECT cycle_event_id, cycle_event_name, deadline_at, is_auto_calc, cycle_day, remind_before FROM (
			SELECT evt.cycle_event_id, cycle_event_name, deadline_at, is_auto_calc, cycle_day, remind_before 
				FROM calendar_cycled_event evt 
				LEFT JOIN const_cycle_event const ON evt.cycle_event_id = const.cycle_event_id 
 				ORDER BY deadline_at DESC
		) GROUP BY cycle_event_id`,
	)
}

// Get all ongoing activity (i.e. current & future activity) from database.
func (c *Calendar) GetOngoingActivity(t time.Time) ([]CalendarItem, error) {
	return c.getCalendarItems(
		"SELECT schedule_name, start_at, end_at, is_predicted FROM `calendar_ranged` WHERE start_at < ? ORDER BY start_at",
		ConvertTimeToInt(t))
}

// Get all current activity from database.
func (c *Calendar) GetCurrentActivity(t time.Time) ([]CalendarItem, error) {
	return c.getCalendarItems(
		"SELECT schedule_name, start_at, end_at, is_predicted FROM `calendar_ranged` WHERE start_at <= ? AND end_at >= ? ORDER BY start_at",
		ConvertTimeToInt(t), ConvertTimeToInt(t))
}

// Get all upcoming deadline (which is nearly expired) from database.
// This method will only return the latest event for each event type.
func (c *Calendar) GetUpcomingDeadline(t time.Time) ([]CycledEventItem, error) {
	return c.getCycledEventItem(`SELECT evt.cycle_event_id, cycle_event_name, deadline_at, is_auto_calc, cycle_day, remind_before FROM calendar_cycled_event evt 
LEFT JOIN const_cycle_event const ON evt.cycle_event_id = const.cycle_event_id 
WHERE deadline_at >= ? ORDER BY deadline_at`,
		ConvertTimeToInt(t))
}

// GetScheduleNames returns all available event schedule names from const_schedule_name table.
func (c *Calendar) GetScheduleNames() ([]string, error) {
	return c.getScheduleNames()
}

// AddRangedActivity validates the event name and date range,
// then inserts a new confirmed activity row into calendar_ranged table.
func (c *Calendar) AddRangedActivity(name string, startAt int, endAt int) error {
	// Validate date range order
	if startAt <= 0 || endAt <= 0 || startAt > endAt {
		return fmt.Errorf("invalid date range: %d ~ %d", startAt, endAt)
	}

	// Validate schedule name exists in const_schedule_name
	names, err := c.getScheduleNames()
	if err != nil {
		return fmt.Errorf("failed to query schedule names: %v", err)
	}

	if !slices.Contains(names, name) {
		return fmt.Errorf("unknown schedule name: %s", name)
	}

	// Build confirmed calendar item and insert into database
	item := CalendarItem{
		Name:        name,
		StartAt:     startAt,
		EndAt:       endAt,
		IsPredicted: false,
	}

	return c.insertRangedItem(item)
}
