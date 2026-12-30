package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/go-chi/chi/v5"

	"personal-finance/internal/account"
	"personal-finance/internal/auth"
	"personal-finance/internal/category"
	"personal-finance/internal/dashboard"
	"personal-finance/internal/model"
	"personal-finance/internal/report"
	"personal-finance/internal/transaction"
	"personal-finance/templates/components"
	"personal-finance/templates/pages"
)

type Handler struct {
	Auth         *auth.Manager
	Accounts     *account.Service
	Categories   *category.Service
	Transactions *transaction.Service
	Dashboard    *dashboard.Service
	Reports      *report.Service
}

func (h *Handler) Routes(r chi.Router) {
	// Public routes
	r.Get("/healthz", h.handleHealthz)
	r.Get("/login", h.handleLoginPage)
	r.With(h.Auth.CSRFProtect).Post("/login", h.handleLoginSubmit)
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	// Authenticated routes
	r.Group(func(pr chi.Router) {
		pr.Use(h.Auth.RequireAuth)
		pr.Use(h.Auth.CSRFProtect)

		// Pages
		pr.Get("/", h.handleHome)
		pr.Get("/history", h.handleHistory)
		pr.Get("/wallet", h.handleWallet)
		pr.Get("/summary", h.handleSummary)
		pr.Get("/more", h.handleMore)

		// HTMX Partials
		pr.Get("/partials/chart", h.handleChartPartial)
		pr.Get("/partials/history-list", h.handleHistoryListPartial)

		// Transaction Sheets & Mutations
		pr.Get("/sheets/tx/new", h.handleTxNewSheet)
		pr.Get("/sheets/tx/{id}", h.handleTxDetailSheet)
		pr.Get("/sheets/tx/{id}/edit", h.handleTxEditSheet)
		pr.Post("/transactions", h.handleTxCreate)
		pr.Post("/transactions/{id}", h.handleTxUpdate)
		pr.Delete("/transactions/{id}", h.handleTxDelete)

		// Account Sheets & Mutations
		pr.Get("/sheets/accounts/new", h.handleAccountNewSheet)
		pr.Get("/sheets/accounts/{id}", h.handleAccountEditSheet)
		pr.Post("/accounts", h.handleAccountCreate)
		pr.Post("/accounts/{id}", h.handleAccountUpdate)
		pr.Post("/accounts/{id}/archive", h.handleAccountArchive)

		// Category Sheets & Mutations
		pr.Get("/sheets/categories/new", h.handleCategoryNewSheet)
		pr.Get("/sheets/categories/{id}", h.handleCategoryEditSheet)
		pr.Post("/categories", h.handleCategoryCreate)
		pr.Post("/categories/{id}", h.handleCategoryUpdate)
		pr.Post("/categories/{id}/archive", h.handleCategoryArchive)

		// Reports & Logout
		pr.Get("/reports/export.csv", h.handleExportCSV)
		pr.Post("/logout", h.handleLogout)
	})
}

func (h *Handler) handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (h *Handler) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	if h.Auth.IsAuthenticated(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	tok := h.Auth.EnsureLoginCSRF(w, r)
	render(w, r, http.StatusOK, pages.LoginPage("", tok))
}

