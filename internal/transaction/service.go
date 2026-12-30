package transaction

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"personal-finance/internal/model"
)

var (
	ErrNotFound              = errors.New("transaction not found")
	ErrInvalidType           = errors.New("transaction type must be income, expense, or transfer")
	ErrInvalidAmount         = errors.New("amount must be greater than zero")
	ErrInvalidDate           = errors.New("transaction date must be in YYYY-MM-DD format")
	ErrInvalidAccount        = errors.New("account not found or archived")
	ErrSameAccount           = errors.New("source and destination accounts must be different")
	ErrMissingDestination    = errors.New("destination account is required for transfer")
	ErrUnexpectedDestination = errors.New("destination account must be empty for income or expense")
	ErrMissingCategory       = errors.New("category is required for income or expense")
	ErrUnexpectedCategory    = errors.New("category must be empty for transfer")
	ErrInvalidCategory       = errors.New("category not found, archived, or mismatched type")
)

type Filter struct {
	Query     string
	Period    string // "all", "0" (this month), "1" (last month), "7" (last 7 days), or "YYYY-MM"
	Type      string // "", "all", "income", "expense", "transfer"
	AccountID int64
	Limit     int
}

type Input struct {
	Type                 string
	CategoryID           *int64
	AccountID            int64
	DestinationAccountID *int64
	Amount               int64
	TransactionDate      string
	Description          string
}

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

const txSelectBase = `
SELECT
	t.id,
	t.type,
	t.category_id,
	t.account_id,
	t.destination_account_id,
	t.amount,
	t.transaction_date,
	t.description,
	t.created_at,
	t.updated_at,
	COALESCE(c.name, '') AS category_name,
	COALESCE(c.icon_key, '') AS category_icon,
	a.name AS account_name,
	a.type AS account_type,
	COALESCE(da.name, '') AS destination_account_name,
	COALESCE(da.type, '') AS destination_account_type
FROM transactions t
JOIN accounts a ON a.id = t.account_id
LEFT JOIN accounts da ON da.id = t.destination_account_id
LEFT JOIN categories c ON c.id = t.category_id
`

func (s *Service) List(ctx context.Context, f Filter) ([]model.Transaction, error) {
	var conditions []string
	var args []any

	txType := strings.TrimSpace(f.Type)
	if txType != "" && txType != "all" {
		conditions = append(conditions, "t.type = ?")
		args = append(args, txType)
	}

	if f.AccountID > 0 {
		conditions = append(conditions, "(t.account_id = ? OR t.destination_account_id = ?)")
		args = append(args, f.AccountID, f.AccountID)
	}

	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		conditions = append(conditions, "(LOWER(t.description) LIKE ? OR LOWER(COALESCE(c.name, '')) LIKE ? OR LOWER(a.name) LIKE ? OR LOWER(COALESCE(da.name, '')) LIKE ?)")
		args = append(args, like, like, like, like)
	}

	if period := strings.TrimSpace(f.Period); period != "" && period != "all" {
		startDate, endDate, inclusiveEnd, ok := resolvePeriodRange(period, time.Now())
		if ok {
			if inclusiveEnd {
				conditions = append(conditions, "t.transaction_date >= ? AND t.transaction_date <= ?")
			} else {
				conditions = append(conditions, "t.transaction_date >= ? AND t.transaction_date < ?")
			}
			args = append(args, startDate, endDate)
		}
	}

	query := txSelectBase
	if len(conditions) > 0 {
		query += "WHERE " + strings.Join(conditions, " AND ") + "\n"
	}
	query += "ORDER BY t.transaction_date DESC, t.id DESC"

	if f.Limit > 0 {
		query += "\nLIMIT ?"
		args = append(args, f.Limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list transactions: %w", err)
	}
	defer rows.Close()

	txs := make([]model.Transaction, 0)
	for rows.Next() {
		item, err := scanTransaction(rows)
		if err != nil {
			return nil, fmt.Errorf("scan transaction: %w", err)
		}
		txs = append(txs, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate transactions: %w", err)
	}

	return txs, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*model.Transaction, error) {
	query := txSelectBase + "WHERE t.id = ?"
	row := s.db.QueryRowContext(ctx, query, id)
	item, err := scanTransaction(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get transaction %d: %w", id, err)
	}
	return &item, nil
}

func (s *Service) Create(ctx context.Context, in Input) (*model.Transaction, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := validateInputTx(ctx, tx, in, nil); err != nil {
		return nil, err
	}

	res, err := tx.ExecContext(
		ctx,
		`INSERT INTO transactions (
			type, category_id, account_id, destination_account_id,
			amount, transaction_date, description
		) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		in.Type,
		nullableInt64(in.CategoryID),
		in.AccountID,
		nullableInt64(in.DestinationAccountID),
		in.Amount,
		in.TransactionDate,
		strings.TrimSpace(in.Description),
	)
	if err != nil {
		return nil, fmt.Errorf("insert transaction: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("get inserted transaction id: %w", err)
	}

	created, err := getByIDTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create transaction: %w", err)
	}

	return created, nil
}

func (s *Service) Update(ctx context.Context, id int64, in Input) (*model.Transaction, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	existing, err := getByIDTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}

	if err := validateInputTx(ctx, tx, in, existing); err != nil {
		return nil, err
	}

	_, err = tx.ExecContext(
		ctx,
		`UPDATE transactions
		 SET type = ?,
		     category_id = ?,
		     account_id = ?,
		     destination_account_id = ?,
		     amount = ?,
		     transaction_date = ?,
		     description = ?,
		     updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		in.Type,
		nullableInt64(in.CategoryID),
		in.AccountID,
		nullableInt64(in.DestinationAccountID),
		in.Amount,
		in.TransactionDate,
		strings.TrimSpace(in.Description),
		id,
	)
	if err != nil {
		return nil, fmt.Errorf("update transaction %d: %w", id, err)
	}

	updated, err := getByIDTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update transaction: %w", err)
	}

	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM transactions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete transaction %d: %w", id, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted transaction %d: %w", id, err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func getByIDTx(ctx context.Context, tx *sql.Tx, id int64) (*model.Transaction, error) {
	query := txSelectBase + "WHERE t.id = ?"
	row := tx.QueryRowContext(ctx, query, id)
	item, err := scanTransaction(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get transaction %d: %w", id, err)
	}
	return &item, nil
}

func validateInputTx(ctx context.Context, tx *sql.Tx, in Input, existing *model.Transaction) error {
	switch in.Type {
	case model.TxTypeIncome, model.TxTypeExpense, model.TxTypeTransfer:
	default:
		return ErrInvalidType
	}

	if in.Amount <= 0 {
		return ErrInvalidAmount
	}

	if len(in.TransactionDate) != 10 {
		return ErrInvalidDate
	}
	if _, err := time.Parse("2006-01-02", in.TransactionDate); err != nil {
		return ErrInvalidDate
	}

	if in.AccountID <= 0 {
		return ErrInvalidAccount
	}
	allowArchivedSrc := existing != nil && existing.AccountID == in.AccountID
	if err := checkAccountTx(ctx, tx, in.AccountID, allowArchivedSrc); err != nil {
		return err
	}

	if in.Type == model.TxTypeTransfer {
		if in.CategoryID != nil {
			return ErrUnexpectedCategory
		}
		if in.DestinationAccountID == nil || *in.DestinationAccountID <= 0 {
			return ErrMissingDestination
		}
		if *in.DestinationAccountID == in.AccountID {
			return ErrSameAccount
		}
		allowArchivedDest := existing != nil &&
			existing.DestinationAccountID != nil &&
			*existing.DestinationAccountID == *in.DestinationAccountID
		if err := checkAccountTx(ctx, tx, *in.DestinationAccountID, allowArchivedDest); err != nil {
			return err
		}
		return nil
	}

	// income or expense
	if in.DestinationAccountID != nil {
		return ErrUnexpectedDestination
	}
	if in.CategoryID == nil || *in.CategoryID <= 0 {
		return ErrMissingCategory
	}

	var catType string
	var catArchived int
	err := tx.QueryRowContext(
		ctx,
		`SELECT type, is_archived FROM categories WHERE id = ?`,
		*in.CategoryID,
	).Scan(&catType, &catArchived)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidCategory
	}
	if err != nil {
		return fmt.Errorf("check category %d: %w", *in.CategoryID, err)
	}
	if catType != in.Type {
		return ErrInvalidCategory
	}
	allowArchivedCat := existing != nil &&
		existing.CategoryID != nil &&
		*existing.CategoryID == *in.CategoryID
	if catArchived != 0 && !allowArchivedCat {
		return ErrInvalidCategory
	}

	return nil
}

