package tui

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DateTimeMode determines which parts of a timestamp a [DateTimeInput] edits.
type DateTimeMode int

const (
	// DateTime edits both date and clock time.
	DateTime DateTimeMode = iota
	// DateOnly edits a calendar day.
	DateOnly
	// TimeOnly edits a clock time independent of the date.
	TimeOnly
)

// DateFormat controls numeric dates in a [DateTimeInput] or [Calendar].
// The zero value uses [DateISO].
type DateFormat string

const (
	// DateISO shows 2026-12-31.
	DateISO DateFormat = "YYYY-MM-DD"
	// DateDMY shows 31.12.2026.
	DateDMY DateFormat = "DD.MM.YYYY"
	// DateMDY shows 12/31/2026 and reads slash dates month-first.
	DateMDY DateFormat = "MM/DD/YYYY"
)

func (f DateFormat) layout() string {
	switch f {
	case DateDMY:
		return "02.01.2006"
	case DateMDY:
		return "01/02/2006"
	default:
		return time.DateOnly
	}
}

// ParseDateTime reads a date, clock time or both relative to ref, to the
// second. Dates use ref's location. DateOnly returns local midnight and
// TimeOnly uses January 1 of year zero in UTC, like time.Parse("15:04", ...).
// In DateTime mode an omitted date or clock comes from ref. A bare one-
// or two-digit number is a day except in TimeOnly, where it is an hour.
//
// Dates include ISO (2026-12-03, 20261203), day-first (3.12., 3/12/26),
// named months (3 December, Dec 3 2026), today, yesterday, tomorrow and
// weekdays (Fri, next Monday, last Tue). Month, weekday and relative day
// names also work in German. An omitted month or year or a bare weekday
// means the next occurrence including today. Two-digit years are 20xx.
//
// Clocks include 9:05, 0905, 9am, 2:30 pm, 17:30:45, noon and midnight.
// Combine with a space, T, "at" or "um". Signed offsets use d (the default),
// w, mo, y for dates and h, m for times, e.g. "+2w 9am" or "-30m".
// "in 2 days" and "in 30 minutes" work too. A pasted RFC 3339 timestamp
// is converted to the reference location.
func ParseDateTime(text string, mode DateTimeMode, ref time.Time) (time.Time, error) {
	return DateISO.ParseDateTime(text, mode, ref)
}

// ParseDateTime reads the same inputs as [ParseDateTime], using month-first
// slash dates for DateMDY. Dotted dates are always day-first.
func (f DateFormat) ParseDateTime(text string, mode DateTimeMode, ref time.Time) (time.Time, error) {
	return f.parseDateTime(text, mode, ref, ref, false)
}

func dateText(text string) string {
	s := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if after, ok := strings.CutPrefix(s, "in "); ok {
		return "+" + after
	}
	return s
}

// Relative clocks measure elapsed time from the supplied reference.
func clockDelta(s string) (time.Duration, bool) {
	if s == "now" || s == "jetzt" {
		return 0, true
	}
	m := clockOffset.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(m[1])
	unit := time.Minute
	if m[2][0] != 'm' {
		unit = time.Hour
	}
	return time.Duration(n) * unit, true
}

