package apphelpers

import (
	"math"
	"strconv"
	"strings"
)

func ParseHours(value any) float64 {
	if value == nil {
		return 0
	}
	text := strings.TrimSpace(toString(value))
	if text == "" {
		return 0
	}
	if strings.Contains(text, ":") {
		parts := strings.Split(text, ":")
		if len(parts) >= 1 {
			hours, err := strconv.ParseFloat(parts[0], 64)
			if err != nil {
				return 0
			}
			minutes := 0.0
			if len(parts) > 1 && parts[1] != "" {
				minutes, err = strconv.ParseFloat(parts[1], 64)
				if err != nil {
					return 0
				}
			}
			return hours + minutes/60
		}
	}
	n, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return n
}
func toString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32)
	default:
		return ""
	}
}
