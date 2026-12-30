package report

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"personal-finance/internal/model"
	"personal-finance/internal/transaction"
)

type CategoryBreakdown struct {
	Category model.Category
	Amount   int64
	Percent  float64
}

type MonthlyRow struct {
	MonthKey       string
	MonthLabel     string
	Income         int64
	Expense        int64
	NetCashflow    int64
	ExpenseTxCount int
	AvgPerTx       int64
}

type FinancialSummary struct {
	SelectedYear          string
	AvailableYears        []string
	TotalIncome           int64
	TotalExpense          int64
	NetBalance            int64
	ActiveAccountsBalance int64
	AvgExpensePerMonth    int64
	AvgIncomePerMonth     int64
	AvgNetPerMonth        int64
	AvgExpensePerTx       int64
	AvgMonthlyAvgPerTx    int64
	TotalExpenseTxCount   int
	AvgExpenseTxPerMonth  float64
	Months                []MonthlyRow
}

type MonthlyReport struct {
	CurrentExpense int64
	PrevExpense    int64
	CurrentIncome  int64
	PrevIncome     int64
	DiffPercent    int
	IsUp           bool
	HasPrev        bool
	ByCategory     []CategoryBreakdown
}

type Service struct {
	db  *sql.DB
	txs *transaction.Service
}

func NewService(db *sql.DB, txs *transaction.Service) *Service {
	return &Service{
		db:  db,
		txs: txs,
	}
}

