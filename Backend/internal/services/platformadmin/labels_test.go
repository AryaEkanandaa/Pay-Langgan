package platformadmin

import "testing"

func TestFailureLabel(t *testing.T) {
	if got := FailureLabel("duplicate_payment"); got != "Pembayaran ganda untuk tagihan yang sudah lunas" {
		t.Fatalf("duplicate_payment = %q", got)
	}
	if got := FailureLabel("INSUFFICIENT_BALANCE"); got != "INSUFFICIENT_BALANCE" {
		t.Fatalf("unknown code must be shown as is, got %q", got)
	}
	if failureLabelPtr(nil) != nil {
		t.Fatal("nil code must stay nil")
	}
	empty := ""
	if failureLabelPtr(&empty) != nil {
		t.Fatal("empty code must become nil")
	}
	code := "charge_outcome_uncertain"
	if got := failureLabelPtr(&code); got == nil || *got == code {
		t.Fatalf("charge_outcome_uncertain label = %v", got)
	}
}

// Every code platform billing writes must have a label: a raw code in the
// console is the bug this guards against.
func TestFailureLabelsCoverPlatformCodes(t *testing.T) {
	for _, code := range []string{
		"charge_outcome_uncertain", "settlement_requires_review", "unverified_response",
		"unknown_provider_status", "customer_action_required", "provider_declined",
		"provider_rejected", "operator_marked_failed", "creation_uncertain", "duplicate_payment",
	} {
		if FailureLabel(code) == code {
			t.Errorf("%s has no label", code)
		}
	}
}
