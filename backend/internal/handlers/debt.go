package handlers

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type debtOut struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	Person     string  `json:"person"`
	Amount     int     `json:"amount"`
	PaidAmount int     `json:"paidAmount"`
	Remaining  int     `json:"remaining"`
	Date       string  `json:"date"`
	Due        *string `json:"due"`
	Note       string  `json:"note"`
	Category   string  `json:"category"`
	Settled    bool    `json:"settled"`
}

func paidAmount(db *gorm.DB, debtID string) (int, error) {
	var total int64
	err := db.Model(&models.Payment{}).Select("COALESCE(SUM(amount), 0)").Where("debt_id = ?", debtID).Scan(&total).Error
	return int(total), err
}

// debtRow is a debt plus what has been paid against it, read in one query.
type debtRow struct {
	ID       string
	Kind     string
	Person   string
	Amount   int
	Date     time.Time
	Due      *time.Time
	Note     string
	Category string
	Settled  bool
	Paid     int
}

// paidJoin adds each debt's payment total as p.paid (uses idx_payments_debt).
const paidJoin = `LEFT JOIN LATERAL (SELECT SUM(amount) AS paid FROM payments WHERE payments.debt_id = debts.id) p ON true`

// debtsWithPaid selects debts with their payment totals joined on, so a list
// of any length costs one query.
func debtsWithPaid(db *gorm.DB) *gorm.DB {
	return db.Table("debts").
		Select(`debts.id, debts.kind, debts.person, debts.amount, debts.date, debts.due,
			debts.note, debts.category, debts.settled, COALESCE(p.paid, 0) AS paid`).
		Joins(paidJoin)
}

func toDebtOut(d debtRow) debtOut {
	return debtOut{
		ID: d.ID, Kind: d.Kind, Person: d.Person,
		Amount: d.Amount, PaidAmount: d.Paid, Remaining: d.Amount - d.Paid,
		Date: fmtDate(d.Date), Due: fmtDatePtr(d.Due), Note: d.Note, Category: d.Category, Settled: d.Settled,
	}
}

func toDebtOuts(rows []debtRow) []debtOut {
	out := make([]debtOut, len(rows))
	for i, d := range rows {
		out[i] = toDebtOut(d)
	}
	return out
}

// listDebts runs q (debtsWithPaid plus filters) and writes the result.
func listDebts(c *gin.Context, q *gorm.DB) {
	var rows []debtRow
	if dbErr(c, q.Scan(&rows).Error) {
		return
	}
	c.JSON(http.StatusOK, toDebtOuts(rows))
}

// ── Debt Categories ───────────────────────────────────────────────────────────

var createDebtCategory, _, deleteDebtCategory = categoryHandlers("debt")

func ListDebtCategories(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cats := []models.DebtCategory{}
		if listCategories(c, db, "debt", &cats) {
			c.JSON(http.StatusOK, cats)
		}
	}
}

func CreateDebtCategory(db *gorm.DB) gin.HandlerFunc { return createDebtCategory(db) }
func DeleteDebtCategory(db *gorm.DB) gin.HandlerFunc { return deleteDebtCategory(db) }

// ── Aggregate endpoints — registered BEFORE /:id ──────────────────────────────

func DebtSummary(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var groups []struct {
			Kind    string
			Settled bool
			Amount  int64
			Paid    int64
			N       int
		}
		err := db.Table("debts").
			Select("debts.kind, debts.settled, SUM(debts.amount) AS amount, SUM(COALESCE(p.paid, 0)) AS paid, COUNT(*) AS n").
			Joins(paidJoin).
			Where("debts.user_id = ?", currentUser(c).ID).
			Group("debts.kind, debts.settled").
			Scan(&groups).Error
		if dbErr(c, err) {
			return
		}

		var totalLent, totalBorrowed, totalLentPaid, totalBorrowedPaid, open, settled int
		for _, g := range groups {
			if g.Kind == "lent" {
				totalLent += int(g.Amount)
				totalLentPaid += int(g.Paid)
			} else {
				totalBorrowed += int(g.Amount)
				totalBorrowedPaid += int(g.Paid)
			}
			if g.Settled {
				settled += g.N
			} else {
				open += g.N
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"totalLent": totalLent, "totalBorrowed": totalBorrowed,
			"totalLentPaid": totalLentPaid, "totalBorrowedPaid": totalBorrowedPaid,
			"netOwed":   (totalLent - totalLentPaid) - (totalBorrowed - totalBorrowedPaid),
			"openCount": open, "settledCount": settled,
		})
	}
}

// "Today" for the due-date filters is the server's calendar date, passed as a
// YYYY-MM-DD string and cast to date. `due` is a date column, so comparing
// whole dates keeps a debt due today in "upcoming" and out of "overdue" without
// relying on how the driver encodes a time.Time parameter.

