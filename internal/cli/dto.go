package cli

import (
	"strings"

	ynab "github.com/kevinburke/ynab-go"

	"github.com/linell/ynab-cli/internal/output"
)

type transactionDTO struct {
	ID                string `json:"id"`
	Date              string `json:"date"`
	AccountID         string `json:"account_id"`
	AccountName       string `json:"account_name"`
	PayeeName         string `json:"payee_name,omitempty"`
	CategoryID        string `json:"category_id,omitempty"`
	CategoryName      string `json:"category_name,omitempty"`
	Memo              string `json:"memo,omitempty"`
	Amount            int64  `json:"amount"`
	AmountDisplay     string `json:"amount_display"`
	Cleared           string `json:"cleared"`
	Approved          bool   `json:"approved"`
	TransferAccountID string `json:"transfer_account_id,omitempty"`
}

func newTransactionDTO(t *ynab.Transaction) transactionDTO {
	d := transactionDTO{
		ID:            t.ID,
		Date:          t.Date.String(),
		AccountID:     t.AccountID,
		AccountName:   t.AccountName,
		PayeeName:     t.PayeeName,
		Memo:          t.Memo,
		Amount:        t.Amount,
		AmountDisplay: output.FormatMoney(t.Amount),
		Cleared:       string(t.Cleared),
		Approved:      t.Approved,
	}
	if t.CategoryID.Valid {
		d.CategoryID = t.CategoryID.String
	}
	if t.CategoryName.Valid {
		d.CategoryName = t.CategoryName.String
	}
	if t.TransferAccountID.Valid {
		d.TransferAccountID = t.TransferAccountID.String
	}
	return d
}

// The DTO types below define the CLI's stable JSON output contract with
// consistent snake_case keys. We map the upstream library structs (which tag
// only some fields, producing mixed-case JSON) into these before rendering.
// Monetary values are emitted as integer milliunits (1000 = 1.00), YNAB's
// canonical unit, alongside a preformatted *_display string for humans.

type budgetDTO struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	FirstMonth     string `json:"first_month"`
	LastMonth      string `json:"last_month"`
	LastModifiedOn string `json:"last_modified_on"`
}

func newBudgetDTO(p *ynab.Plan) budgetDTO {
	return budgetDTO{
		ID:             p.ID,
		Name:           p.Name,
		FirstMonth:     p.FirstMonth,
		LastMonth:      p.LastMonth,
		LastModifiedOn: p.LastModifiedOn,
	}
}

type accountDTO struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Type             string `json:"type"`
	OnBudget         bool   `json:"on_budget"`
	Closed           bool   `json:"closed"`
	Balance          int64  `json:"balance"`
	BalanceDisplay   string `json:"balance_display"`
	ClearedBalance   int64  `json:"cleared_balance"`
	UnclearedBalance int64  `json:"uncleared_balance"`
	Note             string `json:"note,omitempty"`
}

func newAccountDTO(a *ynab.Account) accountDTO {
	return accountDTO{
		ID:               a.ID,
		Name:             a.Name,
		Type:             a.Type,
		OnBudget:         a.OnBudget,
		Closed:           a.Closed,
		Balance:          a.Balance,
		BalanceDisplay:   output.FormatMoney(a.Balance),
		ClearedBalance:   a.ClearedBalance,
		UnclearedBalance: a.UnclearedBalance,
		Note:             a.Note,
	}
}

type categoryGroupDTO struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Hidden     bool          `json:"hidden"`
	Categories []categoryDTO `json:"categories"`
}

type categoryDTO struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	GroupID         string `json:"category_group_id"`
	Hidden          bool   `json:"hidden"`
	Budgeted        int64  `json:"budgeted"`
	BudgetedDisplay string `json:"budgeted_display"`
	Activity        int64  `json:"activity"`
	ActivityDisplay string `json:"activity_display"`
	Balance         int64  `json:"balance"`
	BalanceDisplay  string `json:"balance_display"`
	Note            string `json:"note,omitempty"`
}

