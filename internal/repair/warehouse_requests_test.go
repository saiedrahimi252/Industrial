package repair

import "testing"

func TestWarehouseRequestStatus(t *testing.T) {
	tests := []struct {
		name                            string
		pending, available, unavailable int
		issued, requested               float64
		want                            string
	}{
		{name: "new request", pending: 2, want: "pending"},
		{name: "some lines reviewed", pending: 1, available: 1, issued: 1, requested: 2, want: "partially_reviewed"},
		{name: "all unavailable", unavailable: 2, want: "unavailable"},
		{name: "all quantities issued", available: 2, issued: 5, requested: 5, want: "fulfilled"},
		{name: "partial issue", available: 1, issued: 2, requested: 5, want: "partially_fulfilled"},
		{name: "available but none issued", available: 1, issued: 0, requested: 2, want: "partially_fulfilled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := warehouseRequestStatus(tt.pending, tt.available, tt.unavailable, tt.issued, tt.requested)
			if got != tt.want {
				t.Fatalf("warehouseRequestStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}
