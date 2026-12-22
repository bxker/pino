package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// item is one items/<id> document. The app writes these and its fields vary by type (a
// form may store "30" or 30), so they are read leniently, the way the app reads them.
type item map[string]any

func (it item) str(k string) string {
	switch v := it[k].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// set: what JavaScript calls truthy.
func (it item) set(k string) bool {
	switch v := it[k].(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0 && !math.IsNaN(v)
	}
	return true
}

func (it item) num(k string) (float64, bool) {
	switch v := it[k].(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

func (it item) who() []string {
	var out []string
	if list, ok := it["who"].([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

/* ---------- local dates: "2027-01-04" and "15:00", in the server's time zone (TZ) ---------- */

const dayFormat = "2006-01-02"

func at(day, clock string) (time.Time, bool) {
	t, err := time.ParseInLocation(dayFormat+" 15:04", day+" "+clock, time.Local)
	return t, err == nil
}

func diffDays(a, b string) (int, bool) {
	x, e1 := time.Parse(dayFormat, a)
	y, e2 := time.Parse(dayFormat, b)
	return int(x.Sub(y).Hours() / 24), e1 == nil && e2 == nil
}

func clock12(s string) string {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return s
	}
	if t.Minute() == 0 {
		return t.Format("3pm")
	}
	return t.Format("3:04pm")
}

func money(cents float64) string {
	n := int64(math.Round(cents))
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	whole := strconv.FormatInt(n/100, 10)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return fmt.Sprintf("$%s%s.%02d", sign, whole, n%100)
}

// eventOn: does the event fall on this day? Same rules as eventOn in app/core.js.
func eventOn(e item, day string) bool {
	date, until := e.str("date"), e.str("until")
	if date == "" {
		return false
	}
	if date == day {
		return true
	}
	if day < date || (until != "" && day > until) || len(date) != len(dayFormat) {
		return false
	}
	switch e.str("repeat") {
	case "weekly":
		n, ok := diffDays(day, date)
		return ok && n%7 == 0
	case "biweekly":
		n, ok := diffDays(day, date)
		return ok && n%14 == 0
	case "monthly":
		return day[8:] == date[8:]
	case "yearly":
		return day[5:] == date[5:]
	}
	return false
}

/* ---------- what is due between two moments ---------- */

type line struct {
	who  []string
	text string
}

// notice is one reminder. An empty who means everyone. The morning summary has lines
// instead of a title and body, because each device gets only its person's.
type notice struct {
	key, title, body, tag, url string
	who                        []string
	at                         time.Time
	lines                      []line
}

// due lists what falls after from, up to and including to.
func due(items []item, from, to time.Time) []notice {
	var out []notice
	within := func(t time.Time) bool { return t.After(from) && !t.After(to) }
	var days []string
	last := to.In(time.Local).AddDate(0, 0, 1).Format(dayFormat)
	for d := from.In(time.Local).AddDate(0, 0, -1); ; d = d.AddDate(0, 0, 1) {
		day := d.Format(dayFormat)
		if day > last {
			break
		}
		days = append(days, day)
	}
	for _, r := range items {
		id := r.str("id")
		switch {
		case r.str("type") == "event" && r.set("start") && r.str("alert") != "none":
			start := r.str("start")
			mins := 10.0
			if a, given := r["alert"]; given && a != nil && a != "" {
				var ok bool
				if mins, ok = r.num("alert"); !ok {
					continue
				}
			}
			for _, day := range days {
				if !eventOn(r, day) {
					continue
				}
				t, ok := at(day, start)
				t = t.Add(-time.Duration(mins * float64(time.Minute)))
				if !ok || !within(t) {
					continue
				}
				body := "At " + clock12(start)
				if mins == 0 {
					body = "Now"
				} else if mins >= 1440 {
					body = "Tomorrow at " + clock12(start)
				}
				if where := r.str("where"); where != "" {
					body += " · " + where
				}
				out = append(out, notice{key: "ev:" + id + ":" + day, at: t, who: r.who(), tag: "ev-" + id, title: r.str("title"), body: body, url: "/#calendar"})
			}
		case r.str("type") == "task" && !r.set("done") && r.set("due") && r.set("time"):
			if t, ok := at(r.str("due"), r.str("time")); ok && within(t) {
				out = append(out, notice{key: "tk:" + id + ":" + r.str("due") + "T" + r.str("time"), at: t, who: r.who(), tag: "tk-" + id, title: "To do: " + r.str("title"), body: "Due now", url: "/#tasks"})
			}
		}
	}
	// The morning summary, at 8:00.
	for _, day := range days {
		t, _ := at(day, "08:00")
		if !within(t) {
			continue
		}
		var lines []line
		for _, r := range items {
			title := r.str("title")
			switch r.str("type") {
			case "event":
				if r.set("start") || r.str("alert") == "none" || !eventOn(r, day) {
					continue
				}
			case "task":
				if r.set("done") || !r.set("due") || r.set("time") || r.str("due") > day {
					continue
				}
				if r.str("due") < day {
					title += " (late)"
				}
			case "bill":
				if r.set("paidFor") || r.set("autopay") || r.str("due") != day {
					continue
				}
				title = "Pay " + title
				if r.set("amount") {
					cents, _ := r.num("amount")
					title += " " + money(cents)
				}
			case "routine":
				if !r.set("next") || r.str("next") > day {
					continue
				}
			default:
				continue
			}
			lines = append(lines, line{r.who(), title})
		}
		if len(lines) > 0 {
			out = append(out, notice{key: "am:" + day, at: t, lines: lines, tag: "today", url: "/#today"})
		}
	}
	return out
}
