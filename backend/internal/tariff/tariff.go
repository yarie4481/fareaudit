package tariff

import "math"

// Default Addis Ababa demo tariff. Amounts are in santim (1 birr = 100 santim).
const (
	DefaultBaseSantim  int64 = 5000  // 50 birr
	DefaultPerKmSantim int64 = 2500  // 25 birr / km
	DefaultPerMinSantim int64 = 50   // 0.50 birr / min
)

// FareFromDistance calculates fare from distance (metres) and duration (seconds).
func FareFromDistance(distanceM, durationS int, base, perKm, perMin int64) int64 {
	if base == 0 {
		base = DefaultBaseSantim
	}
	if perKm == 0 {
		perKm = DefaultPerKmSantim
	}
	if perMin == 0 {
		perMin = DefaultPerMinSantim
	}
	km := float64(distanceM) / 1000.0
	mins := float64(durationS) / 60.0
	total := float64(base) + km*float64(perKm) + mins*float64(perMin)
	return int64(math.Round(total))
}

// Birr formats santim as a human-readable birr amount string helper for messages.
func Birr(santim int64) float64 {
	return float64(santim) / 100.0
}
