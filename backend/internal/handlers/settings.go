package handlers

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var densities = map[string]bool{"Comfortable": true, "Compact": true}

func getOrCreateSettings(db *gorm.DB, userID string) (models.UserSettings, error) {
	var s models.UserSettings
	err := db.Where("user_id = ?", userID).
		Attrs(models.UserSettings{CurrencySymbol: "৳", Density: "Comfortable", ShowTrend: true, AutoOpenAddExpense: true,
			NotifyBudget: true, NotifyIOU: true}).
		FirstOrCreate(&s).Error
	return s, err
}

func settingsPayload(s models.UserSettings) gin.H {
	return gin.H{
		"currencySymbol":     s.CurrencySymbol,
		"density":            s.Density,
		"showTrend":          s.ShowTrend,
		"autoOpenAddExpense": s.AutoOpenAddExpense,
		"notifyBudget":       s.NotifyBudget,
		"notifyIou":          s.NotifyIOU,
		"pushSystem":         s.PushSystem,
	}
}

func GetSettings(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		s, err := getOrCreateSettings(db, currentUser(c).ID)
		if dbErr(c, err) {
			return
		}
		c.JSON(http.StatusOK, settingsPayload(s))
	}
}

func UpdateSettings(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			CurrencySymbol     *string `json:"currencySymbol"`
			Density            *string `json:"density"`
			ShowTrend          *bool   `json:"showTrend"`
			AutoOpenAddExpense *bool   `json:"autoOpenAddExpense"`
			NotifyBudget       *bool   `json:"notifyBudget"`
			NotifyIOU          *bool   `json:"notifyIou"`
			PushSystem         *bool   `json:"pushSystem"`
		}
		if !bindJSON(c, &body) {
			return
		}
		s, err := getOrCreateSettings(db, currentUser(c).ID)
		if dbErr(c, err) {
			return
		}
		if body.CurrencySymbol != nil {
			sym := strings.TrimSpace(*body.CurrencySymbol)
			if sym == "" || utf8.RuneCountInString(sym) > 4 {
				validationErr(c, "currencySymbol must be 1 to 4 characters")
				return
			}
			s.CurrencySymbol = sym
		}
		if body.Density != nil {
			if !densities[*body.Density] {
				validationErr(c, "density must be one of: Comfortable, Compact")
				return
			}
			s.Density = *body.Density
		}
		if body.ShowTrend != nil {
			s.ShowTrend = *body.ShowTrend
		}
		if body.AutoOpenAddExpense != nil {
			s.AutoOpenAddExpense = *body.AutoOpenAddExpense
		}
		if body.NotifyBudget != nil {
			s.NotifyBudget = *body.NotifyBudget
		}
		if body.NotifyIOU != nil {
			s.NotifyIOU = *body.NotifyIOU
		}
		if body.PushSystem != nil {
			s.PushSystem = *body.PushSystem
		}
		if dbErr(c, db.Save(&s).Error) {
			return
		}
		c.JSON(http.StatusOK, settingsPayload(s))
	}
}

func CreateSettingsCategory(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name string `json:"name" binding:"required"`
			Kind string `json:"kind" binding:"required,oneof=income expense debt"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if id, name, ok := createCategory(c, db, categoryKinds[body.Kind], body.Name); ok {
			c.JSON(http.StatusCreated, gin.H{"id": id, "name": name, "kind": body.Kind})
		}
	}
}

// settingsCategoryKind resolves which table a category id belongs to, writing
// a 404 when it is not one of the caller's categories.
func settingsCategoryKind(c *gin.Context, db *gorm.DB) (categoryKind, bool) {
	k, found, err := kindOfCategory(db, currentUser(c).ID, c.Param("id"))
	if dbErr(c, err) {
		return k, false
	}
	if !found {
		notFound(c, "Category")
		return k, false
	}
	return k, true
}

func RenameSettingsCategory(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name string `json:"name" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}
		k, ok := settingsCategoryKind(c, db)
		if !ok {
			return
		}
		if name, ok := renameCategory(c, db, k, c.Param("id"), body.Name); ok {
			c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "name": name, "kind": k.Kind})
		}
	}
}

// DeleteSettingsCategory deletes a category; see deleteCategory for ?moveTo.
func DeleteSettingsCategory(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		k, ok := settingsCategoryKind(c, db)
		if !ok {
			return
		}
		if deleteCategory(c, db, k, c.Param("id")) {
			c.Status(http.StatusNoContent)
		}
	}
}
