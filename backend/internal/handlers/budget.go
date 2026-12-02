package handlers

import (
	"net/http"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type budgetOut struct {
	ID        string `json:"id"`
	Category  string `json:"category"`
	Month     string `json:"month"`
	Limit     int    `json:"limit"`
	Spent     int    `json:"spent"`
	Remaining int    `json:"remaining"`
	OverLimit bool   `json:"overLimit"`
}

// budgetSpent returns, for each budget, what the user spent in its category
// during its month, in one grouped query whatever the number of budgets. The
// month is turned into a [first day, next month) range on expenses.date so
// the (user_id, date) index is usable; nothing is computed per expense row.
func budgetSpent(db *gorm.DB, budgets []models.Budget) (map[string]int, error) {
	spent := make(map[string]int, len(budgets))
	if len(budgets) == 0 {
		return spent, nil
	}
	ids := make([]string, len(budgets))
	for i, b := range budgets {
		ids[i] = b.ID
	}
	var rows []struct {
		ID    string
		Spent int64
	}
	err := db.Table("budgets AS b").
		Select("b.id, COALESCE(SUM(e.amount), 0) AS spent").
		Joins(`LEFT JOIN expenses e ON e.user_id = b.user_id AND e.category = b.category
			AND e.date >= to_date(b.month, 'YYYY-MM')
			AND e.date < (to_date(b.month, 'YYYY-MM') + INTERVAL '1 month')::date`).
		Where("b.id IN ?", ids).
		Group("b.id").
		Scan(&rows).Error
	for _, r := range rows {
		spent[r.ID] = int(r.Spent)
	}
	return spent, err
}

func toBudgetOut(b models.Budget, spent int) budgetOut {
	return budgetOut{
		ID: b.ID, Category: b.Category, Month: b.Month, Limit: b.Limit,
		Spent: spent, Remaining: b.Limit - spent, OverLimit: spent > b.Limit,
	}
}

// enrichBudgets pairs each budget with its spending (one query in total).
func enrichBudgets(db *gorm.DB, budgets []models.Budget) ([]budgetOut, error) {
	spent, err := budgetSpent(db, budgets)
	out := make([]budgetOut, len(budgets))
	for i, b := range budgets {
		out[i] = toBudgetOut(b, spent[b.ID])
	}
	return out, err
}

// budgetCursor orders the unfiltered list newest month first, then by
// category: (month DESC, category ASC, id ASC).
var budgetCursor = cursorSpec{n: 3}

func ListBudgets(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var budgets []models.Budget
		q := db.Where("user_id = ?", currentUser(c).ID)
		month := c.Query("month")
		var pg pageReq
		if month != "" {
			// One month is bounded by the number of categories: no paging.
			if !validMonth(month) {
				validationErr(c, "month must be YYYY-MM")
				return
			}
			q = q.Where("month = ?", month).Order("category")
		} else {
			var ok bool
			if pg, ok = parsePage(c, budgetCursor); !ok {
				return
			}
			if k := pg.after; k != nil {
				q = q.Where("month < ? OR (month = ? AND (category, id) > (?, ?))", k[0], k[0], k[1], k[2])
			}
			q = q.Order("month DESC, category, id").Limit(pg.limit + 1)
		}
		if dbErr(c, q.Find(&budgets).Error) {
			return
		}
		if month == "" {
			budgets = setNextCursor(c, pg, budgets, func(b models.Budget) []string { return []string{b.Month, b.Category, b.ID} })
		}
		out, err := enrichBudgets(db, budgets)
		if dbErr(c, err) {
			return
		}
		c.JSON(http.StatusOK, out)
	}
}

// budgetConflict reports whether the user already has a budget for this
// category and month, other than exceptID.
func budgetConflict(db *gorm.DB, uid, category, month, exceptID string) (bool, error) {
	var n int64
	q := db.Model(&models.Budget{}).Where("user_id = ? AND category = ? AND month = ?", uid, category, month)
	if exceptID != "" {
		q = q.Where("id <> ?", exceptID)
	}
	err := q.Count(&n).Error
	return n > 0, err
}

func validateBudget(category, month string, limit int) (string, string) {
	category, msg := cleanName("category", category, maxCategoryName)
	if msg != "" {
		return "", msg
	}
	if !validMonth(month) {
		return "", "month must be YYYY-MM"
	}
	if limit < 0 {
		return "", "Limit cannot be negative"
	}
	return category, ""
}

func saveBudget(c *gin.Context, db *gorm.DB, b *models.Budget, create bool) bool {
	taken, err := budgetConflict(db, b.UserID, b.Category, b.Month, b.ID)
	if dbErr(c, err) {
		return false
	}
	if taken {
		errResp(c, http.StatusConflict, "conflict", "There is already a "+b.Category+" budget for "+b.Month)
		return false
	}
	if create {
		err = db.Create(b).Error
	} else {
		err = db.Save(b).Error
	}
	if isUniqueViolation(err) {
		errResp(c, http.StatusConflict, "conflict", "There is already a "+b.Category+" budget for "+b.Month)
		return false
	}
	return !dbErr(c, err)
}

