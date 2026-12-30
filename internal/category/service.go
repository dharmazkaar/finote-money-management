package category

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"personal-finance/internal/model"
)

var (
	ErrNotFound    = errors.New("category not found")
	ErrInvalidName = errors.New("category name is required")
	ErrInvalidType = errors.New("category type must be income or expense")
	ErrInvalidIcon = errors.New("invalid category icon key")
)

type Service struct {
	db *sql.DB
}

func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

const categorySelectBase = `
SELECT
	c.id,
	c.name,
	c.type,
	c.icon_key,
	c.is_archived,
	COUNT(t.id) AS usage_count,
	c.created_at,
	c.updated_at
FROM categories c
LEFT JOIN transactions t ON t.category_id = c.id
`

func (s *Service) List(ctx context.Context, catType string, includeArchived bool) ([]model.Category, error) {
	catType = strings.TrimSpace(catType)
	if catType != "" && !isValidCategoryType(catType) {
		return nil, ErrInvalidType
	}

	var conditions []string
	var args []any

	if catType != "" {
		conditions = append(conditions, "c.type = ?")
		args = append(args, catType)
	}
	if !includeArchived {
		conditions = append(conditions, "c.is_archived = 0")
	}

	query := categorySelectBase
	if len(conditions) > 0 {
		query += "WHERE " + strings.Join(conditions, " AND ") + "\n"
	}
	query += "GROUP BY c.id\nORDER BY usage_count DESC, c.id ASC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()

	categories := make([]model.Category, 0)
	for rows.Next() {
		var cat model.Category
		var isArchived int
		if err := rows.Scan(
			&cat.ID,
			&cat.Name,
			&cat.Type,
			&cat.IconKey,
			&isArchived,
			&cat.UsageCount,
			&cat.CreatedAt,
			&cat.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		cat.IsArchived = isArchived != 0
		categories = append(categories, cat)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate categories: %w", err)
	}

	return categories, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*model.Category, error) {
	query := categorySelectBase + "WHERE c.id = ?\nGROUP BY c.id"

	var cat model.Category
	var isArchived int
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&cat.ID,
		&cat.Name,
		&cat.Type,
		&cat.IconKey,
		&isArchived,
		&cat.UsageCount,
		&cat.CreatedAt,
		&cat.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get category %d: %w", id, err)
	}
	cat.IsArchived = isArchived != 0

	return &cat, nil
}

func (s *Service) Create(ctx context.Context, name, catType, iconKey string) (*model.Category, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrInvalidName
	}
	if !isValidCategoryType(catType) {
		return nil, ErrInvalidType
	}
	iconKey = strings.TrimSpace(iconKey)
	if iconKey == "" {
		iconKey = "bag"
	} else if !isValidIconKey(iconKey) {
		return nil, ErrInvalidIcon
	}

	res, err := s.db.ExecContext(
		ctx,
		`INSERT INTO categories (name, type, icon_key) VALUES (?, ?, ?)`,
		name, catType, iconKey,
	)
	if err != nil {
		return nil, fmt.Errorf("create category: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("get created category id: %w", err)
	}

	return s.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, name, iconKey string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrInvalidName
	}
	iconKey = strings.TrimSpace(iconKey)
	if iconKey == "" {
		iconKey = "bag"
	} else if !isValidIconKey(iconKey) {
		return ErrInvalidIcon
	}

	res, err := s.db.ExecContext(
		ctx,
		`UPDATE categories
		 SET name = ?, icon_key = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		name, iconKey, id,
	)
	if err != nil {
		return fmt.Errorf("update category %d: %w", id, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated category %d: %w", id, err)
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
		`UPDATE categories
		 SET is_archived = ?, updated_at = CURRENT_TIMESTAMP
		 WHERE id = ?`,
		flag, id,
	)
	if err != nil {
		return fmt.Errorf("set category %d archived: %w", id, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check archived category %d: %w", id, err)
	}
	if affected == 0 {
		return ErrNotFound
	}

	return nil
}

func isValidCategoryType(t string) bool {
	return t == model.CategoryTypeIncome || t == model.CategoryTypeExpense
}

func isValidIconKey(key string) bool {
	for _, k := range model.ValidIconKeys {
		if k == key {
			return true
		}
	}
	return false
}
