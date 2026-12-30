package model

import "time"

const (
	AccountTypeCash    = "cash"
	AccountTypeBank    = "bank"
	AccountTypeEwallet = "ewallet"

	CategoryTypeIncome  = "income"
	CategoryTypeExpense = "expense"

	TxTypeIncome   = "income"
	TxTypeExpense  = "expense"
	TxTypeTransfer = "transfer"
)

type Account struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	Type           string    `json:"type"` // cash, bank, ewallet
	OpeningBalance int64     `json:"opening_balance"`
	Balance        int64     `json:"balance"` // computed: opening + income - expense + transfer_in - transfer_out
	TxCount        int       `json:"tx_count"`
	IsArchived     bool      `json:"is_archived"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Category struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Type       string    `json:"type"` // income, expense
	IconKey    string    `json:"icon_key"`
	IsArchived bool      `json:"is_archived"`
	UsageCount int       `json:"usage_count"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type Transaction struct {
	ID                   int64     `json:"id"`
	Type                 string    `json:"type"` // income, expense, transfer
	CategoryID           *int64    `json:"category_id,omitempty"`
	AccountID            int64     `json:"account_id"`
	DestinationAccountID *int64    `json:"destination_account_id,omitempty"`
	Amount               int64     `json:"amount"`
	TransactionDate      string    `json:"transaction_date"` // YYYY-MM-DD (local date)
	Description          string    `json:"description"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`

	// Joined display fields
	CategoryName           string `json:"category_name,omitempty"`
	CategoryIcon           string `json:"category_icon,omitempty"`
	AccountName            string `json:"account_name,omitempty"`
	AccountType            string `json:"account_type,omitempty"`
	DestinationAccountName string `json:"destination_account_name,omitempty"`
	DestinationAccountType string `json:"destination_account_type,omitempty"`
}

type Setting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ValidIconKeys daftar ikon 3D lokal di /static/images/icons3d/<key>.webp
var ValidIconKeys = []string{
	"purse", "bank", "card", "bags", "bowl", "coffee", "car",
	"house", "bulb", "drop", "phone", "gift", "case", "plane",
	"gym", "books", "laptop", "bag", "piggy", "pill", "movie",
}
