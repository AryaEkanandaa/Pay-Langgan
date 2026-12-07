package platformadmin

// failureLabels explains the failure codes that platform billing stores on
// autopay charges (failure_code) and checkout sessions (last_error), in the
// interface language. The console shows these instead of the raw codes.
var failureLabels = map[string]string{
	// Autopay charges.
	"charge_outcome_uncertain":   "Hasil debit belum pasti, cek di dashboard Xendit",
	"settlement_requires_review": "Status pembayaran dari Xendit perlu dicek manual",
	"unverified_response":        "Jawaban Xendit tidak bisa diverifikasi",
	"unknown_provider_status":    "Status dari Xendit tidak dikenal",
	"customer_action_required":   "Bank meminta verifikasi tambahan dari pemegang kartu",
	"provider_declined":          "Debit ditolak atau kedaluwarsa di Xendit",
	"provider_rejected":          "Xendit menolak permintaan",
	"operator_marked_failed":     "Ditandai gagal oleh super admin",
	// Checkout sessions.
	"creation_uncertain":       "Pembuatan link checkout belum pasti",
	"duplicate_payment":        "Pembayaran ganda untuk tagihan yang sudah lunas",
	"cancelled_for_new_origin": "Dibatalkan untuk membuat link checkout baru",
}

// FailureLabel returns the readable reason for a platform billing failure
// code. Codes without a label (for example a new code from the provider) are
// returned as they are, so nothing is hidden.
func FailureLabel(code string) string {
	if label, ok := failureLabels[code]; ok {
		return label
	}
	return code
}

// failureLabelPtr is FailureLabel for a nullable column: nil stays nil.
func failureLabelPtr(code *string) *string {
	if code == nil || *code == "" {
		return nil
	}
	label := FailureLabel(*code)
	return &label
}
