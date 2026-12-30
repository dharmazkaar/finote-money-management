package model

import (
	"fmt"
	"strings"
	"time"
)

// FormatRupiah memformat integer rupiah ke format Indonesia, misal: Rp4.500.000 atau -Rp250.000
func FormatRupiah(amount int64) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	s := fmt.Sprintf("%d", amount)
	var b strings.Builder
	n := len(s)
	for i, ch := range s {
		if i > 0 && (n-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(ch)
	}
	if neg {
		return "-Rp" + b.String()
	}
	return "Rp" + b.String()
}

// FormatRupiahParts memisahkan prefix, bagian utama, dan 3 digit terakhir (untuk tampilan hero saldo seperti prototipe)
func FormatRupiahParts(amount int64) (sign, mainPart, tailPart string) {
	if amount < 0 {
		sign = "-"
		amount = -amount
	}
	s := FormatRupiah(amount)
	s = strings.TrimPrefix(s, "Rp")
	if idx := strings.LastIndex(s, "."); idx != -1 && len(s)-idx == 4 {
		return sign, s[:idx], s[idx:]
	}
	return sign, s, ""
}

// FormatShortRupiah memformat nominal ringkas untuk chip & label grafik (misal: 50rb, 1,2jt)
func FormatShortRupiah(amount int64) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	prefix := ""
	if neg {
		prefix = "-"
	}
	switch {
	case amount >= 1_000_000_000:
		return fmt.Sprintf("%s%.1fM", prefix, float64(amount)/1_000_000_000)
	case amount >= 1_000_000:
		v := float64(amount) / 1_000_000
		if amount%1_000_000 == 0 {
			return fmt.Sprintf("%s%djt", prefix, amount/1_000_000)
		}
		return strings.ReplaceAll(fmt.Sprintf("%s%.1fjt", prefix, v), ".", ",")
	case amount >= 1_000:
		return fmt.Sprintf("%s%drb", prefix, amount/1_000)
	default:
		return fmt.Sprintf("%s%d", prefix, amount)
	}
}

func AccountTypeLabel(t string) string {
	switch t {
	case AccountTypeCash:
		return "Tunai"
	case AccountTypeBank:
		return "Bank"
	case AccountTypeEwallet:
		return "E-wallet"
	default:
		return "Lainnya"
	}
}

func AccountTypeIcon(t string) string {
	switch t {
	case AccountTypeCash:
		return "purse"
	case AccountTypeBank:
		return "bank"
	case AccountTypeEwallet:
		return "phone"
	default:
		return "card"
	}
}

func TxTypeLabel(t string) string {
	switch t {
	case TxTypeIncome:
		return "Pemasukan"
	case TxTypeExpense:
		return "Pengeluaran"
	case TxTypeTransfer:
		return "Transfer"
	default:
		return t
	}
}

func GreetingID(t time.Time) string {
	h := t.Hour()
	switch {
	case h < 11:
		return "Selamat pagi"
	case h < 15:
		return "Selamat siang"
	case h < 18:
		return "Selamat sore"
	default:
		return "Selamat malam"
	}
}

var hariID = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"}
var bulanID = [...]string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func FormatFullDateID(t time.Time) string {
	return fmt.Sprintf("%s, %d %s %d", hariID[t.Weekday()], t.Day(), bulanID[t.Month()], t.Year())
}

func FormatDayGroupID(dateStr string, now time.Time) string {
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	if dateStr == today {
		return "Hari ini"
	}
	if dateStr == yesterday {
		return "Kemarin"
	}
	parsed, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return dateStr
	}
	return fmt.Sprintf("%d %s %d", parsed.Day(), bulanID[parsed.Month()], parsed.Year())
}
