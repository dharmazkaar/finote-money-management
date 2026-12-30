package dashboard

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"personal-finance/internal/account"
	"personal-finance/internal/model"
	"personal-finance/internal/transaction"
)

type ChartBar struct {
	Label         string
	Income        int64
	Expense       int64
	IncomeHeight  float64
	ExpenseHeight float64
}

type Summary struct {
	Greeting     string
	FullDate     string
	DisplayName  string
	Initials     string
	TotalBalance int64
	MonthIncome  int64
	MonthExpense int64
	MonthNet     int64
	Period       string
	Chart        []ChartBar
	Accounts     []model.Account
	RecentTxs    []model.Transaction
}

type Service struct {
	db       *sql.DB
	accounts *account.Service
	txs      *transaction.Service
}

func NewService(db *sql.DB, accounts *account.Service, txs *transaction.Service) *Service {
	return &Service{
		db:       db,
		accounts: accounts,
		txs:      txs,
	}
}

func (s *Service) GetSummary(ctx context.Context, period string) (*Summary, error) {
	if period != "month" {
		period = "week"
	}

	now := time.Now()
	displayName := s.getDisplayName(ctx)

	totalBalance, err := s.accounts.TotalActiveBalance(ctx)
	if err != nil {
		return nil, fmt.Errorf("total active balance: %w", err)
	}

	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	nextMonth := monthStart.AddDate(0, 1, 0)

	var monthIncome, monthExpense int64
	err = s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0)
		FROM transactions
		WHERE type IN ('income', 'expense')
		  AND transaction_date >= ?
		  AND transaction_date < ?
	`, monthStart.Format("2006-01-02"), nextMonth.Format("2006-01-02")).Scan(&monthIncome, &monthExpense)
	if err != nil {
		return nil, fmt.Errorf("month totals: %w", err)
	}

	chart, err := s.GetChart(ctx, period)
	if err != nil {
		return nil, fmt.Errorf("chart: %w", err)
	}

	accounts, err := s.accounts.List(ctx, false)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}

	recentTxs, err := s.txs.List(ctx, transaction.Filter{Limit: 5})
	if err != nil {
		return nil, fmt.Errorf("recent transactions: %w", err)
	}

	return &Summary{
		Greeting:     model.GreetingID(now),
		FullDate:     model.FormatFullDateID(now),
		DisplayName:  displayName,
		Initials:     computeInitials(displayName),
		TotalBalance: totalBalance,
		MonthIncome:  monthIncome,
		MonthExpense: monthExpense,
		MonthNet:     monthIncome - monthExpense,
		Period:       period,
		Chart:        chart,
		Accounts:     accounts,
		RecentTxs:    recentTxs,
	}, nil
}

var shortDayID = [...]string{"Min", "Sen", "Sel", "Rab", "Kam", "Jum", "Sab"}

func (s *Service) GetChart(ctx context.Context, period string) ([]ChartBar, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var bars []ChartBar
	if period == "month" {
		// 4 minggu terakhir (masing-masing 7 hari), tidak termasuk transfer
		bars = make([]ChartBar, 4)
		for i := 0; i < 4; i++ {
			weeksAgo := 3 - i
			endDate := today.AddDate(0, 0, -weeksAgo*7)
			startDate := endDate.AddDate(0, 0, -6)

			var inc, exp int64
			err := s.db.QueryRowContext(ctx, `
				SELECT
					COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
					COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0)
				FROM transactions
				WHERE type IN ('income', 'expense')
				  AND transaction_date >= ?
				  AND transaction_date <= ?
			`, startDate.Format("2006-01-02"), endDate.Format("2006-01-02")).Scan(&inc, &exp)
			if err != nil {
				return nil, fmt.Errorf("query week %d: %w", i+1, err)
			}

			bars[i] = ChartBar{
				Label:   fmt.Sprintf("Mgg %d", i+1),
				Income:  inc,
				Expense: exp,
			}
		}
	} else {
		// 7 hari terakhir (hari ini di paling kanan), tidak termasuk transfer
		startDate := today.AddDate(0, 0, -6)
		rows, err := s.db.QueryContext(ctx, `
			SELECT
				transaction_date,
				COALESCE(SUM(CASE WHEN type = 'income' THEN amount ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN type = 'expense' THEN amount ELSE 0 END), 0)
			FROM transactions
			WHERE type IN ('income', 'expense')
			  AND transaction_date >= ?
			  AND transaction_date <= ?
			GROUP BY transaction_date
		`, startDate.Format("2006-01-02"), today.Format("2006-01-02"))
		if err != nil {
			return nil, fmt.Errorf("query 7-day chart: %w", err)
		}
		defer rows.Close()

		type dayTotals struct {
			income  int64
			expense int64
		}
		byDate := make(map[string]dayTotals, 7)
		for rows.Next() {
			var dt string
			var inc, exp int64
			if err := rows.Scan(&dt, &inc, &exp); err != nil {
				return nil, fmt.Errorf("scan 7-day chart: %w", err)
			}
			byDate[dt] = dayTotals{income: inc, expense: exp}
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate 7-day chart: %w", err)
		}

		bars = make([]ChartBar, 7)
		for i := 0; i < 7; i++ {
			d := startDate.AddDate(0, 0, i)
			key := d.Format("2006-01-02")
			tot := byDate[key]
			bars[i] = ChartBar{
				Label:   shortDayID[d.Weekday()],
				Income:  tot.income,
				Expense: tot.expense,
			}
		}
	}

	var maxVal int64
	for _, b := range bars {
		if b.Income > maxVal {
			maxVal = b.Income
		}
		if b.Expense > maxVal {
			maxVal = b.Expense
		}
	}

	if maxVal > 0 {
		for i := range bars {
			if bars[i].Income > 0 {
				h := float64(bars[i].Income) / float64(maxVal) * 100
				if h < 4 {
					h = 4
				}
				bars[i].IncomeHeight = h
			}
			if bars[i].Expense > 0 {
				h := float64(bars[i].Expense) / float64(maxVal) * 100
				if h < 4 {
					h = 4
				}
				bars[i].ExpenseHeight = h
			}
		}
	}

	return bars, nil
}

func (s *Service) getDisplayName(ctx context.Context) string {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'display_name'`).Scan(&name)
	if err != nil || strings.TrimSpace(name) == "" {
		return "Pengguna"
	}
	return strings.TrimSpace(name)
}

func computeInitials(name string) string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "DK"
	}
	if len(parts) == 1 {
		r := []rune(parts[0])
		if len(r) >= 2 {
			return strings.ToUpper(string(r[:2]))
		}
		return strings.ToUpper(string(r))
	}
	r1 := []rune(parts[0])
	r2 := []rune(parts[len(parts)-1])
	return strings.ToUpper(string(r1[0]) + string(r2[0]))
}