func newCategoryDTO(c *ynab.Category) categoryDTO {
	return categoryDTO{
		ID:              c.ID,
		Name:            c.Name,
		GroupID:         c.CategoryGroupID,
		Hidden:          c.Hidden,
		Budgeted:        c.Budgeted,
		BudgetedDisplay: output.FormatMoney(c.Budgeted),
		Activity:        c.Activity,
		ActivityDisplay: output.FormatMoney(c.Activity),
		Balance:         c.Balance,
		BalanceDisplay:  output.FormatMoney(c.Balance),
		Note:            c.Note,
	}
}

type monthDTO struct {
	Month               string `json:"month"`
	Income              int64  `json:"income"`
	IncomeDisplay       string `json:"income_display"`
	Budgeted            int64  `json:"budgeted"`
	BudgetedDisplay     string `json:"budgeted_display"`
	Activity            int64  `json:"activity"`
	ActivityDisplay     string `json:"activity_display"`
	ToBeBudgeted        int64  `json:"to_be_budgeted"`
	ToBeBudgetedDisplay string `json:"to_be_budgeted_display"`
	AgeOfMoney          int    `json:"age_of_money"`
	Note                string `json:"note,omitempty"`
}

func newMonthSummaryDTO(m *ynab.MonthSummary) monthDTO {
	age := 0
	if m.AgeOfMoney != nil {
		age = *m.AgeOfMoney
	}
	return monthDTO{
		Month:               m.Month,
		Income:              m.Income,
		IncomeDisplay:       output.FormatMoney(m.Income),
		Budgeted:            m.Budgeted,
		BudgetedDisplay:     output.FormatMoney(m.Budgeted),
		Activity:            m.Activity,
		ActivityDisplay:     output.FormatMoney(m.Activity),
		ToBeBudgeted:        m.ToBeBudgeted,
		ToBeBudgetedDisplay: output.FormatMoney(m.ToBeBudgeted),
		AgeOfMoney:          age,
		Note:                m.Note,
	}
}

func newMonthDetailDTO(m *ynab.MonthDetail) monthDTO {
	return monthDTO{
		Month:               m.Month,
		Income:              m.Income,
		IncomeDisplay:       output.FormatMoney(m.Income),
		Budgeted:            m.Budgeted,
		BudgetedDisplay:     output.FormatMoney(m.Budgeted),
		Activity:            m.Activity,
		ActivityDisplay:     output.FormatMoney(m.Activity),
		ToBeBudgeted:        m.ToBeBudget,
		ToBeBudgetedDisplay: output.FormatMoney(m.ToBeBudget),
		AgeOfMoney:          m.AgeOfMoney,
		Note:                m.Note,
	}
}

// accountTypeLabel humanizes YNAB's camelCase account type enum for display,
// e.g. "creditCard" -> "Credit Card". Unknown values are returned unchanged.
func accountTypeLabel(t string) string {
	switch t {
	case "checking":
		return "Checking"
	case "savings":
		return "Savings"
	case "cash":
		return "Cash"
	case "creditCard":
		return "Credit Card"
	case "lineOfCredit":
		return "Line of Credit"
	case "otherAsset":
		return "Other Asset"
	case "otherLiability":
		return "Other Liability"
	case "mortgage":
		return "Mortgage"
	case "autoLoan":
		return "Auto Loan"
	case "studentLoan":
		return "Student Loan"
	case "personalLoan":
		return "Personal Loan"
	case "medicalDebt":
		return "Medical Debt"
	case "otherDebt":
		return "Other Debt"
	default:
		return t
	}
}

// monthLabel trims a YNAB month date (first-of-month, e.g. "2026-02-01") to
// "2026-02" for display.
func monthLabel(s string) string {
	if i := strings.LastIndex(s, "-"); i == 7 {
		return s[:i]
	}
	return s
}
