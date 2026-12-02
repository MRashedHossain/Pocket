package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ── Expense Categories ────────────────────────────────────────────────────────

var _, _, deleteExpenseCategory = categoryHandlers("expense")

func ListExpenseCategories(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cats := []models.ExpenseCategory{}
		if listCategories(c, db, "expense", &cats) {
			c.JSON(http.StatusOK, cats)
		}
	}
}

// CreateExpenseCategory accepts an optional legacy `limit` besides the name.
func CreateExpenseCategory(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name  string `json:"name" binding:"required"`
			Limit int    `json:"limit"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Limit < 0 {
			validationErr(c, "limit cannot be negative")
			return
		}
		id, _, ok := createCategory(c, db, categoryKinds["expense"], body.Name)
		if !ok {
			return
		}
		var cat models.ExpenseCategory
		if dbErr(c, db.Model(&models.ExpenseCategory{}).Where("id = ?", id).Update("limit", body.Limit).Error) ||
			dbErr(c, db.First(&cat, "id = ?", id).Error) {
			return
		}
		c.JSON(http.StatusCreated, cat)
	}
}

// UpdateExpenseCategory renames the category (cascading to expenses and
// budgets) and/or sets its legacy `limit`.
func UpdateExpenseCategory(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name  *string `json:"name"`
			Limit *int    `json:"limit"`
		}
		if !bindJSON(c, &body) {
			return
		}
		uid, id := currentUser(c).ID, c.Param("id")
		var cat models.ExpenseCategory
		if err := db.Where("id = ? AND user_id = ?", id, uid).First(&cat).Error; err != nil {
			notFound(c, "Category")
			return
		}
		if body.Limit != nil {
			if *body.Limit < 0 {
				validationErr(c, "limit cannot be negative")
				return
			}
			if dbErr(c, db.Model(&cat).Update("limit", *body.Limit).Error) {
				return
			}
		}
		if body.Name != nil {
			name, ok := renameCategory(c, db, categoryKinds["expense"], id, *body.Name)
			if !ok {
				return
			}
			cat.Name = name
		}
		c.JSON(http.StatusOK, cat)
	}
}

func DeleteExpenseCategory(db *gorm.DB) gin.HandlerFunc { return deleteExpenseCategory(db) }

// ── Expenses ──────────────────────────────────────────────────────────────────

type expenseOut struct {
	ID       string  `json:"id"`
	Date     string  `json:"date"`
	Category string  `json:"category"`
	Amount   int     `json:"amount"`
	Note     string  `json:"note"`
	Method   *string `json:"method"`
}

func toExpenseOut(e models.Expense) expenseOut {
	var method *string
	if e.Method != "" {
		method = &e.Method
	}
	return expenseOut{ID: e.ID, Date: fmtDate(e.Date), Category: e.Category, Amount: e.Amount, Note: e.Note, Method: method}
}

// windowFilter narrows q to ?date=YYYY-MM-DD or ?month=YYYY-MM when given.
// It returns false (after writing a 400) when a supplied value is malformed.
func windowFilter(c *gin.Context, q *gorm.DB) (*gorm.DB, bool) {
	if day := c.Query("date"); day != "" {
		w, ok := dayWindow(day)
		if !ok {
			validationErr(c, "date must be YYYY-MM-DD")
			return q, false
		}
		return q.Where("date >= ? AND date < ?", w.Start, w.End), true
	}
	if month := c.Query("month"); month != "" {
		w, ok := monthWindow(month)
		if !ok {
			validationErr(c, "month must be YYYY-MM")
			return q, false
		}
		return q.Where("date >= ? AND date < ?", w.Start, w.End), true
	}
	return q, true
}

func ListExpenses(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		q, ok := windowFilter(c, db.Where("user_id = ?", currentUser(c).ID))
		if !ok {
			return
		}
		var expenses []models.Expense
		if dbErr(c, q.Order("date desc").Find(&expenses).Error) {
			return
		}
		out := make([]expenseOut, len(expenses))
		for i, e := range expenses {
			out[i] = toExpenseOut(e)
		}
		c.JSON(http.StatusOK, out)
	}
}

// entryFields validates the fields shared by expenses and income. Pointers
// that are nil (not sent) are left alone so the same check serves PATCH.
type entryFields struct {
	Date     *string `json:"date"`
	Category *string `json:"category"`
	Amount   *int    `json:"amount"`
	Note     *string `json:"note"`
}

const maxNote = 200

func (f entryFields) apply(date *time.Time, category *string, amount *int, note *string) string {
	if f.Date != nil {
		d, err := parseDate(*f.Date)
		if err != nil {
			return "date must be YYYY-MM-DD"
		}
		*date = d
	}
	if f.Category != nil {
		name, msg := cleanName("category", *f.Category, maxCategoryName)
		if msg != "" {
			return msg
		}
		*category = name
	}
	if f.Amount != nil {
		if *f.Amount <= 0 {
			return "Amount must be greater than zero"
		}
		*amount = *f.Amount
	}
	if f.Note != nil {
		n := strings.TrimSpace(*f.Note)
		if len([]rune(n)) > maxNote {
			return "note must be at most 200 characters"
		}
		*note = n
	}
	return ""
}

func (f entryFields) requireAll() string {
	switch {
	case f.Date == nil:
		return "date is required"
	case f.Category == nil:
		return "category is required"
	case f.Amount == nil:
		return "amount is required"
	}
	return ""
}

func CreateExpense(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			entryFields
			Method string `json:"method"`
		}
		if !bindJSON(c, &body) {
			return
		}
		e := models.Expense{UserID: currentUser(c).ID, Method: strings.TrimSpace(body.Method)}
		if msg := body.requireAll(); msg != "" {
			validationErr(c, msg)
			return
		}
		if msg := body.apply(&e.Date, &e.Category, &e.Amount, &e.Note); msg != "" {
			validationErr(c, msg)
			return
		}
		if dbErr(c, db.Create(&e).Error) {
			return
		}
		alertBudget(c, db, e)
		c.JSON(http.StatusCreated, toExpenseOut(e))
	}
}

func GetExpense(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var e models.Expense
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&e).Error != nil {
			notFound(c, "Expense")
			return
		}
		c.JSON(http.StatusOK, toExpenseOut(e))
	}
}

func UpdateExpense(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var e models.Expense
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&e).Error != nil {
			notFound(c, "Expense")
			return
		}
		var body struct {
			entryFields
			Method *string `json:"method"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if msg := body.apply(&e.Date, &e.Category, &e.Amount, &e.Note); msg != "" {
			validationErr(c, msg)
			return
		}
		if body.Method != nil {
			e.Method = strings.TrimSpace(*body.Method)
		}
		if dbErr(c, db.Save(&e).Error) {
			return
		}
		alertBudget(c, db, e)
		c.JSON(http.StatusOK, toExpenseOut(e))
	}
}

func DeleteExpense(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var e models.Expense
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&e).Error != nil {
			notFound(c, "Expense")
			return
		}
		if dbErr(c, db.Delete(&e).Error) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}
