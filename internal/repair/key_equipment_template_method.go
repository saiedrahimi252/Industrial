package repair

func (r keyEquipmentRow) Value(key string) string {
	switch key {
	case "machine_count":
		return r.MachineCount
	case "bottleneck":
		return r.Bottleneck
	case "product_count":
		return r.ProductCount
	case "mtbf":
		return r.MTBF
	case "external_parts":
		return r.ExternalParts
	case "downtime_hours":
		return r.DowntimeHours
	case "machine_age":
		return r.MachineAge
	case "spare_parts":
		return r.SpareParts
	case "repeated_stops":
		return r.RepeatedStops
	case "customer_impact":
		return r.CustomerImpact
	case "quality_impact":
		return r.QualityImpact
	default:
		return ""
	}
}
