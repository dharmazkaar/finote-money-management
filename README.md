# Finote — Personal Finance Tracker PWA

**Finote** is a lightweight, self-hosted, mobile-first **Personal Finance Tracker PWA** built with **Go, Chi, Templ, HTMX, and SQLite**. Designed with a clean **Soft Pink Aurora** UI and selective 3D icons so logging daily income, expenses, and multi-account transfers feels effortless.

![Go](https://img.shields.io/badge/Go-1.23-00ADD8?style=flat-square&logo=go&logoColor=white)
![SQLite](https://img.shields.io/badge/SQLite-Pure_Go-003B57?style=flat-square&logo=sqlite&logoColor=white)
![HTMX](https://img.shields.io/badge/HTMX-2.0-3366CC?style=flat-square)
![PWA](https://img.shields.io/badge/PWA-Installable-E85D9E?style=flat-square)
![License](https://img.shields.io/badge/License-MIT-269B68?style=flat-square)

---

## Screenshots

<p align="center">
  <img src="docs/screenshots/login.png" alt="Finote Login" width="180" />
  <img src="docs/screenshots/home.png" alt="Finote Home Dashboard" width="180" />
  <img src="docs/screenshots/tx-keypad.png" alt="Finote Add Transaction Keypad" width="180" />
  <img src="docs/screenshots/summary.png" alt="Finote Monthly Cashflow Summary" width="180" />
  <img src="docs/screenshots/wallet.png" alt="Finote Multi-Account Wallet" width="180" />
</p>

| Screen | Description |
| :--- | :--- |
| **Login** | Full-screen Soft Pink Aurora hero with 2D/3D icon showcase and separated bottom login sheet |
| **Home** | Total active balance with privacy blur toggle, quick actions, monthly summary, 7-day / 4-week cashflow chart, horizontal accounts strip, and recent transactions |
| **Add Transaction** | Bottom sheet with segmented type switcher, quick nominal chips (`+10rb`–`+100rb`), responsive 4-column calculator keypad, 3D category grid, and live-balance account picker |
| **Summary (`/summary`)** | Key financial KPIs (Total In/Out, Net Balance, Monthly & Per-Transaction Averages) and chronological monthly breakdown table with year filter (`All` / `2026`) and CSV export |
| **Wallet (`/wallet`)** | Multi-account management grouped by **Bank**, **E-wallet**, and **Cash** with subtotals, archiving, and quick inter-account transfer |

---

## Key Features

- **Fast Transaction Logging**: Record `Pengeluaran` (Expense), `Pemasukan` (Income), and `Transfer` with a built-in responsive calculator keypad and quick amount chips.
- **Multi-Account Tracking**: Track balances across multiple banks, e-wallets, and cash wallets (`BCA`, `Mandiri`, `SeaBank`, `GoPay`, `OVO`, `Dana`, `Dompet Tunai`, or custom accounts). Transfers move funds between accounts without inflating income or expense totals.
- **Traceable Balances**: Account balances are always computed deterministically from opening balances and transaction history (`opening + income - expense + transfer_in - transfer_out`) using integer Rupiah arithmetic (no floating-point drift).
- **Cashflow Summary & Reports**: Monthly breakdown table, KPI indicators, category expense breakdown, month-over-month comparison, and formula-injection-safe CSV export.
- **Security by Default**: Single-owner authentication with `bcrypt` password hashing, HMAC-SHA256 signed `HttpOnly` session cookies, CSRF protection for all mutating forms & HTMX requests, and SQLite foreign-key/check constraints.
- **PWA & Native App Feel**: Installable Web App Manifest, Service Worker static caching, offline indicator banner, subtle micro-animations, and responsive mobile bottom-nav / desktop sidebar layout.
- **Zero-CGO Single Binary**: Powered by `modernc.org/sqlite` — compiles cleanly without `gcc` and runs as a single lightweight binary.

---

## Tech Stack

| Layer | Technology |
| :--- | :--- |
| Backend | Go 1.23, Chi v5 |
| Server-Side UI | Templ, HTMX 2.0, Custom Soft Pink Design System CSS |
| Database | SQLite (`modernc.org/sqlite`, WAL mode, Foreign Keys) |
| Icons & Font | Local 3D WebP Icons (Thiings), Lucide SVG, Plus Jakarta Sans (WOFF2) |
| Deployment | Docker Compose (multi-stage Alpine image) or standalone Go binary |

---

## Project Structure

```text
finote-money-management/
├── cmd/server/          # Application entrypoint & graceful shutdown
├── internal/
│   ├── account/         # Multi-account CRUD & live balance calculation
│   ├── auth/            # Single-owner auth, bcrypt, signed cookies & CSRF
│   ├── category/        # Expense & income categories ordered by usage
│   ├── dashboard/       # Home summary & cashflow chart aggregation
│   ├── database/        # SQLite connection & idempotent SQL migrations
│   ├── handler/         # Chi HTTP & HTMX handlers
│   ├── model/           # Domain models & Indonesian Rupiah/date formatters
│   ├── report/          # Monthly recap, KPIs & safe CSV export
│   └── transaction/     # Transactional CRUD, validation & unit tests
├── migrations/          # SQLite schema & fictional demo seed data
├── templates/           # Templ layouts, pages & HTMX sheet components
├── static/              # CSS, JS, local font, 3D WebP icons, PWA manifest & SW
├── scripts/             # Safe SQLite online backup & restore scripts
├── docs/screenshots/    # Portfolio screenshots
├── Dockerfile
├── compose.yaml
└── .env.example
```

---

## Quick Start

### 1. Run with Docker Compose

```bash
cp .env.example .env
# Edit .env to set your own OWNER_USERNAME, OWNER_PASSWORD_HASH, and SESSION_SECRET
docker compose up -d --build
```

Open **http://localhost:8080** in your browser.

### 2. Run Locally (Go 1.23 + Templ)

```bash
# Install templ CLI (matching go.mod version)
go install github.com/a-h/templ/cmd/templ@v0.2.778

# Generate templates, run tests, and start server
cp .env.example .env
templ generate
go test ./...
go run ./cmd/server
```

### Generate Production Password Hash

Never store plaintext passwords in production. Generate a `bcrypt` hash and set `OWNER_PASSWORD_HASH` in `.env` (leave `OWNER_PASSWORD` empty):

```bash
go run ./cmd/server -hash-password "your-strong-password"
```

> **Note:** Default `.env.example` credentials (`admin` / `finote123`) and seeded transactions (`Nadia Kirana`) are **100% fictional demo data** for local preview and portfolio purposes.

---

## Backup & Restore (SQLite)

```bash
# Create a safe online gzipped backup in ./backups/ (14-day retention)
./scripts/backup.sh

# Restore from a backup archive
./scripts/restore.sh ./backups/finote_YYYYMMDD_HHMMSS.db.gz
```

---

## License

Released under the [MIT License](LICENSE).