// base supplies the untouched part when replacing only the date or time
// of an existing value. Relative expressions always count from ref.
func (f DateFormat) parseDateTime(text string, mode DateTimeMode, ref, base time.Time, rangeEnd bool) (time.Time, error) {
	s := dateText(text)
	if s == "" {
		return time.Time{}, errors.New("enter a value")
	}
	if mode == DateTime && len(s) >= len("2006-01-02T15:04:05Z") && s[10] == 't' {
		if stamp, err := time.Parse(time.RFC3339, strings.ToUpper(s)); err == nil {
			t := stamp.In(ref.Location()).Truncate(time.Second)
			if validYear(t) {
				return t, nil
			}
		}
	}
	ref = ref.Truncate(time.Second)
	if mode != DateOnly {
		if delta, ok := clockDelta(s); ok {
			start := normalizeTime(ref, mode)
			t := start.Add(delta)
			if mode == TimeOnly && rangeEnd && !civilDay(t).Equal(civilDay(start)) {
				return time.Time{}, errors.New("time range crosses midnight, use a date and time range")
			}
			if mode == TimeOnly || validYear(t) {
				return normalizeTime(t, mode), nil
			}
			return time.Time{}, errors.New("time outside supported years")
		}
	}
	if mode != TimeOnly {
		if d, ok := f.parseDay(s, ref); ok {
			if mode == DateOnly {
				base = time.Time{}
			}
			return combineDay(d, base, ref.Location())
		}
	}
	if mode == DateOnly {
		return time.Time{}, errors.New("use a valid date, e.g. Fri or " + f.example())
	}
	if clock, ok := parseClock(s); ok && (mode == TimeOnly || !shortNumber.MatchString(s)) {
		if mode == TimeOnly {
			return clock, nil
		}
		return combineDay(base, clock, ref.Location())
	}
	if mode == TimeOnly {
		return time.Time{}, errors.New("use a time, e.g. 9:05, 1430 or 3pm")
	}
	if m := datedClock.FindStringSubmatch(s); m != nil {
		// Do not reinterpret a bad explicit year (29 Feb 2023) as 20:23.
		if date := namedDay.FindStringSubmatch(s); date != nil && date[5] != "" {
			return time.Time{}, errors.New("that date does not exist")
		}
		if d, ok := f.parseDay(m[1], ref); ok {
			if clock, ok := parseClock(m[2]); ok {
				return combineDay(d, clock, ref.Location())
			}
		}
	}
	return time.Time{}, errors.New("use a valid date and time, e.g. Fri 9:05 or " + f.example() + " 14:30")
}

func (f DateFormat) example() string {
	return time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC).Format(f.layout())
}

func normalizeTime(t time.Time, mode DateTimeMode) time.Time {
	if mode == TimeOnly {
		return time.Date(0, 1, 1, t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
	}
	return t.Truncate(time.Second)
}

// Calendar arithmetic uses civil dates in UTC. Only resolve a wall clock
// in the user's zone once, checking for gaps at daylight saving changes.
func civilDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func validYear(t time.Time) bool { return t.Year() >= 1 && t.Year() <= 9999 }

func combineDay(day, clock time.Time, loc *time.Location) (time.Time, error) {
	h, m, s := clock.Clock()
	t := time.Date(day.Year(), day.Month(), day.Day(), h, m, s, 0, loc)
	if !validYear(t) || !civilDay(t).Equal(civilDay(day)) || t.Hour() != h || t.Minute() != m || t.Second() != s {
		return time.Time{}, errors.New("that local date or time does not exist")
	}
	return t, nil
}

// shiftMonth remembers the preferred day across shorter months, so going
// forward from Jan 31 twice lands on Mar 31, even in a leap year.
func shiftMonth(day time.Time, months, preferred int) time.Time {
	first := time.Date(day.Year(), day.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(preferred, last)-1)
}

var (
	shortNumber = regexp.MustCompile(`^[0-9]{1,2}$`)
	isoDay      = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	compactDay  = regexp.MustCompile(`^\d{8}$`)
	numericDay  = regexp.MustCompile(`^(\d{1,2})[./](\d{1,2})(?:[./](\d{2}|\d{4}))?\.?$`)
	namedDay    = regexp.MustCompile(`^(?:(\d{1,2})\.? ([a-zä]+)\.?|([a-zä]+)\.? (\d{1,2}))(?:,? (\d{2}|\d{4}))?$`)
	dayOffset   = regexp.MustCompile(`^([+-]\d{1,6}) ?(d|days?|tag|tagen?|w|weeks?|wochen?|mo|months?|monat(?:en?)?|y|years?|jahr(?:en?)?)?$`)
	clockOffset = regexp.MustCompile(`^([+-]\d{1,6}) ?(h|hours?|stunden?|m|mins?|minutes?|minuten?)$`)
	clockText   = regexp.MustCompile(`^(\d{1,2})(?:(?::|h|\*)?(\d{2})(?::(\d{2}))?)? ?(am|pm|uhr)?$`)
	datedClock  = regexp.MustCompile(`^(.+?)(?: (?:at |um )?|t)(\d[\d:h*]*(?: ?(?:am|pm|uhr))?|noon|midnight|mittag|mitternacht)$`)
)

var weekdays = [...]string{
	"su sun sunday so sonntag", "mo mon monday montag", "tu tue tues tuesday di dienstag",
	"we wed wednesday mi mittwoch", "th thu thur thurs thursday do donnerstag",
	"fr fri friday freitag", "sa sat saturday samstag",
}

var months = [...]string{
	"jan january januar", "feb february februar", "mar march mär märz maerz mrz",
	"apr april", "may mai", "jun june juni", "jul july juli", "aug august",
	"sep sept september", "oct october okt oktober", "nov november", "dec december dez dezember",
}

func nameIndex(names []string, name string) int {
	for i, aliases := range names {
		for alias := range strings.SplitSeq(aliases, " ") {
			if name == alias {
				return i
			}
		}
	}
	return -1
}

func (f DateFormat) parseDay(s string, ref time.Time) (time.Time, bool) {
	today := civilDay(ref)
	switch s {
	case "today", "heute", ".":
		return today, true
	case "tomorrow", "morgen":
		return today.AddDate(0, 0, 1), true
	case "yesterday", "gestern":
		return today.AddDate(0, 0, -1), true
	case "übermorgen", "uebermorgen":
		return today.AddDate(0, 0, 2), true
	case "vorgestern":
		return today.AddDate(0, 0, -2), true
	}
	if m := dayOffset.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[1])
		switch {
		case strings.HasPrefix(m[2], "y"), strings.HasPrefix(m[2], "j"):
			return shiftMonth(today, n*12, today.Day()), true
		case strings.HasPrefix(m[2], "mo"):
			return shiftMonth(today, n, today.Day()), true
		case strings.HasPrefix(m[2], "w"):
			n *= 7
		}
		return today.AddDate(0, 0, n), true
	}
	name := strings.TrimSuffix(s, ".")
	name, next := strings.CutPrefix(name, "next ")
	name, last := strings.CutPrefix(name, "last ")
	if wd := nameIndex(weekdays[:], name); wd >= 0 && (!next || !last) {
		diff := (wd - int(today.Weekday()) + 7) % 7
		if last {
			diff -= 7
		} else if next && diff == 0 {
			diff = 7
		}
		return today.AddDate(0, 0, diff), true
	}
	return f.parseDayNumber(s, today)
}

