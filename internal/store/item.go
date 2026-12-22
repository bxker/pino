package store

import (
	"math"
	"strconv"
	"strings"
)

// Item is one items/<id> document. The app writes these and its fields vary by type (a
// form may store "30" or 30), so they are read leniently, the way the app reads them.
type Item map[string]any

func (it Item) Str(k string) string {
	switch v := it[k].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// Set: what JavaScript calls truthy.
func (it Item) Set(k string) bool {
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

func (it Item) Num(k string) (float64, bool) {
	switch v := it[k].(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

func (it Item) Who() []string {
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