func (h *Handler) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	username := r.FormValue("username")
	password := r.FormValue("password")

	if !h.Auth.Login(w, r, username, password) {
		tok := h.Auth.EnsureLoginCSRF(w, r)
		render(w, r, http.StatusUnauthorized, pages.LoginPage("Username atau password salah.", tok))
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	h.Auth.Logout(w, r)
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) handleHome(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	summary, err := h.Dashboard.GetSummary(r.Context(), period)
	if err != nil {
		http.Error(w, "Gagal memuat ringkasan beranda", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, pages.HomePage(summary, auth.CSRFToken(r.Context())))
}

func (h *Handler) handleHistory(w http.ResponseWriter, r *http.Request) {
	filter := parseTxFilter(r)
	txs, err := h.Transactions.List(r.Context(), filter)
	if err != nil {
		http.Error(w, "Gagal memuat riwayat transaksi", http.StatusInternalServerError)
		return
	}
	accounts, err := h.Accounts.List(r.Context(), true)
	if err != nil {
		http.Error(w, "Gagal memuat daftar rekening", http.StatusInternalServerError)
		return
	}
	groups := groupTransactionsByDay(txs)
	render(w, r, http.StatusOK, pages.HistoryPage(groups, accounts, filter, auth.CSRFToken(r.Context())))
}

func (h *Handler) handleWallet(w http.ResponseWriter, r *http.Request) {
	total, err := h.Accounts.TotalActiveBalance(r.Context())
	if err != nil {
		http.Error(w, "Gagal menghitung saldo rekening", http.StatusInternalServerError)
		return
	}
	accounts, err := h.Accounts.List(r.Context(), true)
	if err != nil {
		http.Error(w, "Gagal memuat daftar rekening", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, pages.WalletPage(total, accounts, auth.CSRFToken(r.Context())))
}

func (h *Handler) handleSummary(w http.ResponseWriter, r *http.Request) {
	year := r.URL.Query().Get("year")
	summary, err := h.Reports.GetFinancialSummary(r.Context(), year)
	if err != nil {
		http.Error(w, "Gagal memuat ringkasan keuangan", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, pages.SummaryPage(summary, auth.CSRFToken(r.Context())))
}

func (h *Handler) handleMore(w http.ResponseWriter, r *http.Request) {
	rep, err := h.Reports.GetMonthlyReport(r.Context())
	if err != nil {
		http.Error(w, "Gagal memuat laporan bulanan", http.StatusInternalServerError)
		return
	}
	expCats, err := h.Categories.List(r.Context(), model.CategoryTypeExpense, true)
	if err != nil {
		http.Error(w, "Gagal memuat kategori pengeluaran", http.StatusInternalServerError)
		return
	}
	incCats, err := h.Categories.List(r.Context(), model.CategoryTypeIncome, true)
	if err != nil {
		http.Error(w, "Gagal memuat kategori pemasukan", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, pages.MorePage(rep, expCats, incCats, auth.CSRFToken(r.Context())))
}

func (h *Handler) handleChartPartial(w http.ResponseWriter, r *http.Request) {
	period := r.URL.Query().Get("period")
	bars, err := h.Dashboard.GetChart(r.Context(), period)
	if err != nil {
		http.Error(w, "Gagal memuat grafik", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, components.CashflowChart(bars))
}

func (h *Handler) handleHistoryListPartial(w http.ResponseWriter, r *http.Request) {
	filter := parseTxFilter(r)
	txs, err := h.Transactions.List(r.Context(), filter)
	if err != nil {
		http.Error(w, "Gagal memuat riwayat", http.StatusInternalServerError)
		return
	}
	groups := groupTransactionsByDay(txs)
	render(w, r, http.StatusOK, components.TxHistoryList(groups))
}

func (h *Handler) handleTxNewSheet(w http.ResponseWriter, r *http.Request) {
	presetType := r.URL.Query().Get("type")
	h.renderTxForm(w, r, http.StatusOK, nil, presetType, "")
}

func (h *Handler) handleTxDetailSheet(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID transaksi tidak valid", http.StatusBadRequest)
		return
	}
	tx, err := h.Transactions.GetByID(r.Context(), id)
	if errors.Is(err, transaction.ErrNotFound) {
		http.Error(w, "Transaksi tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Gagal memuat transaksi", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, components.TxDetailSheet(*tx))
}

func (h *Handler) handleTxEditSheet(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID transaksi tidak valid", http.StatusBadRequest)
		return
	}
	tx, err := h.Transactions.GetByID(r.Context(), id)
	if errors.Is(err, transaction.ErrNotFound) {
		http.Error(w, "Transaksi tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Gagal memuat transaksi", http.StatusInternalServerError)
		return
	}
	h.renderTxForm(w, r, http.StatusOK, tx, tx.Type, "")
}

func (h *Handler) handleTxCreate(w http.ResponseWriter, r *http.Request) {
	in, errMsg := parseTxInput(r)
	if errMsg != "" {
		h.renderTxForm(w, r, http.StatusOK, nil, in.Type, errMsg)
		return
	}
	if _, err := h.Transactions.Create(r.Context(), in); err != nil {
		h.renderTxForm(w, r, http.StatusOK, nil, in.Type, translateTxError(err))
		return
	}
	respondMutationOK(w, r, "/", "Tersimpan!", "Transaksi berhasil dicatat")
}

func (h *Handler) handleTxUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID transaksi tidak valid", http.StatusBadRequest)
		return
	}
	existing, err := h.Transactions.GetByID(r.Context(), id)
	if errors.Is(err, transaction.ErrNotFound) {
		http.Error(w, "Transaksi tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Gagal memuat transaksi", http.StatusInternalServerError)
		return
	}

	in, errMsg := parseTxInput(r)
	if errMsg != "" {
		h.renderTxForm(w, r, http.StatusOK, existing, in.Type, errMsg)
		return
	}
	if _, err := h.Transactions.Update(r.Context(), id, in); err != nil {
		h.renderTxForm(w, r, http.StatusOK, existing, in.Type, translateTxError(err))
		return
	}
	respondMutationOK(w, r, "/", "Diperbarui!", "Transaksi berhasil diperbarui")
}

func (h *Handler) handleTxDelete(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID transaksi tidak valid", http.StatusBadRequest)
		return
	}
	if err := h.Transactions.Delete(r.Context(), id); err != nil && !errors.Is(err, transaction.ErrNotFound) {
		http.Error(w, "Gagal menghapus transaksi", http.StatusInternalServerError)
		return
	}
	respondMutationOK(w, r, "/history", "Dihapus", "Transaksi berhasil dihapus")
}

func (h *Handler) handleAccountNewSheet(w http.ResponseWriter, r *http.Request) {
	render(w, r, http.StatusOK, components.AccountFormSheet(nil, ""))
}

func (h *Handler) handleAccountEditSheet(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID rekening tidak valid", http.StatusBadRequest)
		return
	}
	acc, err := h.Accounts.GetByID(r.Context(), id)
	if errors.Is(err, account.ErrNotFound) {
		http.Error(w, "Rekening tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Gagal memuat rekening", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, components.AccountFormSheet(acc, ""))
}

func (h *Handler) handleAccountCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	name := strings.TrimSpace(r.FormValue("name"))
	accType := strings.TrimSpace(r.FormValue("type"))
	opening, err := parseSignedAmount(r.FormValue("opening_balance"))
	if err != nil {
		render(w, r, http.StatusOK, components.AccountFormSheet(&model.Account{Name: name, Type: accType}, "Saldo awal tidak valid."))
		return
	}
	if _, err := h.Accounts.Create(r.Context(), name, accType, opening); err != nil {
		render(w, r, http.StatusOK, components.AccountFormSheet(&model.Account{Name: name, Type: accType, OpeningBalance: opening}, translateAccountError(err)))
		return
	}
	respondMutationOK(w, r, "/wallet", "Tersimpan!", "Rekening berhasil ditambahkan")
}