func DebtUpcoming(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		today := time.Now()
		listDebts(c, debtsWithPaid(db).
			Where("debts.user_id = ? AND debts.settled = false AND debts.due >= ?::date AND debts.due <= ?::date",
				currentUser(c).ID, fmtDate(today), fmtDate(today.AddDate(0, 0, 7))).
			Order("debts.due ASC, debts.id"))
	}
}

func DebtOverdue(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		listDebts(c, debtsWithPaid(db).
			Where("debts.user_id = ? AND debts.settled = false AND debts.due < ?::date", currentUser(c).ID, fmtDate(time.Now())).
			Order("debts.due ASC, debts.id"))
	}
}

// ── Debt CRUD ─────────────────────────────────────────────────────────────────

// debtCursor: newest first, (date DESC, id DESC).
var debtCursor = cursorSpec{n: 2}

func ListDebts(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		pg, ok := parsePage(c, debtCursor)
		if !ok {
			return
		}
		q := debtsWithPaid(db).Where("debts.user_id = ?", currentUser(c).ID)
		if kind := c.Query("kind"); kind != "" {
			q = q.Where("debts.kind = ?", kind)
		}
		if k := pg.after; k != nil {
			if _, err := parseDate(k[0]); err != nil {
				validationErr(c, "cursor is not valid")
				return
			}
			q = q.Where("(debts.date, debts.id) < (?::date, ?)", k[0], k[1])
		}
		var rows []debtRow
		if dbErr(c, q.Order("debts.date DESC, debts.id DESC").Limit(pg.limit+1).Scan(&rows).Error) {
			return
		}
		rows = setNextCursor(c, pg, rows, func(d debtRow) []string { return []string{fmtDate(d.Date), d.ID} })
		c.JSON(http.StatusOK, toDebtOuts(rows))
	}
}

func CreateDebt(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Kind     string  `json:"kind" binding:"required,oneof=lent borrowed"`
			Person   string  `json:"person" binding:"required"`
			Amount   int     `json:"amount" binding:"required"`
			Due      *string `json:"due"`
			Note     string  `json:"note"`
			Category string  `json:"category"`
		}
		if !bindJSON(c, &body) {
			return
		}
		person, msg := cleanName("person", body.Person, 80)
		if msg != "" {
			validationErr(c, msg)
			return
		}
		if body.Amount <= 0 {
			validationErr(c, "Amount must be greater than zero")
			return
		}
		d := models.Debt{
			UserID: currentUser(c).ID, Kind: body.Kind, Person: person, Amount: body.Amount,
			Note: strings.TrimSpace(body.Note), Category: strings.TrimSpace(body.Category),
		}
		if body.Due != nil && *body.Due != "" {
			due, err := parseDate(*body.Due)
			if err != nil {
				validationErr(c, "Invalid due date format")
				return
			}
			d.Due = &due
		}
		if dbErr(c, db.Create(&d).Error) {
			return
		}
		respondDebt(c, db, http.StatusCreated, d)
	}
}

func GetDebt(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var d models.Debt
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&d).Error != nil {
			notFound(c, "Debt")
			return
		}
		respondDebt(c, db, http.StatusOK, d)
	}
}

// errAmountBelowPaid is returned when an edit would make a debt smaller than
// what has already been paid against it.
var errAmountBelowPaid = errors.New("amount below paid")

// lockDebt loads the caller's debt with a row lock, serialising concurrent
// payments and edits on the same debt for the rest of tx.
func lockDebt(tx *gorm.DB, id, uid string) (models.Debt, error) {
	var d models.Debt
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ?", id, uid).First(&d).Error
	return d, err
}

