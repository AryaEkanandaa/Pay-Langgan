package database

import "testing"

func TestValidScopeID(t *testing.T) {
	valid := []string{"3f2b8c1e-9a4d-4c3e-8b1a-0d2e4f6a8b9c", "demo_dropin_1a5105e14a", "biz-01"}
	for _, id := range valid {
		if !validScopeID(id) {
			t.Errorf("%q should be accepted", id)
		}
	}
	invalid := []string{"", "a b", "x' -c role=postgres", "id;drop", "a=b", "é"}
	for _, id := range invalid {
		if validScopeID(id) {
			t.Errorf("%q should be rejected", id)
		}
	}
}