func (h *Handler) handleAccountUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID rekening tidak valid", http.StatusBadRequest)
		return
	}
	existing, err := h.Accounts.GetByID(r.Context(), id)
	if errors.Is(err, account.ErrNotFound) {
		http.Error(w, "Rekening tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Gagal memuat rekening", http.StatusInternalServerError)
		return
	}

	_ = r.ParseForm()
	name := strings.TrimSpace(r.FormValue("name"))
	accType := strings.TrimSpace(r.FormValue("type"))
	opening, err := parseSignedAmount(r.FormValue("opening_balance"))
	if err != nil {
		render(w, r, http.StatusOK, components.AccountFormSheet(existing, "Saldo awal tidak valid."))
		return
	}
	if err := h.Accounts.Update(r.Context(), id, name, accType, opening); err != nil {
		render(w, r, http.StatusOK, components.AccountFormSheet(existing, translateAccountError(err)))
		return
	}
	respondMutationOK(w, r, "/wallet", "Diperbarui!", "Rekening berhasil diperbarui")
}

func (h *Handler) handleAccountArchive(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID rekening tidak valid", http.StatusBadRequest)
		return
	}
	_ = r.ParseForm()
	archived := r.FormValue("archived") == "1" || r.FormValue("archived") == "true"
	if err := h.Accounts.SetArchived(r.Context(), id, archived); err != nil {
		http.Error(w, "Gagal memperbarui status rekening", http.StatusInternalServerError)
		return
	}
	msg := "Rekening diarsipkan"
	if !archived {
		msg = "Rekening diaktifkan kembali"
	}
	respondMutationOK(w, r, "/wallet", "Berhasil", msg)
}

func (h *Handler) handleCategoryNewSheet(w http.ResponseWriter, r *http.Request) {
	presetType := r.URL.Query().Get("type")
	render(w, r, http.StatusOK, components.CategoryFormSheet(nil, presetType, ""))
}

func (h *Handler) handleCategoryEditSheet(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID kategori tidak valid", http.StatusBadRequest)
		return
	}
	cat, err := h.Categories.GetByID(r.Context(), id)
	if errors.Is(err, category.ErrNotFound) {
		http.Error(w, "Kategori tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Gagal memuat kategori", http.StatusInternalServerError)
		return
	}
	render(w, r, http.StatusOK, components.CategoryFormSheet(cat, cat.Type, ""))
}

