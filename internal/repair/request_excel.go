package repair

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

func (h RequestHandler) Export(w http.ResponseWriter, r *http.Request) {
	d, s, e := h.db(r)
	if e != nil {
		http.Error(w, "company database unavailable", http.StatusInternalServerError)
		return
	}
	// NOTE: db comes from pool — do not Close here
	if !allowed(s, "repair.request_search") {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	args := r.URL.Query()
	query := "SELECT shomare_darkhast,tarikhdarkhast,codedastgah,namdastgah,darkhastkonande,sharhenaghs,tarikhstart,tarikhend,status,device_operational_status FROM data WHERE 1=1"
	params := []any{}
	p := 0
	next := func() string {
		p++
		return fmt.Sprintf("@p%d", p)
	}

	if v := strings.TrimSpace(args.Get("q")); v != "" {
		like := "%" + v + "%"
		query += fmt.Sprintf(" AND (CAST(shomare_darkhast AS NVARCHAR(50)) LIKE %s OR codedastgah LIKE %s OR namdastgah LIKE %s OR sharhenaghs LIKE %s)", next(), next(), next(), next())
		params = append(params, like, like, like, like)
	}
	if v := strings.TrimSpace(args.Get("from")); v != "" {
		query += " AND tarikhdarkhast >= " + next()
		params = append(params, v)
	}
	if v := strings.TrimSpace(args.Get("to")); v != "" {
		query += " AND tarikhdarkhast <= " + next()
		params = append(params, v)
	}
	if v := strings.TrimSpace(args.Get("device_code")); v != "" {
		query += " AND codedastgah LIKE " + next()
		params = append(params, "%"+v+"%")
	} else if v := strings.TrimSpace(args.Get("device")); v != "" {
		query += " AND codedastgah LIKE " + next()
		params = append(params, "%"+v+"%")
	}
	if v := strings.TrimSpace(args.Get("device_name")); v != "" {
		query += " AND namdastgah LIKE " + next()
		params = append(params, "%"+v+"%")
	}
	if v := strings.TrimSpace(args.Get("requester")); v != "" {
		query += " AND darkhastkonande LIKE " + next()
		params = append(params, "%"+v+"%")
	}
	if v := strings.TrimSpace(args.Get("status")); v == "pending" || v == "in_progress" || v == "completed" {
		query += " AND status = " + next()
		params = append(params, v)
	}
	if v := strings.TrimSpace(args.Get("operational_status")); v != "" && validStatus(v) {
		query += " AND device_operational_status = " + next()
		params = append(params, v)
	}
	query += " ORDER BY shomare_darkhast DESC"

	rows, e := d.QueryContext(r.Context(), query, params...)
	if e != nil {
		http.Error(w, "request export query failed", http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var data [][]string
	for rows.Next() {
		var number, date, code, name, requester, desc, start, end, status, operational string
		if e := rows.Scan(&number, &date, &code, &name, &requester, &desc, &start, &end, &status, &operational); e != nil {
			continue
		}
		data = append(data, []string{number, date, code, name, requester, desc, start, end, status, operational})
	}
	if e := rows.Err(); e != nil {
		http.Error(w, "request export failed", http.StatusInternalServerError)
		return
	}

	headers := []string{"شماره", "تاریخ درخواست", "کد دستگاه", "نام دستگاه", "درخواست کننده", "شرح نقص", "تاریخ شروع", "تاریخ اتمام", "وضعیت", "وضعیت دستگاه"}
	xlsx, e := buildPassportXLSX(headers, data)
	if e != nil {
		http.Error(w, "excel generation failed", http.StatusInternalServerError)
		return
	}

	filename := "جستجوی_درخواست_ها.xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=requests.xlsx; filename*=UTF-8''%s", urlEscape(filename)))
	w.Header().Set("Content-Length", strconv.Itoa(len(xlsx)))
	_, _ = w.Write(xlsx)
}

func urlEscape(s string) string {
	var b strings.Builder
	const hex = "0123456789ABCDEF"
	for _, c := range []byte(s) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || strings.ContainsRune("-_.~", rune(c)) {
			b.WriteByte(c)
		} else {
			b.WriteString("%")
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		}
	}
	return b.String()
}
