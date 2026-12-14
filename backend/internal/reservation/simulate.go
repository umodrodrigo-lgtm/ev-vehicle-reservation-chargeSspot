package reservation

import "math"

// The charging simulation uses the same model as EstimateCharge, run forward in time:
// AC adds power × 90% to the battery; DC adds power × 92%, halved above 80%.

// batteryRateKW is how fast energy goes into the battery at soc.
func batteryRateKW(powerKW float64, currentType string, soc float64) float64 {
	if currentType == "DC" {
		if soc >= dcTaperSoC {
			return powerKW * dcEfficiency * dcTaperFactor
		}
		return powerKW * dcEfficiency
	}
	return powerKW * acEfficiency
}

// Progress returns the state of charge (percent) and the energy added (kWh) after charging
// for `minutes`, starting at startSoC and stopping at targetSoC.
func Progress(usableKWh, powerKW float64, currentType string, startSoC, targetSoC, minutes float64) (soc, kwh float64) {
	if usableKWh <= 0 || powerKW <= 0 || minutes <= 0 || targetSoC <= startSoC {
		return startSoC, 0
	}
	hours := minutes / 60
	soc = startSoC
	if currentType == "DC" && soc < dcTaperSoC {
		fast := batteryRateKW(powerKW, "DC", soc)
		toTaper := usableKWh * (dcTaperSoC - soc) / 100 / fast // hours to reach 80%
		if hours <= toTaper {
			soc += fast * hours / usableKWh * 100
			hours = 0
		} else {
			soc = dcTaperSoC
			hours -= toTaper
		}
	}
	soc += batteryRateKW(powerKW, currentType, soc) * hours / usableKWh * 100
	soc = math.Min(soc, targetSoC)
	return soc, usableKWh * (soc - startSoC) / 100
}

// MinutesToTarget is the charging time left from soc to targetSoC.
func MinutesToTarget(usableKWh, powerKW float64, currentType string, soc, targetSoC float64) float64 {
	if targetSoC <= soc || usableKWh <= 0 || powerKW <= 0 {
		return 0
	}
	var hours float64
	if currentType == "DC" {
		fast := usableKWh * math.Max(0, math.Min(targetSoC, dcTaperSoC)-soc) / 100
		slow := usableKWh*(targetSoC-soc)/100 - fast
		hours = fast/(powerKW*dcEfficiency) + slow/(powerKW*dcEfficiency*dcTaperFactor)
	} else {
		hours = usableKWh * (targetSoC - soc) / 100 / (powerKW * acEfficiency)
	}
	return hours * 60
}
