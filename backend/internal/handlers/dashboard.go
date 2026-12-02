package handlers

import (
	"net/http"
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// sumAmount totals the `amount` column of tbl for a user within a half-open
// [Start, End) date window. Range predicates (not TO_CHAR) so the
// (user_id, date) index is used.
func sumAmount(rd *reads, db *gorm.DB, tbl any, uid string, w dateWindow) int {
	var total int64
	rd.check(db.Model(tbl).Select("COALESCE(SUM(amount), 0)").
		Where("user_id = ? AND date >= ? AND date < ?", uid, w.Start, w.End).Scan(&total))
	return int(total)
}

func windowIncome(rd *reads, db *gorm.DB, uid string, w dateWindow) int {
	return sumAmount(rd, db, &models.Income{}, uid, w)
}

func windowExpense(rd *reads, db *gorm.DB, uid string, w dateWindow) int {
	return sumAmount(rd, db, &models.Expense{}, uid, w)
}

// outstandingByKind is what's still owed on a user's debts of one kind
// (lent | borrowed) after partial payments: SUM(amount) - SUM(payments), floored
// at zero. Settled debts net to zero here so they don't matter.
func outstandingByKind(rd *reads, db *gorm.DB, userID, kind string) int {
	var amount, paid int64
	rd.check(db.Model(&models.Debt{}).
		Where("user_id = ? AND kind = ?", userID, kind).
		Select("COALESCE(SUM(amount), 0)").Scan(&amount))
	rd.check(db.Model(&models.Payment{}).
		Joins("JOIN debts ON debts.id = payments.debt_id").
		Where("debts.user_id = ? AND debts.kind = ?", userID, kind).
		Select("COALESCE(SUM(payments.amount), 0)").Scan(&paid))
	if out := int(amount - paid); out > 0 {
		return out
	}
	return 0
}

// totalBalance is "what's actually in your pocket" all-time: money earned, minus
// money spent, minus what you've lent out and not been paid back, plus what
// you've borrowed and not repaid (that cash is in hand).
func totalBalance(rd *reads, db *gorm.DB, userID string) int {
	var inc, exp int64
	rd.check(db.Model(&models.Income{}).Select("COALESCE(SUM(amount), 0)").Where("user_id = ?", userID).Scan(&inc))
	rd.check(db.Model(&models.Expense{}).Select("COALESCE(SUM(amount), 0)").Where("user_id = ?", userID).Scan(&exp))
	return int(inc-exp) - outstandingByKind(rd, db, userID, "lent") + outstandingByKind(rd, db, userID, "borrowed")
}

func DashboardSummary(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		w, ok := resolveWindow(c)
		if !ok {
			validationErr(c, "Invalid date or month, use YYYY-MM-DD or YYYY-MM")
			return
		}
		uid := currentUser(c).ID
		rd := &reads{}
		inc := windowIncome(rd, db, uid, w)
		exp := windowExpense(rd, db, uid, w)
		balance := totalBalance(rd, db, uid)
		if dbErr(c, rd.err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"month": w.Start.Format("2006-01"), "date": dayParam(w), "label": w.Label, "isDay": w.IsDay,
			"balance":     balance,
			"monthIncome": inc, "monthExpense": exp, "monthNet": inc - exp,
		})
	}
}

func DashboardTrend(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		months := 6
		uid := currentUser(c).ID
		rd := &reads{}
		// Step back from the 1st: AddDate(0, -1, 0) on the 31st overflows
		// (Dec 31 → "Nov 31" → Dec 1) and would repeat a month.
		now := time.Now()
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		points := make([]gin.H, months)
		for i := months - 1; i >= 0; i-- {
			d := first.AddDate(0, -i, 0)
			w, _ := monthWindow(d.Format("2006-01"))
			points[months-1-i] = gin.H{
				"month":   d.Format("2006-01"),
				"income":  windowIncome(rd, db, uid, w),
				"expense": windowExpense(rd, db, uid, w),
			}
		}
		if dbErr(c, rd.err) {
			return
		}
		c.JSON(http.StatusOK, gin.H{"points": points})
	}
}

// dayParam is the "YYYY-MM-DD" string for a day window, or "" for a month.
func dayParam(w dateWindow) string {
	if w.IsDay {
		return w.Start.Format("2006-01-02")
	}
	return ""
}

