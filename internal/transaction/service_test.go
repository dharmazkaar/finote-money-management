package transaction_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"personal-finance/internal/account"
	"personal-finance/internal/category"
	"personal-finance/internal/database"
	"personal-finance/internal/model"
	"personal-finance/internal/transaction"
)

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("open in-memory db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := database.Migrate(db, migrationsDir); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	return db
}

func int64Ptr(v int64) *int64 {
	return &v
}

func TestOpeningBalancesAndSeedData(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	accSvc := account.NewService(db)
	catSvc := category.NewService(db)

	accounts, err := accSvc.List(ctx, false)
	if err != nil {
		t.Fatalf("list accounts: %v", err)
	}
	if len(accounts) != 7 {
		t.Fatalf("expected 7 seeded accounts, got %d", len(accounts))
	}

	total, err := accSvc.TotalActiveBalance(ctx)
	if err != nil {
		t.Fatalf("total active balance: %v", err)
	}
	const wantTotal int64 = 35430000
	if total != wantTotal {
		t.Fatalf("expected total active balance %d, got %d", wantTotal, total)
	}

	bca, err := accSvc.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("get BCA account: %v", err)
	}
	if bca.Balance != 27500000 || bca.TxCount != 14 {
		t.Fatalf("unexpected BCA state: balance=%d txCount=%d", bca.Balance, bca.TxCount)
	}

	cats, err := catSvc.List(ctx, "", false)
	if err != nil {
		t.Fatalf("list categories: %v", err)
	}
	if len(cats) != 16 {
		t.Fatalf("expected 16 seeded categories, got %d", len(cats))
	}
}

func TestIncomeExpenseAndTransferBalanceNeutrality(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	accSvc := account.NewService(db)
	catSvc := category.NewService(db)
	txSvc := transaction.NewService(db)

	// 1. Income +2,000,000 to BCA (1) via Gaji (13)
	inc, err := txSvc.Create(ctx, transaction.Input{
		Type:            model.TxTypeIncome,
		CategoryID:      int64Ptr(13),
		AccountID:       1,
		Amount:          2000000,
		TransactionDate: "2026-03-01",
		Description:     "Gaji Maret",
	})
	if err != nil {
		t.Fatalf("create income: %v", err)
	}
	if inc.CategoryName != "Gaji" || inc.AccountName != "BCA" {
		t.Fatalf("unexpected joined fields on income: %+v", inc)
	}

	// 2. Expense -150,000 from BCA (1) via Makan (1)
	if _, err := txSvc.Create(ctx, transaction.Input{
		Type:            model.TxTypeExpense,
		CategoryID:      int64Ptr(1),
		AccountID:       1,
		Amount:          150000,
		TransactionDate: "2026-03-02",
		Description:     "Makan siang",
	}); err != nil {
		t.Fatalf("create expense: %v", err)
	}

	totalBeforeTransfer, err := accSvc.TotalActiveBalance(ctx)
	if err != nil {
		t.Fatalf("total before transfer: %v", err)
	}
	if totalBeforeTransfer != 37280000 {
		t.Fatalf("expected total 37280000 before transfer, got %d", totalBeforeTransfer)
	}

	// 3. Transfer 500,000 from BCA (1) to GoPay (4)
	tr, err := txSvc.Create(ctx, transaction.Input{
		Type:                 model.TxTypeTransfer,
		AccountID:            1,
		DestinationAccountID: int64Ptr(4),
		Amount:               500000,
		TransactionDate:      "2026-03-03",
		Description:          "Top up GoPay",
	})
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}
	if tr.DestinationAccountName != "GoPay" {
		t.Fatalf("expected destination GoPay, got %q", tr.DestinationAccountName)
	}

	// Verify per-account balances
	bca, err := accSvc.GetByID(ctx, 1)
	if err != nil {
		t.Fatalf("get BCA: %v", err)
	}
	if bca.Balance != 28850000 || bca.TxCount != 17 {
		t.Fatalf("expected BCA balance=28850000 txCount=17, got balance=%d txCount=%d", bca.Balance, bca.TxCount)
	}

	gopay, err := accSvc.GetByID(ctx, 4)
	if err != nil {
		t.Fatalf("get GoPay: %v", err)
	}
	if gopay.Balance != 957000 || gopay.TxCount != 8 {
		t.Fatalf("expected GoPay balance=957000 txCount=8, got balance=%d txCount=%d", gopay.Balance, gopay.TxCount)
	}

	// Verify transfer neutrality on total active balance
	totalAfterTransfer, err := accSvc.TotalActiveBalance(ctx)
	if err != nil {
		t.Fatalf("total after transfer: %v", err)
	}
	if totalAfterTransfer != totalBeforeTransfer {
		t.Fatalf("transfer changed total balance: before=%d after=%d", totalBeforeTransfer, totalAfterTransfer)
	}

	// Verify filtering by destination account includes incoming transfer
	gopayTxs, err := txSvc.List(ctx, transaction.Filter{AccountID: 4})
	if err != nil {
		t.Fatalf("list gopay transactions: %v", err)
	}
	foundTransfer := false
	for _, item := range gopayTxs {
		if item.ID == tr.ID {
			foundTransfer = true
			break
		}
	}
	if !foundTransfer {
		t.Fatalf("expected transfer %d in GoPay transactions, got %d items", tr.ID, len(gopayTxs))
	}

	// Verify category usage count ordering (Rumah id 8 has 6 monthly rent txs in demo seed)
	expenseCats, err := catSvc.List(ctx, model.CategoryTypeExpense, false)
	if err != nil {
		t.Fatalf("list expense categories: %v", err)
	}
	if len(expenseCats) == 0 || expenseCats[0].ID != 8 || expenseCats[0].UsageCount != 6 {
		t.Fatalf("expected Rumah (id 8) first with usage_count=6, got %+v", expenseCats[0])
	}
}

