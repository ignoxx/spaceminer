package content

import "math"

// InsuranceCost converts the authored fractional insurance price into the
// smallest whole-credit premium. Authored values such as 0.20 mean 20% of the
// ship's purchase price.
func InsuranceCost(ship Ship) uint64 {
	if ship.CreditCost == 0 || ship.InsurancePricePercent <= 0 {
		return 0
	}
	return uint64(math.Ceil(float64(ship.CreditCost) * ship.InsurancePricePercent))
}
