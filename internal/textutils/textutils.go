package textutils

import (
	"fmt"
	"regexp"
	"strings"
)

var spaces = regexp.MustCompile()

func NormalizeFA(s string) string {
	replacer := strings.NewReplacer(
		"ي", "ی",
		"ى", "ی",
		"ك", "ک",
		"ۀ", "ه",
		"ة", "ه",
		"ؤ", "و",
		"إ", "ا",
		"أ", "ا",
		"ٱ", "ا",
		"ـ", " ",
		"‌", " ",
	)
	s = replacer.Replace(strings.TrimSpace(s))
	return spaces.ReplaceAllString(s, " ")
}

func NormalizeTimeText(v any) string {
	s := strings.TrimSpace(fmt.Sprint(v))
	if s == "" {
		return s
	}
	s = strings.NewReplacer("۰","0","۱","1","۲","2","۳","3","۴","4","۵","5","۶","6","۷","7","۸","8","۹","9").Replace(s)
	if strings.Contains(s, ":") {
		parts := strings.Split(s, ":")
		if len(parts) == 2 && len(parts[0]) == 1 {
			return "0" + s
		}
	}
	return s
}
