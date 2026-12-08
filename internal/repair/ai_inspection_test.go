package repair

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/saiedrahimi252/industrial/internal/config"
)

func TestParseAIInspectionContent(t *testing.T) {
	got, err := parseAIInspectionContent("{\"items\":[\"کنترل فشار روغن\",\"بررسی نشتی هیدرولیک\",\"کنترل فشار روغن\"]}")
	if err != nil {
		t.Fatalf("parseAIInspectionContent returned error: %v", err)
	}
	want := []string{"کنترل فشار روغن", "بررسی نشتی هیدرولیک"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected items: got %#v want %#v", got, want)
	}
}

func TestFilterUniqueAIInspectionItemsNormalizesPersianDigitsAndLetters(t *testing.T) {
	got := filterUniqueAIInspectionItems(
		[]string{"کنترل بلبرینگ ۶۰۰۲", "بررسی موتور"},
		[]string{"كنترل بلبرينگ 6002"},
	)
	want := []string{"بررسی موتور"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected unique items: got %#v want %#v", got, want)
	}
}

func TestBuildGeminiInspectionRequest(t *testing.T) {
	body, err := buildGeminiInspectionRequest("system rules", "device details")
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["systemInstruction"]; !ok {
		t.Fatal("systemInstruction missing")
	}
	if _, ok := got["contents"]; !ok {
		t.Fatal("contents missing")
	}
	generation := got["generationConfig"].(map[string]any)
	if generation["responseMimeType"] != "application/json" {
		t.Fatalf("unexpected response mime type: %v", generation["responseMimeType"])
	}
	if strings.Contains(string(body), "api_key") {
		t.Fatal("request body must not contain API key")
	}
}

func TestParseGeminiInspectionResponse(t *testing.T) {
	got, err := parseGeminiInspectionResponse([]byte(`{"candidates":[{"content":{"parts":[{"text":"{\"items\":[\"کنترل فشار روغن\"]}"}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "کنترل فشار روغن") {
		t.Fatalf("unexpected response text: %s", got)
	}
}

func TestAIQuotaCooldownBounds(t *testing.T) {
	if got := aiQuotaCooldown(config.Config{AIQuotaCooldown: "invalid"}); got != 10*60*1e9 {
		t.Fatalf("unexpected default cooldown: %v", got)
	}
	if got := aiQuotaCooldown(config.Config{AIQuotaCooldown: "30s"}); got != 10*60*1e9 {
		t.Fatalf("short cooldown should use safe default: %v", got)
	}
}

func TestNormalizeAIApplyItems(t *testing.T) {
	got, skipped := normalizeAIApplyItems([]string{
		"  کنترل بلبرینگ ۶۰۰۲ ",
		"كنترل بلبرينگ 6002",
		"",
		"بررسی موتور",
	})
	want := []string{"کنترل بلبرینگ ۶۰۰۲", "بررسی موتور"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected normalized items: got %#v want %#v", got, want)
	}
	if skipped != 2 {
		t.Fatalf("unexpected skipped count: got %d want 2", skipped)
	}
}
