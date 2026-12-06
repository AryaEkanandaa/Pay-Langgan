package utils

import (
	"math"
	"testing"
)

func TestWholeRupiah(t *testing.T) {
	for _, v := range []float64{1, 5000, 150000, MaxRupiah} {
		if !WholeRupiah(v) {
			t.Errorf("%v rejected", v)
		}
	}
	for _, v := range []float64{0, -1, 0.5, 1000.5, 99999.99, MaxRupiah + 1, math.NaN(), math.Inf(1)} {
		if WholeRupiah(v) {
			t.Errorf("%v accepted", v)
		}
	}
}

func TestValidDiscount(t *testing.T) {
	ok := []struct {
		kind  string
		value float64
	}{{"percentage", 100}, {"percentage", 12.5}, {"percentage", 0.01}, {"percentage", 33.33}, {"fixed", 10000}, {"fixed", MaxRupiah}}
	for _, c := range ok {
		if !ValidDiscount(c.kind, c.value) {
			t.Errorf("%s %v rejected", c.kind, c.value)
		}
	}
	bad := []struct {
		kind  string
		value float64
	}{{"percentage", 0}, {"percentage", 100.01}, {"percentage", 150}, {"percentage", 12.345}, {"percentage", -5}, {"fixed", 0}, {"fixed", 1000.5}, {"fixed", MaxRupiah + 1}, {"other", 10}}
	for _, c := range bad {
		if ValidDiscount(c.kind, c.value) {
			t.Errorf("%s %v accepted", c.kind, c.value)
		}
	}
}
