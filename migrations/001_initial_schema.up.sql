CREATE TABLE IF NOT EXISTS accounts (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('cash','bank','ewallet')),
    opening_balance INTEGER NOT NULL DEFAULT 0,
    is_archived INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL,
    type TEXT NOT NULL CHECK(type IN ('income','expense')),
    icon_key TEXT NOT NULL DEFAULT 'bag',
    is_archived INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS transactions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    type TEXT NOT NULL CHECK(type IN ('income','expense','transfer')),
    category_id INTEGER REFERENCES categories(id),
    account_id INTEGER NOT NULL REFERENCES accounts(id),
    destination_account_id INTEGER REFERENCES accounts(id),
    amount INTEGER NOT NULL CHECK(amount > 0),
    transaction_date TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK(
        (type = 'transfer' AND category_id IS NULL AND destination_account_id IS NOT NULL AND account_id != destination_account_id)
        OR
        (type IN ('income','expense') AND category_id IS NOT NULL AND destination_account_id IS NULL)
    )
);

CREATE TABLE IF NOT EXISTS settings (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_transactions_date_id ON transactions(transaction_date DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_account_id ON transactions(account_id);
CREATE INDEX IF NOT EXISTS idx_transactions_destination_account_id ON transactions(destination_account_id);
CREATE INDEX IF NOT EXISTS idx_transactions_category_id ON transactions(category_id);

-- Seed default multi-account setup (only if IDs do not already exist)
INSERT OR IGNORE INTO accounts (id, name, type, opening_balance) VALUES
    (1, 'BCA', 'bank', 4500000),
    (2, 'Mandiri', 'bank', 1500000),
    (3, 'SeaBank', 'bank', 1000000),
    (4, 'GoPay', 'ewallet', 250000),
    (5, 'OVO', 'ewallet', 150000),
    (6, 'Dana', 'ewallet', 200000),
    (7, 'Dompet Tunai', 'cash', 300000);

-- Seed default expense and income categories
INSERT OR IGNORE INTO categories (id, name, type, icon_key) VALUES
    (1, 'Makan', 'expense', 'bowl'),
    (2, 'Minuman', 'expense', 'coffee'),
    (3, 'Transport', 'expense', 'car'),
    (4, 'Belanja', 'expense', 'bags'),
    (5, 'Listrik', 'expense', 'bulb'),
    (6, 'Air', 'expense', 'drop'),
    (7, 'Internet', 'expense', 'phone'),
    (8, 'Rumah', 'expense', 'house'),
    (9, 'Hadiah', 'expense', 'gift'),
    (10, 'Olahraga', 'expense', 'gym'),
    (11, 'Perjalanan', 'expense', 'plane'),
    (12, 'Kuliah', 'expense', 'books'),
    (13, 'Gaji', 'income', 'case'),
    (14, 'Freelance', 'income', 'laptop'),
    (15, 'Hadiah', 'income', 'gift'),
    (16, 'Lainnya', 'income', 'bag');

-- Seed default settings
INSERT OR IGNORE INTO settings (key, value) VALUES
    ('currency', 'IDR'),
    ('display_name', 'Pengguna'),
    ('theme', 'soft-pink');
