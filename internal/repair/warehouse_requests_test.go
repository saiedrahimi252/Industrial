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
				t.Fatalf("warehouseRequestStatus()=%q, want %q", got, tt.want)
			}
		})
	}
}

func TestWarehousePrintPagesFiveFormsPerPageAndByDate(t *testing.T) {
	requests := make([]warehouseRequestView, 14)
	for i := range requests {
		date := "1405/09/24"
		if i == 13 {
			date = "1405/09/23"
		}
		requests[i] = warehouseRequestView{ID: int64(i + 1), RequesterUserID: int64(i + 1), Requester: string(rune('A' + i)), Date: date}
	}
	pages := warehousePrintPages(requests, "1405/09/24")
	if len(pages) != 3 {
		t.Fatalf("got %d pages, want 3", len(pages))
	}
	wantCounts := []int{5, 5, 3}
	for i, page := range pages {
		if len(page.Requests) != wantCounts[i] {
			t.Errorf("page %d has %d forms, want %d", i+1, len(page.Requests), wantCounts[i])
		}
		if page.PageNumber != i+1 || page.TotalPages != 3 {
			t.Errorf("page metadata=%d/%d, want %d/3", page.PageNumber, page.TotalPages, i+1)
		}
		for _, request := range page.Requests {
			if request.Date != "1405/09/24" {
				t.Errorf("unexpected date %q on page", request.Date)
			}
		}
	}
	if got := warehousePrintPages(requests, "1405/09/23"); len(got) != 1 || len(got[0].Requests) != 1 {
		t.Fatalf("other day grouping incorrect: %#v", got)
	}
}

func TestWarehouseDailyGroupsCombineRequestersByDate(t *testing.T) {
	requests := []warehouseRequestView{{Date: "1405/09/24", Requester: "A"}, {Date: "1405/09/24", Requester: "B"}, {Date: "1405/09/23", Requester: "C"}}
	groups := warehouseDailyGroups(requests)
	if len(groups) != 2 || groups[0].Date != "1405/09/24" || groups[0].Count != 2 || groups[1].Date != "1405/09/23" || groups[1].Count != 1 {
		t.Fatalf("unexpected daily groups: %#v", groups)
	}
}