func (f DateFormat) parseDayNumber(s string, today time.Time) (time.Time, bool) {
	var day, month, year string
	if shortNumber.MatchString(s) {
		day = s
	} else if compactDay.MatchString(s) {
		year, month, day = s[:4], s[4:6], s[6:]
	} else if m := isoDay.FindStringSubmatch(s); m != nil {
		year, month, day = m[1], m[2], m[3]
	} else if m := numericDay.FindStringSubmatch(s); m != nil {
		if strings.Contains(s, ".") && strings.Contains(s, "/") {
			return time.Time{}, false
		}
		day, month, year = m[1], m[2], m[3]
		if f == DateMDY && strings.Contains(s, "/") {
			day, month = month, day
		}
	} else if m := namedDay.FindStringSubmatch(s); m != nil {
		day, year = m[1]+m[4], m[5]
		month = strconv.Itoa(1 + nameIndex(months[:], m[2]+m[3]))
	} else {
		return time.Time{}, false
	}
	d, _ := strconv.Atoi(day)
	mo, _ := strconv.Atoi(month)
	y, _ := strconv.Atoi(year)
	if len(year) == 2 {
		y += 2000
	}
	if d < 1 || d > 31 || month != "" && (mo < 1 || mo > 12) {
		return time.Time{}, false
	}
	// Up to eight years between leap days at a century boundary.
	for i := 0; i <= 8; i++ {
		switch {
		case month == "":
			first := shiftMonth(today, i, 1)
			y, mo = first.Year(), int(first.Month())
		case year == "":
			y = today.Year() + i
		}
		t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
		valid := t.Day() == d && validYear(t)
		if year != "" || valid && !t.Before(today) {
			return t, valid
		}
	}
	return time.Time{}, false
}

func parseClock(s string) (time.Time, bool) {
	switch s {
	case "noon", "mittag":
		s = "12"
	case "midnight", "mitternacht":
		s = "0"
	}
	m := clockText.FindStringSubmatch(s)
	if m == nil {
		return time.Time{}, false
	}
	hour, _ := strconv.Atoi(m[1])
	minute, _ := strconv.Atoi(m[2])
	second, _ := strconv.Atoi(m[3])
	if m[4] == "am" || m[4] == "pm" {
		if hour < 1 || hour > 12 {
			return time.Time{}, false
		}
		hour %= 12
		if m[4] == "pm" {
			hour += 12
		}
	}
	return time.Date(0, 1, 1, hour, minute, second, 0, time.UTC), hour < 24 && minute < 60 && second < 60
}
