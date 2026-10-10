package repair

import "testing"

func TestLegacySQLServerParams(t *testing.T) {
	tests := []struct {
		name string
		query string
		want string
	}{
		{
			name: "converts dynamic filters in order",
			query: "SELECT * FROM visits WHERE device LIKE ? AND visit_date >= ? AND visit_date <= ?",
			want: "SELECT * FROM visits WHERE device LIKE @p1 AND visit_date >= @p2 AND visit_date <= @p3",
		},
		{
			name: "leaves queries without placeholders unchanged",
			query: "SELECT TOP 10 id FROM visits ORDER BY id DESC",
			want: "SELECT TOP 10 id FROM visits ORDER BY id DESC",
		},
		{
			name: "converts repeated placeholders",
			query: "SELECT * FROM visits WHERE a = ? OR b = ?",
			want: "SELECT * FROM visits WHERE a = @p1 OR b = @p2",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := legacySQLServerParams(tt.query); got != tt.want {
				t.Fatalf("legacySQLServerParams() = %q, want %q", got, tt.want)
			}
		})
	}
}
