package handlers

import (
	"net/http"
	"strings"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var accountTypes = map[string]bool{"cash": true, "bank": true, "mobile_banking": true, "card": true}

func ListAccounts(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		accounts := []models.Account{}
		if dbErr(c, db.Where("user_id = ?", currentUser(c).ID).Order("LOWER(name)").Find(&accounts).Error) {
			return
		}
		c.JSON(http.StatusOK, accounts)
	}
}

func validateAccount(a *models.Account) string {
	name, msg := cleanName("name", a.Name, 60)
	if msg != "" {
		return msg
	}
	a.Name = name
	if !accountTypes[a.Type] {
		return "type must be one of: cash, bank, mobile_banking, card"
	}
	a.Note = strings.TrimSpace(a.Note)
	return ""
}

func CreateAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name    string `json:"name" binding:"required"`
			Type    string `json:"type" binding:"required"`
			Balance int    `json:"balance"`
			Note    string `json:"note"`
		}
		if !bindJSON(c, &body) {
			return
		}
		a := models.Account{UserID: currentUser(c).ID, Name: body.Name, Type: body.Type, Balance: body.Balance, Note: body.Note}
		if msg := validateAccount(&a); msg != "" {
			validationErr(c, msg)
			return
		}
		if dbErr(c, db.Create(&a).Error) {
			return
		}
		c.JSON(http.StatusCreated, a)
	}
}

func GetAccountBalance(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var a models.Account
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&a).Error != nil {
			notFound(c, "Account")
			return
		}
		c.JSON(http.StatusOK, gin.H{"id": a.ID, "name": a.Name, "balance": a.Balance})
	}
}

func GetAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var a models.Account
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&a).Error != nil {
			notFound(c, "Account")
			return
		}
		c.JSON(http.StatusOK, a)
	}
}

func UpdateAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var a models.Account
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&a).Error != nil {
			notFound(c, "Account")
			return
		}
		var body struct {
			Name    *string `json:"name"`
			Type    *string `json:"type"`
			Balance *int    `json:"balance"`
			Note    *string `json:"note"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Name != nil {
			a.Name = *body.Name
		}
		if body.Type != nil {
			a.Type = *body.Type
		}
		if body.Balance != nil {
			a.Balance = *body.Balance
		}
		if body.Note != nil {
			a.Note = *body.Note
		}
		if msg := validateAccount(&a); msg != "" {
			validationErr(c, msg)
			return
		}
		// Write only what was sent: a full Save would put back the balance
		// read above and undo an /adjust that landed in between.
		changes := map[string]any{}
		if body.Name != nil {
			changes["name"] = a.Name
		}
		if body.Type != nil {
			changes["type"] = a.Type
		}
		if body.Note != nil {
			changes["note"] = a.Note
		}
		if body.Balance != nil {
			changes["balance"] = a.Balance
		}
		if len(changes) > 0 && dbErr(c, db.Model(&a).Updates(changes).Error) {
			return
		}
		if dbErr(c, db.First(&a, "id = ?", a.ID).Error) {
			return
		}
		c.JSON(http.StatusOK, a)
	}
}

// AdjustAccount adds delta (negative to spend) to the balance in the database:
// UPDATE … SET balance = balance + delta. Concurrent adjustments all count,
// unlike a read-modify-write from the client. The balance may not go below 0.
func AdjustAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Delta *int `json:"delta" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if *body.Delta == 0 {
			validationErr(c, "delta must not be zero")
			return
		}
		uid, id := currentUser(c).ID, c.Param("id")
		res := db.Model(&models.Account{}).
			Where("id = ? AND user_id = ? AND balance + ? >= 0", id, uid, *body.Delta).
			Update("balance", gorm.Expr("balance + ?", *body.Delta))
		if dbErr(c, res.Error) {
			return
		}
		var a models.Account
		if db.Where("id = ? AND user_id = ?", id, uid).First(&a).Error != nil {
			notFound(c, "Account")
			return
		}
		if res.RowsAffected == 0 {
			validationErr(c, "That would take the balance below zero")
			return
		}
		c.JSON(http.StatusOK, a)
	}
}

func DeleteAccount(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var a models.Account
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&a).Error != nil {
			notFound(c, "Account")
			return
		}
		if dbErr(c, db.Delete(&a).Error) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}