func UpdateDebt(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Kind     *string `json:"kind"`
			Person   *string `json:"person"`
			Amount   *int    `json:"amount"`
			Due      *string `json:"due"`
			Note     *string `json:"note"`
			Category *string `json:"category"`
			Settled  *bool   `json:"settled"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Kind != nil && *body.Kind != "lent" && *body.Kind != "borrowed" {
			validationErr(c, "Kind must be lent or borrowed")
			return
		}
		if body.Amount != nil && *body.Amount <= 0 {
			validationErr(c, "Amount must be greater than zero")
			return
		}
		var person string
		if body.Person != nil {
			var msg string
			if person, msg = cleanName("person", *body.Person, 80); msg != "" {
				validationErr(c, msg)
				return
			}
		}
		var due *time.Time
		if body.Due != nil && *body.Due != "" {
			d, err := parseDate(*body.Due)
			if err != nil {
				validationErr(c, "Invalid due date format")
				return
			}
			due = &d
		}

		var d models.Debt
		err := db.Transaction(func(tx *gorm.DB) error {
			var err error
			if d, err = lockDebt(tx, c.Param("id"), currentUser(c).ID); err != nil {
				return err
			}
			if body.Kind != nil {
				d.Kind = *body.Kind
			}
			if body.Person != nil {
				d.Person = person
			}
			if body.Amount != nil {
				paid, err := paidAmount(tx, d.ID)
				if err != nil {
					return err
				}
				if *body.Amount < paid {
					return errAmountBelowPaid
				}
				d.Amount = *body.Amount
			}
			if body.Due != nil {
				d.Due = due // "" clears the due date
			}
			if body.Note != nil {
				d.Note = strings.TrimSpace(*body.Note)
			}
			if body.Category != nil {
				d.Category = strings.TrimSpace(*body.Category)
			}
			if body.Settled != nil {
				d.Settled = *body.Settled
			}
			return tx.Save(&d).Error
		})
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			notFound(c, "Debt")
		case errors.Is(err, errAmountBelowPaid):
			validationErr(c, "Amount cannot be less than what's already been paid")
		case dbErr(c, err):
		default:
			respondDebt(c, db, http.StatusOK, d)
		}
	}
}

func DeleteDebt(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var d models.Debt
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&d).Error != nil {
			notFound(c, "Debt")
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("debt_id = ?", d.ID).Delete(&models.Payment{}).Error; err != nil {
				return err
			}
			return tx.Delete(&d).Error
		})
		if err != nil {
			errResp(c, http.StatusInternalServerError, "delete_failed", "Could not delete IOU")
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// ── Payments ──────────────────────────────────────────────────────────────────

type paymentOut struct {
	ID     string `json:"id"`
	Amount int    `json:"amount"`
	Date   string `json:"date"`
	Note   string `json:"note"`
}

func toPaymentOut(p models.Payment) paymentOut {
	return paymentOut{ID: p.ID, Amount: p.Amount, Date: fmtDate(p.Date), Note: p.Note}
}

var errOverpay = errors.New("payment exceeds remaining")

// AddPayment records a payment against a debt and settles it when fully
// paid. The debt row is locked for the whole check-and-insert, so concurrent
// payments cannot together exceed the remaining amount.
func AddPayment(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Amount int    `json:"amount" binding:"required"`
			Note   string `json:"note"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Amount <= 0 {
			validationErr(c, "Amount must be greater than zero")
			return
		}
		p := models.Payment{Amount: body.Amount, Note: strings.TrimSpace(body.Note)}
		err := db.Transaction(func(tx *gorm.DB) error {
			d, err := lockDebt(tx, c.Param("id"), currentUser(c).ID)
			if err != nil {
				return err
			}
			paid, err := paidAmount(tx, d.ID)
			if err != nil {
				return err
			}
			remaining := d.Amount - paid
			if body.Amount > remaining {
				return errOverpay
			}
			p.DebtID = d.ID
			if err := tx.Create(&p).Error; err != nil {
				return err
			}
			if body.Amount == remaining && !d.Settled {
				return tx.Model(&d).Update("settled", true).Error
			}
			return nil
		})
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			notFound(c, "Debt")
		case errors.Is(err, errOverpay):
			validationErr(c, "Payment exceeds remaining amount")
		case dbErr(c, err):
		default:
			c.JSON(http.StatusCreated, toPaymentOut(p))
		}
	}
}

func ListPayments(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var d models.Debt
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&d).Error != nil {
			notFound(c, "Debt")
			return
		}
		var payments []models.Payment
		if dbErr(c, db.Where("debt_id = ?", d.ID).Order("date asc").Find(&payments).Error) {
			return
		}
		out := make([]paymentOut, len(payments))
		for i, p := range payments {
			out[i] = toPaymentOut(p)
		}
		c.JSON(http.StatusOK, out)
	}
}

// DeletePayment removes a payment and reopens the debt if it is no longer
// fully paid, under the same row lock as AddPayment.
func DeletePayment(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		err := db.Transaction(func(tx *gorm.DB) error {
			d, err := lockDebt(tx, c.Param("id"), currentUser(c).ID)
			if err != nil {
				return err
			}
			res := tx.Where("id = ? AND debt_id = ?", c.Param("paymentId"), d.ID).Delete(&models.Payment{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return errPaymentNotFound
			}
			paid, err := paidAmount(tx, d.ID)
			if err != nil {
				return err
			}
			if d.Settled && paid < d.Amount {
				return tx.Model(&d).Update("settled", false).Error
			}
			return nil
		})
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			notFound(c, "Debt")
		case errors.Is(err, errPaymentNotFound):
			notFound(c, "Payment")
		case dbErr(c, err):
		default:
			c.Status(http.StatusNoContent)
		}
	}
}

var errPaymentNotFound = errors.New("payment not found")

func respondDebt(c *gin.Context, db *gorm.DB, status int, d models.Debt) {
	var row debtRow
	if dbErr(c, debtsWithPaid(db).Where("debts.id = ?", d.ID).Limit(1).Scan(&row).Error) {
		return
	}
	c.JSON(status, toDebtOut(row))
}
