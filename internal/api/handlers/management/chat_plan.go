package management

import (
	"errors"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"
)

// Dates and clocks are wall times in the selected IANA zone, never server-local offsets.
type chatPlan struct {
	AuthIDs  []string `json:"auth_ids"`
	Model    string   `json:"model"`
	Prompt   string   `json:"prompt"`
	Zone     string   `json:"zone"`
	Repeat   string   `json:"repeat"`
	Start    string   `json:"start"`
	End      string   `json:"end,omitempty"`
	Times    []string `json:"times"`
	Weekdays []int    `json:"weekdays,omitempty"`
	Dates    []string `json:"dates,omitempty"`
}

func validChatPrompt(s string) bool { return strings.TrimSpace(s) != "" && len(s) <= 100000 }

func (p *chatPlan) validate() error {
	p.Model = strings.TrimSpace(p.Model)
	if len(p.AuthIDs) == 0 || len(p.AuthIDs) > 500 || len(p.Model) == 0 || len(p.Model) > 512 || !validChatPrompt(p.Prompt) {
		return errors.New("select 1–500 OAuth credentials, a model and a message (up to 100000 bytes)")
	}
	seen := make(map[string]bool)
	for _, id := range p.AuthIDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			return errors.New("invalid or duplicate credential")
		}
		seen[id] = true
	}
	if _, err := time.LoadLocation(p.Zone); err != nil || p.Zone == "" || p.Zone == "Local" {
		return errors.New("invalid time zone")
	}
	if len(p.Times) == 0 || len(p.Times) > 24 || (p.Repeat == "once" && len(p.Times) != 1) {
		return errors.New("invalid number of times")
	}
	for _, clock := range p.Times {
		if _, err := time.Parse("15:04", clock); err != nil || len(clock) != 5 {
			return errors.New("invalid time (HH:mm)")
		}
	}
	slices.Sort(p.Times)
	p.Times = slices.Compact(p.Times)
	if p.Repeat != "weekly" {
		p.Weekdays = nil
	}
	if p.Repeat != "dates" {
		p.Dates = nil
	}
	switch p.Repeat {
	case "once", "daily", "monthly", "yearly":
	case "weekly":
		if len(p.Weekdays) == 0 || len(p.Weekdays) > 7 || slices.Min(p.Weekdays) < 0 || slices.Max(p.Weekdays) > 6 {
			return errors.New("select weekdays")
		}
	case "dates":
		if len(p.Dates) == 0 || len(p.Dates) > 366 {
			return errors.New("select 1–366 dates")
		}
		for _, d := range p.Dates {
			if _, err := time.Parse(time.DateOnly, d); err != nil {
				return errors.New("invalid date")
			}
		}
		slices.Sort(p.Dates)
		p.Dates = slices.Compact(p.Dates)
		p.Start, p.End = p.Dates[0], p.Dates[len(p.Dates)-1]
	default:
		return errors.New("invalid repeat mode")
	}
	if _, err := time.Parse(time.DateOnly, p.Start); err != nil {
		return errors.New("invalid start date")
	}
	if p.End != "" {
		if _, err := time.Parse(time.DateOnly, p.End); err != nil || p.End < p.Start {
			return errors.New("invalid end date")
		}
	}
	return nil
}

func (p chatPlan) next(after time.Time) time.Time {
	loc, err := time.LoadLocation(p.Zone)
	if err != nil {
		return time.Time{}
	}
	start, err := time.Parse(time.DateOnly, p.Start)
	if err != nil {
		return time.Time{}
	}
	// Iterate calendar dates in UTC so a missing local midnight cannot skip a day.
	today, _ := time.Parse(time.DateOnly, after.In(loc).Format(time.DateOnly))
	day := start
	if today.After(day) {
		day = today
	}
	at := func(date string) time.Time {
		for _, clock := range p.Times {
			wall := date + " " + clock
			candidate, errParse := time.ParseInLocation("2006-01-02 15:04", wall, loc)
			// Skip gaps and pick a single instant for a repeated DST wall time.
			if errParse == nil && candidate.After(after) && candidate.Format("2006-01-02 15:04") == wall {
				return candidate.UTC()
			}
		}
		return time.Time{}
	}
	if p.Repeat == "dates" {
		for _, date := range p.Dates {
			if date >= day.Format(time.DateOnly) {
				if t := at(date); !t.IsZero() {
					return t
				}
			}
		}
		return time.Time{}
	}
	// Eight years covers a leap day across a non-leap century.
	limit := day.AddDate(8, 0, 1)
	for ; day.Before(limit); day = day.AddDate(0, 0, 1) {
		date := day.Format(time.DateOnly)
		if p.End != "" && date > p.End {
			break
		}
		switch p.Repeat {
		case "once":
			if day.Equal(start) {
				return at(date)
			}
			return time.Time{}
		case "weekly":
			if !slices.Contains(p.Weekdays, int(day.Weekday())) {
				continue
			}
		case "yearly":
			if day.Month() != start.Month() {
				continue
			}
			fallthrough
		case "monthly":
			if day.Day() != start.Day() {
				continue
			}
		case "daily":
		default:
			return time.Time{}
		}
		if t := at(date); !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}