func CreateBudget(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Category string `json:"category" binding:"required"`
			Month    string `json:"month" binding:"required"`
			Limit    *int   `json:"limit" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}
		category, msg := validateBudget(body.Category, body.Month, *body.Limit)
		if msg != "" {
			validationErr(c, msg)
			return
		}
		b := models.Budget{UserID: currentUser(c).ID, Category: category, Month: body.Month, Limit: *body.Limit}
		if saveBudget(c, db, &b, true) {
			respondBudget(c, db, http.StatusCreated, b)
		}
	}
}

// ImportBudgets copies the previous month's budgets into the target month.
// Categories that already have a budget in the target month are skipped.
func ImportBudgets(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Month string `json:"month" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}
		target, err := time.Parse("2006-01", body.Month)
		if err != nil {
			validationErr(c, "month must be in YYYY-MM format")
			return
		}
		source := target.AddDate(0, -1, 0).Format("2006-01")
		userID := currentUser(c).ID

		var sourceBudgets, existing []models.Budget
		if dbErr(c, db.Where("user_id = ? AND month = ?", userID, source).Find(&sourceBudgets).Error) ||
			dbErr(c, db.Where("user_id = ? AND month = ?", userID, body.Month).Find(&existing).Error) {
			return
		}
		taken := make(map[string]bool, len(existing))
		for _, b := range existing {
			taken[b.Category] = true
		}

		imported := 0
		for _, src := range sourceBudgets {
			if taken[src.Category] {
				continue
			}
			b := models.Budget{UserID: userID, Category: src.Category, Month: body.Month, Limit: src.Limit}
			if err := db.Create(&b).Error; err != nil {
				errResp(c, http.StatusInternalServerError, "server_error", "Could not import budgets")
				return
			}
			imported++
		}
		c.JSON(http.StatusCreated, gin.H{
			"fromMonth": source,
			"month":     body.Month,
			"imported":  imported,
			"skipped":   len(sourceBudgets) - imported,
		})
	}
}

func BudgetSummary(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		month := c.Query("month")
		if !validMonth(month) {
			validationErr(c, "month query parameter is required (YYYY-MM)")
			return
		}
		var budgets []models.Budget
		if dbErr(c, db.Where("user_id = ? AND month = ?", currentUser(c).ID, month).Find(&budgets).Error) {
			return
		}

		enriched, err := enrichBudgets(db, budgets)
		if dbErr(c, err) {
			return
		}
		var totalLimit, totalSpent, overLimitCount int
		for _, e := range enriched {
			totalLimit += e.Limit
			totalSpent += e.Spent
			if e.OverLimit {
				overLimitCount++
			}
		}
		remaining := totalLimit - totalSpent
		c.JSON(http.StatusOK, gin.H{
			"month": month, "totalLimit": totalLimit, "totalSpent": totalSpent,
			"totalRemaining": remaining, "overLimitCount": overLimitCount, "budgetCount": len(budgets),
		})
	}
}

func BudgetUsage(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var b models.Budget
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&b).Error != nil {
			notFound(c, "Budget")
			return
		}
		var expenses []models.Expense
		w, ok := monthWindow(b.Month)
		if !ok {
			errResp(c, http.StatusInternalServerError, "server_error", "Budget has an invalid month")
			return
		}
		if dbErr(c, db.Where("user_id = ? AND category = ? AND date >= ?::date AND date < ?::date",
			b.UserID, b.Category, fmtDate(w.Start), fmtDate(w.End)).Order("date").Find(&expenses).Error) {
			return
		}

		spent := 0
		expOut := make([]gin.H, len(expenses))
		for i, e := range expenses {
			spent += e.Amount
			expOut[i] = gin.H{"id": e.ID, "date": fmtDate(e.Date), "amount": e.Amount, "note": e.Note}
		}
		// The expenses just loaded are the budget's spending: no second query.
		remaining := b.Limit - spent
		c.JSON(http.StatusOK, gin.H{
			"budget":    toBudgetOut(b, spent),
			"spent":     spent,
			"remaining": remaining,
			"overLimit": spent > b.Limit,
			"expenses":  expOut,
		})
	}
}

func GetBudget(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var b models.Budget
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&b).Error != nil {
			notFound(c, "Budget")
			return
		}
		respondBudget(c, db, http.StatusOK, b)
	}
}

func UpdateBudget(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var b models.Budget
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&b).Error != nil {
			notFound(c, "Budget")
			return
		}
		var body struct {
			Category *string `json:"category"`
			Month    *string `json:"month"`
			Limit    *int    `json:"limit"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Category != nil {
			b.Category = *body.Category
		}
		if body.Month != nil {
			b.Month = *body.Month
		}
		if body.Limit != nil {
			b.Limit = *body.Limit
		}
		category, msg := validateBudget(b.Category, b.Month, b.Limit)
		if msg != "" {
			validationErr(c, msg)
			return
		}
		b.Category = category
		if saveBudget(c, db, &b, false) {
			respondBudget(c, db, http.StatusOK, b)
		}
	}
}

func DeleteBudget(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var b models.Budget
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&b).Error != nil {
			notFound(c, "Budget")
			return
		}
		if dbErr(c, db.Delete(&b).Error) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func respondBudget(c *gin.Context, db *gorm.DB, status int, b models.Budget) {
	out, err := enrichBudgets(db, []models.Budget{b})
	if dbErr(c, err) {
		return
	}
	c.JSON(status, out[0])
}
