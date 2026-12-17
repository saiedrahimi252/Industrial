package repair

import (
	"strings"
	"testing"
)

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

func TestWarehouseRequestListWhereDefaultsToToday(t *testing.T) {
	where, args := warehouseRequestListWhere("1405/09/26", "", true, 7)
	if where != "r.request_date=@p1" {
		t.Fatalf("where=%q, want today's date filter", where)
	}
	if len(args) != 1 || args[0] != "1405/09/26" {
		t.Fatalf("args=%#v, want today's date", args)
	}
}

func TestWarehouseRequestListWhereSearchesHistoryAndKeepsRequesterScope(t *testing.T) {
	where, args := warehouseRequestListWhere("1405/09/26", "پمپ", false, 42)
	want := "r.requester_user_id=@p1 AND (r.requester_name LIKE @p2 OR r.request_date LIKE @p2 OR CAST(r.id AS NVARCHAR(30)) LIKE @p2 OR i.item_code LIKE @p2 OR i.item_name LIKE @p2 OR i.device_code LIKE @p2 OR i.device_name LIKE @p2)"
	if where != want {
		t.Fatalf("where=%q, want %q", where, want)
	}
	if len(args) != 2 || args[0] != int64(42) || args[1] != "%پمپ%" {
		t.Fatalf("args=%#v, want requester scope and search term", args)
	}
}

func TestWarehouseRequestListWhereSearchesByDateWithoutRequesterLeak(t *testing.T) {
	where, args := warehouseRequestListWhere("1405/09/26", "1405/09/20", true, 7)
	if !strings.Contains(where, "r.request_date LIKE @p1") {
		t.Fatalf("where=%q, expected historical date search", where)
	}
	if len(args) != 1 || args[0] != "%1405/09/20%" {
		t.Fatalf("args=%#v, want date search term", args)
	}
}

func TestConsumablesRowsQueryIncludesOnlyIssuedActiveWarehouseItems(t *testing.T) {
	query := strings.ToLower(consumablesRowsQuery)
	for _, required := range []string{
		"union all",
		"warehouse_request_items",
		"warehouse_requests",
		"i.deleted_at is null",
		"i.availability_status = n'available'",
		"coalesce(i.issued_qty, 0) > 0",
		"i.issued_qty",
		"r.request_date",
		"i.device_code",
		"i.device_name",
	} {
		if !strings.Contains(query, required) {
			t.Errorf("consumablesRowsQuery missing required clause %q", required)
		}
	}
	if strings.Contains(query, "insert into") {
		t.Fatal("warehouse consumption history must be read directly, not copied into a second table")
	}
}

func TestCompactQuantity(t *testing.T) {
	tests := map[string]string{
		"1.000":   "1",
		"1.500":   "1.5",
		"1.250":   "1.25",
		"0.000":   "0",
		"100":     "100",
		"100.000": "100",
		"2.375":   "2.375",
	}
	for input, want := range tests {
		if got := compactQuantity(input); got != want {
			t.Errorf("compactQuantity(%q)=%q, want %q", input, got, want)
		}
	}
}

func TestNextGoodsCodeFromUsed(t *testing.T) {
	tests := []struct {
		name string
		used []int64
		want string
	}{
		{name: "empty inventory starts at 1001", used: nil, want: "1001"},
		{name: "continues through consecutive codes", used: []int64{1001, 1002, 1003}, want: "1004"},
		{name: "fills first gap instead of following maximum", used: []int64{1001, 1002, 2042, 1000000}, want: "1003"},
		{name: "finds a later missing code", used: []int64{1001, 1002, 1003, 2042}, want: "1004"},
		{name: "ignores values below start", used: []int64{1, 999, 1000, 1002}, want: "1001"},
		{name: "sorts unordered codes", used: []int64{1003, 1001, 1002, 2042}, want: "1004"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nextGoodsCodeFromUsed(tt.used); got != tt.want {
				t.Errorf("nextGoodsCodeFromUsed(%v)=%q, want %q", tt.used, got, tt.want)
			}
		})
	}
}