func checkAccountTx(ctx context.Context, tx *sql.Tx, accountID int64, allowArchived bool) error {
	var isArchived int
	err := tx.QueryRowContext(
		ctx,
		`SELECT is_archived FROM accounts WHERE id = ?`,
		accountID,
	).Scan(&isArchived)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidAccount
	}
	if err != nil {
		return fmt.Errorf("check account %d: %w", accountID, err)
	}
	if isArchived != 0 && !allowArchived {
		return ErrInvalidAccount
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTransaction(s rowScanner) (model.Transaction, error) {
	var item model.Transaction
	var catID sql.NullInt64
	var destID sql.NullInt64

	err := s.Scan(
		&item.ID,
		&item.Type,
		&catID,
		&item.AccountID,
		&destID,
		&item.Amount,
		&item.TransactionDate,
		&item.Description,
		&item.CreatedAt,
		&item.UpdatedAt,
		&item.CategoryName,
		&item.CategoryIcon,
		&item.AccountName,
		&item.AccountType,
		&item.DestinationAccountName,
		&item.DestinationAccountType,
	)
	if err != nil {
		return model.Transaction{}, err
	}

	if catID.Valid {
		v := catID.Int64
		item.CategoryID = &v
	}
	if destID.Valid {
		v := destID.Int64
		item.DestinationAccountID = &v
	}

	return item, nil
}

func nullableInt64(p *int64) sql.NullInt64 {
	if p == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *p, Valid: true}
}

func resolvePeriodRange(period string, now time.Time) (start, end string, inclusiveEnd, ok bool) {
	loc := now.Location()
	switch period {
	case "0":
		s := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		e := s.AddDate(0, 1, 0)
		return s.Format("2006-01-02"), e.Format("2006-01-02"), false, true
	case "1":
		thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		s := thisMonth.AddDate(0, -1, 0)
		return s.Format("2006-01-02"), thisMonth.Format("2006-01-02"), false, true
	case "7":
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		s := today.AddDate(0, 0, -6)
		return s.Format("2006-01-02"), today.Format("2006-01-02"), true, true
	default:
		if len(period) == 7 {
			parsed, err := time.Parse("2006-01", period)
			if err == nil {
				e := parsed.AddDate(0, 1, 0)
				return parsed.Format("2006-01-02"), e.Format("2006-01-02"), false, true
			}
		}
		return "", "", false, false
	}
}
