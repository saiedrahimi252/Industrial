package textutils

import (
	"fmt"
	"regexp"
	"strings"
)

var spaces = regexp.MustCompile(` +`)
var digitMap = strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9", "٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9")

func NormalizeFA(text string) string {
	if text == "" {
		return ""
	}
	replacer := strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک", "ة", "ه", "أ", "ا", "إ", "ا", "آ", "ا", "ۀ", "ه")
	return strings.ToLower(strings.TrimSpace(spaces.ReplaceAllString(replacer.Replace(text), " ")))
}

func NormalizeTimeText(value any) string {
	if value == nil {
		return ""
	}
	text := strings.TrimSpace(digitMap.Replace(strings.TrimSpace(fmt.Sprint(value))))
	if text == "" {
		return ""
	}
	if strings.Contains(text, ":") {
		parts := strings.Split(text, ":")
		if len(parts) != 2 || !regexp.MustCompile(`^\d+$`).MatchString(parts[0]) || !regexp.MustCompile(`^\d+$`).MatchString(parts[1]) {
			return text
		}
		minutes := 0
		fmt.Sscanf(parts[1], "%d", &minutes)
		if minutes < 0 || minutes > 59 {
			return text
		}
		hours := 0
		fmt.Sscanf(parts[0], "%d", &hours)
		return fmt.Sprintf("%02d:%02d", hours, minutes)
	}
	if regexp.MustCompile(`^\d+(?:\.0+)?$`).MatchString(text) {
		var n float64
		fmt.Sscanf(text, "%f", &n)
		return fmt.Sprintf("%02d:00", int(n))
	}
	return text
}
