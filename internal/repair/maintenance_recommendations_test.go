package repair

import "testing"

func TestIsDeviceInspectionEnabled(t *testing.T) {
	tests := []struct {
		name       string
		preventive bool
		predictive bool
		want       bool
	}{
		{name: "both disabled", want: false},
		{name: "preventive enabled", preventive: true, want: true},
		{name: "predictive enabled", predictive: true, want: true},
		{name: "both enabled", preventive: true, predictive: true, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isDeviceInspectionEnabled(tt.preventive, tt.predictive); got != tt.want {
				t.Fatalf("isDeviceInspectionEnabled(%v, %v) = %v, want %v", tt.preventive, tt.predictive, got, tt.want)
			}
		})
	}
}
