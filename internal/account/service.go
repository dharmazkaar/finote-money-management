package account

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"personal-finance/internal/model"
)

var (
	ErrNotFound    = errors.New("account not found")
	ErrInvalidName = errors.New("account name is required")
	ErrInvalidType = errors.New("account type must be cash, bank, or ewallet")
)

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

const accountSelectBase = `
SELECT
	a.id,
	a.name,
	a.type,
	a.opening_balance,
	a.opening_balance + COALESCE(SUM(
		CASE
			WHEN t.type = 'income' AND t.account_id = a.id THEN t.amount
			WHEN t.type = 'expense' AND t.account_id = a.id THEN -t.amount
			WHEN t.type = 'transfer' AND t.destination_account_id = a.id THEN t.amount
			WHEN t.type = 'transfer' AND t.account_id = a.id THEN -t.amount
			ELSE 0
		END
	), 0) AS balance,
	COUNT(t.id) AS tx_count,
	a.is_archived,
	a.created_at,
	a.updated_at
FROM accounts a
LEFT JOIN transactions t
	ON t.account_id = a.id OR t.destination_account_id = a.id
`

func (s *Service) List(ctx context.Context, includeArchived bool) ([]model.Account, error) {
	query := accountSelectBase
	if !includeArchived {
		query += "WHERE a.is_archived = 0\n"
	}
	query += "GROUP BY a.id\nORDER BY a.is_archived ASC, a.id ASC"

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	accounts := make([]model.Account, 0)
	for rows.Next() {
		var acc model.Account
		var isArchived int
		if err := rows.Scan(
			&acc.ID,
			&acc.Name,
			&acc.Type,
			&acc.OpeningBalance,
			&acc.Balance,
			&acc.TxCount,
			&isArchived,
			&acc.CreatedAt,
			&acc.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan account: %w", err)
		}
		acc.IsArchived = isArchived != 0
		accounts = append(accounts, acc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate accounts: %w", err)
	}

	return accounts, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*model.Account, error) {
	query := accountSelectBase + "WHERE a.id = ?\nGROUP BY a.id"

	var acc model.Account
	var isArchived int
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&acc.ID,
		&acc.Name,
		&acc.Type,
		&acc.OpeningBalance,
		&acc.Balance,
		&acc.TxCount,
		&isArchived,
		&acc.CreatedAt,
		&acc.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get account %d: %w", id, err)
	}
	acc.IsArchived = isArchived != 0

	return &acc, nil
}

func (s *Service) TotalActiveBalance(ctx context.Context) (int64, error) {
	accounts, err := s.List(ctx, false)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, acc := range accounts {
		total += acc.Balance
	}
	return total, nil
}

func (s *Service) Create(ctx context.Context, name, accType string, openingBalance int64) (*model.Account, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	if !isValidAccountType(accType) {
		return nil, ErrInvalidType
	}

	res, err := s.db.ExecContext(
		ctx,
		`INSERT INTO accounts (name, type, opening_balance) VALUES (?, ?, ?)`,
		name, accType, openingBalance,
	)
	if err != nil {
		return nil, fmt.Errorf("create account: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("get created account id: %w", err)
	}

	return s.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, name, accType string, openingBalance int64) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrInvalidName
	}
	if !isValidAccountType(accType) {
		return ErrInvalidType
	}

	res, err := s.db.ExecContext(
		ctx,
		`UPDATE accounts
		 SET name = ?, type = ?, opening_balance = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		name, accType, openingBalance, id,
	)
	if err != nil {
		return fmt.Errorf("update account %d: %w", id, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated account %d: %w", id, err)
	}
	if affected == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *Service) SetArchived(ctx context.Context, id int64, archived bool) error {
	flag := 0
	if archived {
		flag = 1
	}

	res, err := s.db.ExecContext(
		ctx,
		`UPDATE accounts
		 SET is_archived = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		flag, id,
	)
	if err != nil {
		return fmt.Errorf("set account %d archived: %w", id, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check archived account %d: %w", id, err)
	}
	if affected == 0 {
		return ErrNotFound
	}

	return nil
}

func isValidAccountType(t string) bool {
	switch t {
	case model.AccountTypeCash, model.AccountTypeBank, model.AccountTypeEwallet:
		return true
	default:
		return false
	}
}
