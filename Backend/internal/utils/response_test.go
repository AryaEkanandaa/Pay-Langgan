package utils

import (
	"fmt"
	"testing"
)

func TestPublicMessage(t *testing.T) {
	cases := map[string]string{
		"bad request": "Data tidak valid.",
		fmt.Errorf("%w: nama wajib diisi", ErrBadRequest).Error(): "Nama wajib diisi",
		"forbidden: penjual ini belum bisa menerima pesanan":      "Penjual ini belum bisa menerima pesanan",
		"data already exists: bad request: x":                     "X",
		"Invoice tidak ditemukan.":                                "Invoice tidak ditemukan.",
		"":                                                        "Terjadi kesalahan. Coba lagi.",
	}
	for in, want := range cases {
		if got := PublicMessage(in); got != want {
			t.Errorf("PublicMessage(%q) = %q, want %q", in, got, want)
		}
	}
}
