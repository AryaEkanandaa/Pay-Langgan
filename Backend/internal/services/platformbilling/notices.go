package platformbilling

import (
	"encoding/json"
	"fmt"
	"time"
)

// Notice is the content of one PayLanggan email to a business admin. It is
// written when the email is queued and rendered by the "platform-notice"
// template.
type Notice struct {
	Subject     string   `json:"subject"`
	Heading     string   `json:"heading"`
	Paragraphs  []string `json:"paragraphs"`
	Items       []string `json:"items,omitempty"`
	ActionLabel string   `json:"actionLabel"`
	// ActionPath is a path of the dashboard, joined to APP_PUBLIC_URL when
	// the email is sent.
	ActionPath string `json:"actionPath"`
}

// JSON is the notice as stored in platform_email_deliveries.props.
func (n Notice) JSON() string {
	raw, _ := json.Marshal(n)
	return string(raw)
}

const payPath = "/dashboard/bayar-paylanggan"

// inactiveChanges is what an inactive account can no longer do.
var inactiveChanges = []string{
	"Dashboard hanya bisa dilihat: data tidak bisa ditambah, diubah, atau dihapus.",
	"Invoice perpanjangan untuk pelanggan tidak diterbitkan dan langganan baru tidak bisa dibuat.",
	"Checkout di situs Anda dan API pesanan menolak pesanan baru.",
	"Invoice yang sudah terbit tetap bisa dibayar pelanggan, dan data tetap bisa diekspor.",
}

var monthNames = [...]string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus",
	"September", "Oktober", "November", "Desember"}

// jakarta is the time zone of dates in PayLanggan emails.
var jakarta = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*3600)
}()

// FormatDate writes a date the Indonesian way, for example "8 Desember 2026".
func FormatDate(t time.Time) string {
	t = t.In(jakarta)
	return fmt.Sprintf("%d %s %d", t.Day(), monthNames[t.Month()-1], t.Year())
}

func trialEndingNotice(ends time.Time, amount int64) Notice {
	return Notice{
		Subject: "Masa coba PayLanggan berakhir " + FormatDate(ends),
		Heading: "Masa coba Anda segera berakhir",
		Paragraphs: []string{
			fmt.Sprintf("Masa coba PayLanggan Anda berakhir pada %s. Setelah itu langganan PayLanggan %s per bulan perlu dibayar.", FormatDate(ends), Rupiah(amount)),
			fmt.Sprintf("Jika belum dibayar, akun tetap bisa dipakai penuh selama %d hari masa tenggang, lalu menjadi tidak aktif.", GraceDays),
		},
		ActionLabel: "Bayar sekarang", ActionPath: payPath,
	}
}

func dueSoonNotice(paidThrough time.Time, amount int64) Notice {
	return Notice{
		Subject: "Langganan PayLanggan berakhir " + FormatDate(paidThrough),
		Heading: "Periode langganan Anda segera berakhir",
		Paragraphs: []string{
			fmt.Sprintf("Periode langganan PayLanggan Anda berakhir pada %s dan tidak diperpanjang otomatis. Tagihan berikutnya %s.", FormatDate(paidThrough), Rupiah(amount)),
			"Bayar sebelum tanggal itu supaya akun tetap aktif tanpa jeda.",
		},
		ActionLabel: "Bayar sekarang", ActionPath: payPath,
	}
}

func invoiceDueNotice(amount int64, graceEnds time.Time) Notice {
	return Notice{
		Subject: "Tagihan PayLanggan " + Rupiah(amount) + " menunggu pembayaran",
		Heading: "Tagihan PayLanggan menunggu pembayaran",
		Paragraphs: []string{
			fmt.Sprintf("Tagihan langganan PayLanggan sebesar %s belum dibayar.", Rupiah(amount)),
			fmt.Sprintf("Akun tetap bisa dipakai penuh sampai %s. Jika belum dibayar sampai saat itu, akun menjadi tidak aktif.", FormatDate(graceEnds)),
		},
		ActionLabel: "Bayar tagihan", ActionPath: payPath,
	}
}

func graceNotice(kind string, graceEnds time.Time) Notice {
	when := "3 hari lagi"
	if kind == "inactive_tomorrow" {
		when = "besok"
	}
	return Notice{
		Subject: "Akun PayLanggan menjadi tidak aktif " + when,
		Heading: "Akun Anda menjadi tidak aktif " + when,
		Paragraphs: []string{
			fmt.Sprintf("Tagihan PayLanggan belum dibayar. Pada %s akun Anda menjadi tidak aktif, dan saat itu:", FormatDate(graceEnds)),
		},
		Items:       inactiveChanges,
		ActionLabel: "Bayar sekarang", ActionPath: payPath,
	}
}

func inactiveNotice() Notice {
	return Notice{
		Subject: "Akun PayLanggan tidak aktif",
		Heading: "Akun PayLanggan Anda tidak aktif",
		Paragraphs: []string{
			"Masa tenggang sudah habis tanpa pembayaran, jadi akun Anda sekarang tidak aktif dan tagihan yang menunggak dibatalkan.",
			"Selama tidak aktif:",
		},
		Items:       inactiveChanges,
		ActionLabel: "Bayar untuk mengaktifkan lagi", ActionPath: payPath,
	}
}

// PriceChange is the email sent to every business when the Super Admin
// schedules a new price.
func PriceChange(planName string, oldPrice, newPrice int64, effective time.Time) Notice {
	return Notice{
		Subject: "Harga " + planName + " berubah mulai " + FormatDate(effective),
		Heading: "Harga PayLanggan berubah",
		Paragraphs: []string{
			fmt.Sprintf("Mulai %s, harga %s berubah dari %s menjadi %s per bulan. Tagihan dengan periode sebelum tanggal itu tetap memakai harga lama.", FormatDate(effective), planName, Rupiah(oldPrice), Rupiah(newPrice)),
			"Jika Anda memakai debit otomatis, buka halaman Tagihan PayLanggan dan setujui harga baru. Tanpa persetujuan itu, tagihan dengan harga baru tidak didebit otomatis dan harus dibayar manual.",
		},
		ActionLabel: "Buka tagihan PayLanggan", ActionPath: payPath,
	}
}