func (h *Handler) handleCategoryCreate(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	name := strings.TrimSpace(r.FormValue("name"))
	catType := strings.TrimSpace(r.FormValue("type"))
	iconKey := strings.TrimSpace(r.FormValue("icon_key"))

	if _, err := h.Categories.Create(r.Context(), name, catType, iconKey); err != nil {
		draft := &model.Category{Name: name, Type: catType, IconKey: iconKey}
		render(w, r, http.StatusOK, components.CategoryFormSheet(draft, catType, translateCategoryError(err)))
		return
	}
	respondMutationOK(w, r, "/more", "Tersimpan!", "Kategori berhasil ditambahkan")
}

func (h *Handler) handleCategoryUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID kategori tidak valid", http.StatusBadRequest)
		return
	}
	existing, err := h.Categories.GetByID(r.Context(), id)
	if errors.Is(err, category.ErrNotFound) {
		http.Error(w, "Kategori tidak ditemukan", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "Gagal memuat kategori", http.StatusInternalServerError)
		return
	}

	_ = r.ParseForm()
	name := strings.TrimSpace(r.FormValue("name"))
	iconKey := strings.TrimSpace(r.FormValue("icon_key"))
	if err := h.Categories.Update(r.Context(), id, name, iconKey); err != nil {
		render(w, r, http.StatusOK, components.CategoryFormSheet(existing, existing.Type, translateCategoryError(err)))
		return
	}
	respondMutationOK(w, r, "/more", "Diperbarui!", "Kategori berhasil diperbarui")
}

func (h *Handler) handleCategoryArchive(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		http.Error(w, "ID kategori tidak valid", http.StatusBadRequest)
		return
	}
	_ = r.ParseForm()
	archived := r.FormValue("archived") == "1" || r.FormValue("archived") == "true"
	if err := h.Categories.SetArchived(r.Context(), id, archived); err != nil {
		http.Error(w, "Gagal memperbarui status kategori", http.StatusInternalServerError)
		return
	}
	msg := "Kategori diarsipkan"
	if !archived {
		msg = "Kategori diaktifkan kembali"
	}
	respondMutationOK(w, r, "/more", "Berhasil", msg)
}

func (h *Handler) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	filename := fmt.Sprintf("finote-transaksi-%s.csv", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	if err := h.Reports.WriteCSV(r.Context(), w); err != nil {
		http.Error(w, "Gagal mengekspor CSV", http.StatusInternalServerError)
	}
}

func (h *Handler) renderTxForm(w http.ResponseWriter, r *http.Request, status int, tx *model.Transaction, presetType, errMsg string) {
	accounts, err := h.Accounts.List(r.Context(), false)
	if err != nil {
		http.Error(w, "Gagal memuat rekening", http.StatusInternalServerError)
		return
	}
	expCats, err := h.Categories.List(r.Context(), model.CategoryTypeExpense, false)
	if err != nil {
		http.Error(w, "Gagal memuat kategori pengeluaran", http.StatusInternalServerError)
		return
	}
	incCats, err := h.Categories.List(r.Context(), model.CategoryTypeIncome, false)
	if err != nil {
		http.Error(w, "Gagal memuat kategori pemasukan", http.StatusInternalServerError)
		return
	}
	render(w, r, status, components.TxFormSheet(tx, presetType, accounts, expCats, incCats, errMsg))
}

func render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = c.Render(r.Context(), w)
}

func respondMutationOK(w http.ResponseWriter, r *http.Request, fallbackURL, title, sub string) {
	if r.Header.Get("HX-Request") == "true" {
		payload, _ := json.Marshal(map[string]any{
			"finote:done": map[string]string{
				"title": title,
				"sub":   sub,
			},
		})
		w.Header().Set("HX-Trigger", string(payload))
		w.Header().Set("HX-Refresh", "true")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, fallbackURL, http.StatusSeeOther)
}

func parseIDParam(r *http.Request, key string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, key), 10, 64)
}

func parseTxFilter(r *http.Request) transaction.Filter {
	q := r.URL.Query()
	var accID int64
	if raw := strings.TrimSpace(q.Get("account_id")); raw != "" {
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
			accID = id
		}
	}
	return transaction.Filter{
		Query:     strings.TrimSpace(q.Get("q")),
		Period:    strings.TrimSpace(q.Get("period")),
		Type:      strings.TrimSpace(q.Get("type")),
		AccountID: accID,
	}
}