func Dashboard(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		w, ok := resolveWindow(c)
		if !ok {
			validationErr(c, "Invalid date or month, use YYYY-MM-DD or YYYY-MM")
			return
		}
		uid := currentUser(c).ID
		rd := &reads{}

		inc := windowIncome(rd, db, uid, w)
		exp := windowExpense(rd, db, uid, w)

		var incomeCount, expenseCount int64
		rd.check(db.Model(&models.Income{}).Where("user_id = ? AND date >= ? AND date < ?", uid, w.Start, w.End).Count(&incomeCount))
		rd.check(db.Model(&models.Expense{}).Where("user_id = ? AND date >= ? AND date < ?", uid, w.Start, w.End).Count(&expenseCount))

		savingsRate := 0
		if inc > 0 {
			savingsRate = (inc - exp) * 100 / inc
		}

		type catRow struct {
			Category string
			Total    int64
		}

		// Expense by category — also reused below for budget "spent" so we don't
		// fire one SUM per budget row.
		var expCats []catRow
		rd.check(db.Model(&models.Expense{}).Select("category, SUM(amount) as total").
			Where("user_id = ? AND date >= ? AND date < ?", uid, w.Start, w.End).
			Group("category").Order("total DESC").Scan(&expCats))
		spentByCat := make(map[string]int64, len(expCats))
		expByCat := make([]gin.H, len(expCats))
		for i, r := range expCats {
			spentByCat[r.Category] = r.Total
			pct := 0
			if exp > 0 {
				pct = int(r.Total) * 100 / exp
			}
			expByCat[i] = gin.H{"category": r.Category, "amount": r.Total, "pct": pct}
		}

		// Income by category
		var incCats []catRow
		rd.check(db.Model(&models.Income{}).Select("category, SUM(amount) as total").
			Where("user_id = ? AND date >= ? AND date < ?", uid, w.Start, w.End).
			Group("category").Order("total DESC").Scan(&incCats))
		incByCat := make([]gin.H, len(incCats))
		for i, r := range incCats {
			pct := 0
			if inc > 0 {
				pct = int(r.Total) * 100 / inc
			}
			incByCat[i] = gin.H{"category": r.Category, "amount": r.Total, "pct": pct}
		}

		// Budget statuses — budgets are monthly, so they track the month that
		// contains the selected window (spent is scoped to the window itself).
		budgetMonth := w.Start.Format("2006-01")
		var budgets []models.Budget
		rd.check(db.Where("user_id = ? AND month = ?", uid, budgetMonth).Order("category").Find(&budgets))
		budgetStats := make([]gin.H, len(budgets))
		for i, b := range budgets {
			spent := spentByCat[b.Category]
			budgetStats[i] = gin.H{"category": b.Category, "spent": spent, "limit": b.Limit, "overLimit": int(spent) > b.Limit}
		}

		// Debt stats — amounts are what's still outstanding (net of payments),
		// matching how the pocket balance above is adjusted.
		var openCount, settledCount int64
		rd.check(db.Model(&models.Debt{}).Where("user_id = ? AND settled = ?", uid, false).Count(&openCount))
		rd.check(db.Model(&models.Debt{}).Where("user_id = ? AND settled = ?", uid, true).Count(&settledCount))
		totalLent := outstandingByKind(rd, db, uid, "lent")
		totalBorrowed := outstandingByKind(rd, db, uid, "borrowed")
		balance := totalBalance(rd, db, uid)
		if dbErr(c, rd.err) {
			return
		}

		payload := gin.H{
			"month": budgetMonth, "date": dayParam(w), "label": w.Label, "isDay": w.IsDay,
			"balance":     balance,
			"monthIncome": inc, "monthExpense": exp, "monthNet": inc - exp,
			"expenseCount": expenseCount, "incomeCount": incomeCount,
			"savingsRatePct":    savingsRate,
			"expenseByCategory": expByCat,
			"incomeByCategory":  incByCat,
			"budgets":           budgetStats,
			"debts": gin.H{
				"lent": totalLent, "borrowed": totalBorrowed,
				"net":          totalLent - totalBorrowed,
				"openCount":    openCount,
				"settledCount": settledCount,
			},
		}

		c.JSON(http.StatusOK, payload)
	}
}