func (s *Service) GetMonthlyReport(ctx context.Context) (*MonthlyReport, error) {
	now := time.Now()
	curStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	nextStart := curStart.AddDate(0, 1, 0)
	prevStart := curStart.AddDate(0, -1, 0)

	rep := &MonthlyReport{}

	err := s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0)
		FROM transactions
		WHERE type IN ('income', 'expense')
		  AND transaction_date >= ?
		  AND transaction_date < ?
	`, curStart.Format("2006-01-02"), nextStart.Format("2006-01-02")).Scan(&rep.CurrentIncome, &rep.CurrentExpense)
	if err != nil {
		return nil, fmt.Errorf("current month totals: %w", err)
	}

	err = s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0)
		FROM transactions
		WHERE type IN ('income', 'expense')
		  AND transaction_date >= ?
		  AND transaction_date < ?
	`, prevStart.Format("2006-01-02"), curStart.Format("2006-01-02")).Scan(&rep.PrevIncome, &rep.PrevExpense)
	if err != nil {
		return nil, fmt.Errorf("previous month totals: %w", err)
	}

	if rep.PrevExpense > 0 {
		rep.HasPrev = true
		diff := rep.CurrentExpense - rep.PrevExpense
		rep.IsUp = diff > 0
		rep.DiffPercent = int(math.Round(math.Abs(float64(diff)) / float64(rep.PrevExpense) * 100))
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT
			COALESCE(c.id, 0),
			COALESCE(c.name, 'Lainnya'),
			COALESCE(c.type, 'expense'),
			COALESCE(c.icon_key, 'bags'),
			COALESCE(c.is_archived, 0),
			COALESCE(SUM(t.amount), 0) AS total
		FROM transactions t
		LEFT JOIN categories c ON c.id = t.category_id
		WHERE t.type = 'expense'
		  AND t.transaction_date >= ?
		  AND t.transaction_date < ?
		GROUP BY c.id, c.name, c.type, c.icon_key, c.is_archived
		ORDER BY total DESC
	`, curStart.Format("2006-01-02"), nextStart.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("category breakdown: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var cat model.Category
		var archived int
		var amount int64
		if err := rows.Scan(&cat.ID, &cat.Name, &cat.Type, &cat.IconKey, &archived, &amount); err != nil {
			return nil, fmt.Errorf("scan category breakdown: %w", err)
		}
		cat.IsArchived = archived != 0

		var pct float64
		if rep.CurrentExpense > 0 {
			pct = float64(amount) / float64(rep.CurrentExpense) * 100
		}
		rep.ByCategory = append(rep.ByCategory, CategoryBreakdown{
			Category: cat,
			Amount:   amount,
			Percent:  pct,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate category breakdown: %w", err)
	}

	return rep, nil
}

var bulanSummaryID = [...]string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func formatMonthKeyID(ym string) string {
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return ym
	}
	return fmt.Sprintf("%s %d", bulanSummaryID[t.Month()], t.Year())
}

func (s *Service) GetFinancialSummary(ctx context.Context, year string) (*FinancialSummary, error) {
	year = strings.TrimSpace(year)
	summary := &FinancialSummary{
		SelectedYear: year,
		Months:       make([]MonthlyRow, 0),
	}

	// Daftar tahun yang tersedia untuk filter
	yRows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT substr(transaction_date, 1, 4) AS yr
		FROM transactions
		WHERE type IN ('income', 'expense')
		ORDER BY yr ASC
	`)
	if err == nil {
		for yRows.Next() {
			var yr string
			if err := yRows.Scan(&yr); err == nil && yr != "" {
				summary.AvailableYears = append(summary.AvailableYears, yr)
			}
		}
		_ = yRows.Close()
	}

	// Hitung total saldo seluruh rekening aktif saat ini
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(bal), 0)
		FROM (
			SELECT
				a.opening_balance + COALESCE(SUM(
					CASE
						WHEN t.type = 'income' AND t.account_id = a.id THEN t.amount
						WHEN t.type = 'expense' AND t.account_id = a.id THEN -t.amount
						WHEN t.type = 'transfer' AND t.destination_account_id = a.id THEN t.amount
						WHEN t.type = 'transfer' AND t.account_id = a.id THEN -t.amount
						ELSE 0
					END
				), 0) AS bal
			FROM accounts a
			LEFT JOIN transactions t
				ON t.account_id = a.id OR t.destination_account_id = a.id
			WHERE a.is_archived = 0
			GROUP BY a.id
		)
	`).Scan(&summary.ActiveAccountsBalance)
	if err != nil {
		return nil, fmt.Errorf("active accounts balance: %w", err)
	}

	// Rekap bulanan kronologis (tidak termasuk transfer)
	query := `
		SELECT
			substr(transaction_date, 1, 7) AS ym,
			COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0) AS income,
			COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0) AS expense,
			COALESCE(SUM(CASE WHEN type = 'expense' THEN 1 ELSE 0 END), 0) AS expense_tx_count
		FROM transactions
		WHERE type IN ('income', 'expense')
	`
	var args []any
	if year != "" && year != "all" {
		query += ` AND substr(transaction_date, 1, 4) = ?`
		args = append(args, year)
	}
	query += `
		GROUP BY ym
		ORDER BY ym ASC
	`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("monthly summary rows: %w", err)
	}
	defer rows.Close()

	var sumMonthlyAvgPerTx int64
	var monthsWithExpense int

	for rows.Next() {
		var r MonthlyRow
		if err := rows.Scan(&r.MonthKey, &r.Income, &r.Expense, &r.ExpenseTxCount); err != nil {
			return nil, fmt.Errorf("scan monthly summary row: %w", err)
		}
		r.MonthLabel = formatMonthKeyID(r.MonthKey)
		r.NetCashflow = r.Income - r.Expense
		if r.ExpenseTxCount > 0 {
			r.AvgPerTx = int64(math.Round(float64(r.Expense) / float64(r.ExpenseTxCount)))
			sumMonthlyAvgPerTx += r.AvgPerTx
			monthsWithExpense++
		}

		summary.TotalIncome += r.Income
		summary.TotalExpense += r.Expense
		summary.TotalExpenseTxCount += r.ExpenseTxCount
		summary.Months = append(summary.Months, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate monthly summary rows: %w", err)
	}

	summary.NetBalance = summary.TotalIncome - summary.TotalExpense

	if n := len(summary.Months); n > 0 {
		fn := float64(n)
		summary.AvgIncomePerMonth = int64(math.Round(float64(summary.TotalIncome) / fn))
		summary.AvgExpensePerMonth = int64(math.Round(float64(summary.TotalExpense) / fn))
		summary.AvgNetPerMonth = int64(math.Round(float64(summary.NetBalance) / fn))
		summary.AvgExpenseTxPerMonth = float64(summary.TotalExpenseTxCount) / fn
	}
	if summary.TotalExpenseTxCount > 0 {
		summary.AvgExpensePerTx = int64(math.Round(float64(summary.TotalExpense) / float64(summary.TotalExpenseTxCount)))
	}
	if monthsWithExpense > 0 {
		summary.AvgMonthlyAvgPerTx = int64(math.Round(float64(sumMonthlyAvgPerTx) / float64(monthsWithExpense)))
	}

	return summary, nil
}

func (s *Service) WriteCSV(ctx context.Context, w io.Writer) error {
	// UTF-8 BOM agar Excel di Windows membaca karakter dengan benar
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return fmt.Errorf("write utf-8 bom: %w", err)
	}

	txs, err := s.txs.List(ctx, transaction.Filter{})
	if err != nil {
		return fmt.Errorf("list transactions for csv: %w", err)
	}

	cw := csv.NewWriter(w)
	header := []string{"Tanggal", "Jenis", "Kategori", "Rekening", "Rekening Tujuan", "Nominal", "Catatan"}
	if err := cw.Write(header); err != nil {
		return fmt.Errorf("write csv header: %w", err)
	}

	for _, tx := range txs {
		catName := tx.CategoryName
		if tx.Type == model.TxTypeTransfer {
			catName = "Transfer"
		}
		row := []string{
			escapeCSVFormula(tx.TransactionDate),
			escapeCSVFormula(model.TxTypeLabel(tx.Type)),
			escapeCSVFormula(catName),
			escapeCSVFormula(tx.AccountName),
			escapeCSVFormula(tx.DestinationAccountName),
			strconv.FormatInt(tx.Amount, 10),
			escapeCSVFormula(tx.Description),
		}
		if err := cw.Write(row); err != nil {
			return fmt.Errorf("write csv row: %w", err)
		}
	}

	cw.Flush()
	if err := cw.Error(); err != nil {
		return fmt.Errorf("flush csv: %w", err)
	}
	return nil
}

// escapeCSVFormula mencegah Excel/Spreadsheet formula injection pada sel yang diawali =, +, -, @, tab, atau CR.
func escapeCSVFormula(val string) string {
	if val == "" {
		return ""
	}
	trimmed := strings.TrimLeft(val, " ")
	if trimmed != "" {
		switch trimmed[0] {
		case '=', '+', '-', '@', '\t', '\r':
			return "'" + val
		}
	}
	return val
}
