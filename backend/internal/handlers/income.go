package handlers

import (
	"net/http"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ── Income Categories ─────────────────────────────────────────────────────────

var createIncomeCategory, renameIncomeCategory, deleteIncomeCategory = categoryHandlers("income")

func ListIncomeCategories(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		cats := []models.IncomeCategory{}
		if listCategories(c, db, "income", &cats) {
			c.JSON(http.StatusOK, cats)
		}
	}
}

func CreateIncomeCategory(db *gorm.DB) gin.HandlerFunc { return createIncomeCategory(db) }
func UpdateIncomeCategory(db *gorm.DB) gin.HandlerFunc { return renameIncomeCategory(db) }
func DeleteIncomeCategory(db *gorm.DB) gin.HandlerFunc { return deleteIncomeCategory(db) }

// ── Income CRUD ───────────────────────────────────────────────────────────────

type incomeOut struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	Category string `json:"category"`
	Amount   int    `json:"amount"`
	Note     string `json:"note"`
}

func toIncomeOut(i models.Income) incomeOut {
	return incomeOut{ID: i.ID, Date: fmtDate(i.Date), Category: i.Category, Amount: i.Amount, Note: i.Note}
}

func ListIncome(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		q, ok := windowFilter(c, db.Where("user_id = ?", currentUser(c).ID))
		if !ok {
			return
		}
		var items []models.Income
		if dbErr(c, q.Order("date desc").Find(&items).Error) {
			return
		}
		out := make([]incomeOut, len(items))
		for i, item := range items {
			out[i] = toIncomeOut(item)
		}
		c.JSON(http.StatusOK, out)
	}
}

func CreateIncome(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body entryFields
		if !bindJSON(c, &body) {
			return
		}
		item := models.Income{UserID: currentUser(c).ID}
		if msg := body.requireAll(); msg != "" {
			validationErr(c, msg)
			return
		}
		if msg := body.apply(&item.Date, &item.Category, &item.Amount, &item.Note); msg != "" {
			validationErr(c, msg)
			return
		}
		if dbErr(c, db.Create(&item).Error) {
			return
		}
		c.JSON(http.StatusCreated, toIncomeOut(item))
	}
}

func GetIncome(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var item models.Income
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&item).Error != nil {
			notFound(c, "Income")
			return
		}
		c.JSON(http.StatusOK, toIncomeOut(item))
	}
}

func UpdateIncome(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var item models.Income
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&item).Error != nil {
			notFound(c, "Income")
			return
		}
		var body entryFields
		if !bindJSON(c, &body) {
			return
		}
		if msg := body.apply(&item.Date, &item.Category, &item.Amount, &item.Note); msg != "" {
			validationErr(c, msg)
			return
		}
		if dbErr(c, db.Save(&item).Error) {
			return
		}
		c.JSON(http.StatusOK, toIncomeOut(item))
	}
}

func DeleteIncome(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var item models.Income
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&item).Error != nil {
			notFound(c, "Income")
			return
		}
		if dbErr(c, db.Delete(&item).Error) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}