func parseTxInput(r *http.Request) (transaction.Input, string) {
	_ = r.ParseForm()
	txType := strings.TrimSpace(r.FormValue("type"))
	if txType == "" {
		txType = model.TxTypeExpense
	}

	amount, err := parsePositiveAmount(r.FormValue("amount"))
	if err != nil {
		return transaction.Input{Type: txType}, "Nominal harus lebih besar dari Rp0."
	}

	accID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("account_id")), 10, 64)
	if err != nil || accID <= 0 {
		return transaction.Input{Type: txType}, "Pilih rekening terlebih dahulu."
	}

	txDate := strings.TrimSpace(r.FormValue("transaction_date"))
	if txDate == "" {
		txDate = time.Now().Format("2006-01-02")
	}

	in := transaction.Input{
		Type:            txType,
		AccountID:       accID,
		Amount:          amount,
		TransactionDate: txDate,
		Description:     strings.TrimSpace(r.FormValue("description")),
	}

	if txType == model.TxTypeTransfer {
		destID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("destination_account_id")), 10, 64)
		if err != nil || destID <= 0 {
			return in, "Pilih rekening tujuan untuk transfer."
		}
		in.DestinationAccountID = &destID
	} else {
		catID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("category_id")), 10, 64)
		if err != nil || catID <= 0 {
			return in, "Pilih kategori terlebih dahulu."
		}
		in.CategoryID = &catID
	}

	return in, ""
}

func parsePositiveAmount(raw string) (int64, error) {
	v, err := parseSignedAmount(raw)
	if err != nil || v <= 0 {
		return 0, errors.New("invalid positive amount")
	}
	return v, nil
}

func parseSignedAmount(raw string) (int64, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return 0, nil
	}
	cleaned = strings.TrimPrefix(cleaned, "Rp")
	cleaned = strings.TrimPrefix(cleaned, "rp")
	cleaned = strings.ReplaceAll(cleaned, ".", "")
	cleaned = strings.ReplaceAll(cleaned, ",", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	return strconv.ParseInt(cleaned, 10, 64)
}

func groupTransactionsByDay(txs []model.Transaction) []components.DayGroup {
	if len(txs) == 0 {
		return nil
	}
	now := time.Now()
	groups := make([]components.DayGroup, 0)
	indexByDate := make(map[string]int)

	for _, tx := range txs {
		idx, ok := indexByDate[tx.TransactionDate]
		if !ok {
			idx = len(groups)
			indexByDate[tx.TransactionDate] = idx
			groups = append(groups, components.DayGroup{
				Label: model.FormatDayGroupID(tx.TransactionDate, now),
			})
		}
		groups[idx].Items = append(groups[idx].Items, tx)
		switch tx.Type {
		case model.TxTypeIncome:
			groups[idx].Net += tx.Amount
		case model.TxTypeExpense:
			groups[idx].Net -= tx.Amount
		}
	}
	return groups
}

func translateTxError(err error) string {
	switch {
	case errors.Is(err, transaction.ErrInvalidAmount):
		return "Nominal harus lebih besar dari Rp0."
	case errors.Is(err, transaction.ErrInvalidDate):
		return "Format tanggal tidak valid."
	case errors.Is(err, transaction.ErrSameAccount):
		return "Rekening asal dan tujuan harus berbeda."
	case errors.Is(err, transaction.ErrMissingDestination):
		return "Pilih rekening tujuan untuk transfer."
	case errors.Is(err, transaction.ErrMissingCategory), errors.Is(err, transaction.ErrInvalidCategory):
		return "Pilih kategori yang sesuai."
	case errors.Is(err, transaction.ErrInvalidAccount):
		return "Rekening tidak ditemukan atau sedang diarsipkan."
	default:
		return "Gagal menyimpan transaksi. Periksa kembali isianmu."
	}
}

func translateAccountError(err error) string {
	switch {
	case errors.Is(err, account.ErrInvalidName):
		return "Nama rekening wajib diisi."
	case errors.Is(err, account.ErrInvalidType):
		return "Jenis rekening tidak valid."
	default:
		return "Gagal menyimpan rekening."
	}
}

func translateCategoryError(err error) string {
	switch {
	case errors.Is(err, category.ErrInvalidName):
		return "Nama kategori wajib diisi."
	case errors.Is(err, category.ErrInvalidIcon):
		return "Ikon kategori tidak valid."
	default:
		return "Gagal menyimpan kategori."
	}
}