func TestUpdateDeleteAndArchivedRetention(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	accSvc := account.NewService(db)
	catSvc := category.NewService(db)
	txSvc := transaction.NewService(db)

	created, err := txSvc.Create(ctx, transaction.Input{
		Type:            model.TxTypeExpense,
		CategoryID:      int64Ptr(2), // Minuman
		AccountID:       7,           // Dompet Tunai (opening 300,000)
		Amount:          50000,
		TransactionDate: "2026-03-10",
		Description:     "Kopi",
	})
	if err != nil {
		t.Fatalf("create expense: %v", err)
	}

	// Archive category 2 (Minuman); updating existing tx keeping category 2 must still succeed.
	if err := catSvc.SetArchived(ctx, 2, true); err != nil {
		t.Fatalf("archive category 2: %v", err)
	}

	updated, err := txSvc.Update(ctx, created.ID, transaction.Input{
		Type:            model.TxTypeExpense,
		CategoryID:      int64Ptr(2),
		AccountID:       7,
		Amount:          75000,
		TransactionDate: "2026-03-11",
		Description:     "Kopi & roti",
	})
	if err != nil {
		t.Fatalf("update expense with retained archived category: %v", err)
	}
	if updated.Amount != 75000 || updated.Description != "Kopi & roti" {
		t.Fatalf("unexpected updated transaction: %+v", updated)
	}

	cash, err := accSvc.GetByID(ctx, 7)
	if err != nil {
		t.Fatalf("get Dompet Tunai: %v", err)
	}
	if cash.Balance != 315000 {
		t.Fatalf("expected Dompet Tunai balance 315000, got %d", cash.Balance)
	}

	// Creating a new tx with archived category 2 must fail.
	_, err = txSvc.Create(ctx, transaction.Input{
		Type:            model.TxTypeExpense,
		CategoryID:      int64Ptr(2),
		AccountID:       7,
		Amount:          20000,
		TransactionDate: "2026-03-12",
	})
	if !errors.Is(err, transaction.ErrInvalidCategory) {
		t.Fatalf("expected ErrInvalidCategory for archived category, got %v", err)
	}

	// Delete restores opening balance.
	if err := txSvc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete transaction: %v", err)
	}
	cash, err = accSvc.GetByID(ctx, 7)
	if err != nil {
		t.Fatalf("get Dompet Tunai after delete: %v", err)
	}
	if cash.Balance != 390000 || cash.TxCount != 3 {
		t.Fatalf("expected restored balance=390000 txCount=3, got balance=%d txCount=%d", cash.Balance, cash.TxCount)
	}

	if _, err := txSvc.GetByID(ctx, created.ID); !errors.Is(err, transaction.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	accSvc := account.NewService(db)
	txSvc := transaction.NewService(db)

	// Archive OVO (id 5) for archived-account validation test
	if err := accSvc.SetArchived(ctx, 5, true); err != nil {
		t.Fatalf("archive OVO: %v", err)
	}

	tests := []struct {
		name    string
		input   transaction.Input
		wantErr error
	}{
		{
			name: "invalid type",
			input: transaction.Input{
				Type:            "bonus",
				CategoryID:      int64Ptr(13),
				AccountID:       1,
				Amount:          10000,
				TransactionDate: "2026-03-01",
			},
			wantErr: transaction.ErrInvalidType,
		},
		{
			name: "zero amount",
			input: transaction.Input{
				Type:            model.TxTypeExpense,
				CategoryID:      int64Ptr(1),
				AccountID:       1,
				Amount:          0,
				TransactionDate: "2026-03-01",
			},
			wantErr: transaction.ErrInvalidAmount,
		},
		{
			name: "negative amount",
			input: transaction.Input{
				Type:            model.TxTypeExpense,
				CategoryID:      int64Ptr(1),
				AccountID:       1,
				Amount:          -500,
				TransactionDate: "2026-03-01",
			},
			wantErr: transaction.ErrInvalidAmount,
		},
		{
			name: "invalid date format",
			input: transaction.Input{
				Type:            model.TxTypeExpense,
				CategoryID:      int64Ptr(1),
				AccountID:       1,
				Amount:          10000,
				TransactionDate: "01-03-2026",
			},
			wantErr: transaction.ErrInvalidDate,
		},
		{
			name: "archived source account",
			input: transaction.Input{
				Type:            model.TxTypeExpense,
				CategoryID:      int64Ptr(1),
				AccountID:       5,
				Amount:          10000,
				TransactionDate: "2026-03-01",
			},
			wantErr: transaction.ErrInvalidAccount,
		},
		{
			name: "missing destination on transfer",
			input: transaction.Input{
				Type:            model.TxTypeTransfer,
				AccountID:       1,
				Amount:          10000,
				TransactionDate: "2026-03-01",
			},
			wantErr: transaction.ErrMissingDestination,
		},
		{
			name: "transfer to same account",
			input: transaction.Input{
				Type:                 model.TxTypeTransfer,
				AccountID:            1,
				DestinationAccountID: int64Ptr(1),
				Amount:               10000,
				TransactionDate:      "2026-03-01",
			},
			wantErr: transaction.ErrSameAccount,
		},
		{
			name: "transfer with category set",
			input: transaction.Input{
				Type:                 model.TxTypeTransfer,
				CategoryID:           int64Ptr(1),
				AccountID:            1,
				DestinationAccountID: int64Ptr(2),
				Amount:               10000,
				TransactionDate:      "2026-03-01",
			},
			wantErr: transaction.ErrUnexpectedCategory,
		},
		{
			name: "expense missing category",
			input: transaction.Input{
				Type:            model.TxTypeExpense,
				AccountID:       1,
				Amount:          10000,
				TransactionDate: "2026-03-01",
			},
			wantErr: transaction.ErrMissingCategory,
		},
		{
			name: "expense with destination set",
			input: transaction.Input{
				Type:                 model.TxTypeExpense,
				CategoryID:           int64Ptr(1),
				AccountID:            1,
				DestinationAccountID: int64Ptr(2),
				Amount:               10000,
				TransactionDate:      "2026-03-01",
			},
			wantErr: transaction.ErrUnexpectedDestination,
		},
		{
			name: "mismatched category type",
			input: transaction.Input{
				Type:            model.TxTypeExpense,
				CategoryID:      int64Ptr(13), // Gaji (income)
				AccountID:       1,
				Amount:          10000,
				TransactionDate: "2026-03-01",
			},
			wantErr: transaction.ErrInvalidCategory,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := txSvc.Create(ctx, tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestListFilters(t *testing.T) {
	ctx := context.Background()
	db := setupTestDB(t)
	txSvc := transaction.NewService(db)

	seed := []transaction.Input{
		{
			Type:            model.TxTypeExpense,
			CategoryID:      int64Ptr(1),
			AccountID:       1,
			Amount:          35000,
			TransactionDate: "2026-02-15",
			Description:     "Nasi Padang",
		},
		{
			Type:            model.TxTypeIncome,
			CategoryID:      int64Ptr(14),
			AccountID:       2,
			Amount:          1200000,
			TransactionDate: "2026-03-05",
			Description:     "Project Web",
		},
		{
			Type:            model.TxTypeExpense,
			CategoryID:      int64Ptr(3),
			AccountID:       4,
			Amount:          25000,
			TransactionDate: "2026-03-20",
			Description:     "Ojek online",
		},
	}
	for _, in := range seed {
		if _, err := txSvc.Create(ctx, in); err != nil {
			t.Fatalf("seed tx: %v", err)
		}
	}

	marchTxs, err := txSvc.List(ctx, transaction.Filter{Period: "2026-03"})
	if err != nil {
		t.Fatalf("filter period 2026-03: %v", err)
	}
	if len(marchTxs) != 2 {
		t.Fatalf("expected 2 transactions in 2026-03, got %d", len(marchTxs))
	}
	// Ordered by transaction_date DESC, id DESC
	if marchTxs[0].TransactionDate != "2026-03-20" {
		t.Fatalf("expected newest tx first, got %s", marchTxs[0].TransactionDate)
	}

	searchTxs, err := txSvc.List(ctx, transaction.Filter{Query: "padang"})
	if err != nil {
		t.Fatalf("filter query: %v", err)
	}
	if len(searchTxs) != 1 || searchTxs[0].Description != "Nasi Padang" {
		t.Fatalf("unexpected query result: %+v", searchTxs)
	}

	limited, err := txSvc.List(ctx, transaction.Filter{Limit: 1})
	if err != nil {
		t.Fatalf("filter limit: %v", err)
	}
	if len(limited) != 1 {
		t.Fatalf("expected 1 limited tx, got %d", len(limited))
	}
}
