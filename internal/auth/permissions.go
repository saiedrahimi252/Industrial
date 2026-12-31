package auth

import "sort"

var PermissionGroups = map[string]map[string]string{
	"پرسنلی": {"attendance.register": "ثبت ورود و خروج"},
	"تعمیرات": {
		"repair.dashboard": "ورود به بخش تعمیرات", "repair.tasks": "کارها", "repair.request_create": "ثبت درخواست خرابی", "repair.request_search": "جستجو و مشاهده درخواست‌ها", "repair.request_review": "بررسی و تکمیل درخواست‌ها", "repair.devices": "مدیریت دستگاه‌ها", "repair.contractors": "مدیریت مجری‌ها", "repair.materials": "مدیریت کالا و قطعات", "oil.manage": "مدیریت روغن و موجودی", "oil.consume": "ثبت مصرف روغن", "repair.daily_inspection": "بازدید روزانه", "repair.preventive": "بازدید پیشگیرانه / پیش‌بینانه", "repair.reports": "گزارش‌های تعمیرات", "repair.work_hours_report": "گزارش جزئیات کارکرد تعمیرات", "repair.maintenance": "پیشنهاد زمان‌بندی و نگهداری", "repair.key_equipment": "تجهیزات کلیدی و جایگزین", "repair.fm111": "فرم برنامه ماهانه بازدید (FM111)",
	},
	"انبار": {"warehouse.request_create": "ثبت درخواست کالا از انبار", "warehouse.storekeeper_review": "بررسی اولیه و اعلام موجودی توسط انباردار", "warehouse.manager_decision": "تأیید یا رد نهایی درخواست توسط مدیر انبار"},
	"تولید": {
		"production.dashboard": "داشبورد تولید", "production.entries": "ثبت تولید", "production.attendance": "حضور و غیاب تولید", "production.waste": "ضایعات و دوباره‌کاری", "production.stops": "توقفات تولید", "production.plans": "برنامه‌ریزی تولید", "production.control": "کنترل تولید", "production.performance_quality": "عملکرد و کیفیت", "production.oee": "اثربخشی کلی تجهیزات (OEE)", "production.planned_time": "گزارش زمان برنامه‌ریزی‌شده", "production.work_calendar": "تقویم کاری تولید", "production.master_data": "اطلاعات پایه تولید", "production.import": "ورود اطلاعات Excel", "production.records": "ویرایش و حذف سوابق تولید", "production.reports": "گزارش‌های تولید",
	},
}

var EndpointPermissions = map[string][]string{
	"index": {"repair.dashboard"}, "request_new": {"repair.request_create"}, "api_device_history": {"repair.request_create"},
	"request_edit": {"repair.request_review", "repair.request_search"}, "request_delete": {"repair.request_review"}, "requests_pending": {"repair.request_review"}, "request_complete": {"repair.request_review"},
	"requests_search": {"repair.request_search"}, "requests_export": {"repair.request_search"}, "request_detail": {"repair.request_search"}, "contractor_work": {"repair.request_search"}, "contractor_work_export": {"repair.request_search"}, "employee_work_hours": {"repair.work_hours_report"}, "employee_work_hours_export": {"repair.work_hours_report"},
	"consumables": {"repair.request_search"}, "consumables_export": {"repair.request_search"}, "report_hours": {"repair.reports"}, "report_hours_export": {"repair.reports"}, "report_mtbf": {"repair.reports"}, "report_mtbf_export": {"repair.reports"},
	"daily_inspection_new": {"repair.daily_inspection"}, "daily_inspection_list": {"repair.daily_inspection"}, "preventive_inspection_new": {"repair.preventive"}, "preventive_inspection_detail": {"repair.preventive"}, "preventive_inspection_edit": {"repair.preventive"}, "preventive_inspection_export": {"repair.preventive"}, "preventive_inspection_list": {"repair.preventive"},
	"maintenance_recommendations": {"repair.maintenance"}, "maintenance_recommendations_export": {"repair.maintenance"}, "organizational_kpi": {"repair.reports"}, "organizational_kpi_export": {"repair.reports"}, "key_equipment": {"repair.key_equipment"}, "key_equipment_export": {"repair.key_equipment"}, "devices": {"repair.devices"}, "device_delete": {"repair.devices"}, "machine_passports": {"repair.devices"}, "machine_passports_export": {"repair.devices"}, "contractors": {"repair.contractors"}, "goods": {"repair.materials"}, "goods_delete": {"repair.materials"}, "organizational_kpi_save_costs": {"repair.reports"},
	"production.dashboard": {"production.dashboard"}, "production.import_production_excel": {"production.import"}, "production.products": {"production.master_data"}, "production.stations": {"production.master_data"}, "production.machines": {"production.master_data"}, "production.employees": {"production.master_data"}, "production.shifts": {"production.master_data"}, "production.station_products": {"production.master_data"}, "production.plans": {"production.plans"}, "production.plan_detail": {"production.plans"}, "production.stop_types": {"production.stops"}, "production.production_stops": {"production.stops"}, "production.defect_types": {"production.waste"}, "production.production_waste_entries": {"production.waste"}, "production.production_entries": {"production.entries"}, "production.approve_plan": {"production.plans"}, "production.delete_plan_item": {"production.plans"}, "production.employee_break_types": {"production.attendance"}, "production.employee_breaks": {"production.attendance"}, "production.attendance": {"production.attendance"}, "production.production_control": {"production.control"}, "production.performance_quality_report": {"production.performance_quality"}, "production.oee_report": {"production.oee"}, "production.work_calendar": {"production.work_calendar"}, "production.planned_time_report": {"production.planned_time"}, "production.delete_all_records": {"production.records"}, "production.edit_record": {"production.records"}, "production.delete_record": {"production.records"},
}

func AllPermissions() []string {
	keys := make([]string, 0)
	for _, group := range PermissionGroups {
		for key := range group {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}
