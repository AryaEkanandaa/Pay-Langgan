package utils

import (
	"fmt"
	"math"
)

// MaxRupiah is the largest amount an invoice can hold: invoices.amount is
// NUMERIC(12,2), so 9.999.999.999,99 at most; prices are whole rupiah.
const MaxRupiah = 9_999_999_999

// ErrPrice is returned for a price that is not a whole rupiah amount within
// MaxRupiah. Checkout only accepts whole rupiah, so cents are never stored.
var ErrPrice = fmt.Errorf("%w: harga harus rupiah bulat (tanpa sen), lebih dari 0 dan paling besar Rp9.999.999.999", ErrBadRequest)

// ErrDiscount is returned for a coupon discount outside the rules: a fixed
// discount is a whole rupiah amount within MaxRupiah, a percentage is above 0,
// at most 100 and has at most two decimals.
var ErrDiscount = fmt.Errorf("%w: diskon nominal harus rupiah bulat (paling besar Rp9.999.999.999); diskon persen lebih dari 0 sampai 100, paling banyak dua angka desimal", ErrBadRequest)

// WholeRupiah reports whether v is a whole rupiah amount from 1 to MaxRupiah.
func WholeRupiah(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 1 && v <= MaxRupiah && v == math.Trunc(v)
}

// ValidDiscount reports whether a coupon discount follows the rules of ErrDiscount.
func ValidDiscount(discountType string, value float64) bool {
	switch discountType {
	case "fixed":
		return WholeRupiah(value)
	case "percentage":
		hundredths := value * 100
		return !math.IsNaN(value) && value > 0 && value <= 100 && math.Abs(hundredths-math.Round(hundredths)) < 1e-6
	}
	return false
}
