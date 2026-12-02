package handlers

import (
	"errors"
	"net/http"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Entries (expenses, income, budgets, debts) reference their category by
// name, not by id. Every rename therefore has to rewrite those names in the
// same transaction, and a delete must not leave entries pointing at a category
// that no longer exists.

const maxCategoryName = 40

// categoryKind describes one category table and the entry columns that use it.
type categoryKind struct {
	Kind        string   // "expense" | "income" | "debt"
	Table       string   // category table
	EntryTables []string // tables whose `category` column holds the name
	newCategory func(userID, name string) any
}

var categoryKinds = map[string]categoryKind{
	"expense": {
		Kind: "expense", Table: "expense_categories", EntryTables: []string{"expenses", "budgets"},
		newCategory: func(uid, name string) any { return &models.ExpenseCategory{UserID: uid, Name: name} },
	},
	"income": {
		Kind: "income", Table: "income_categories", EntryTables: []string{"incomes"},
		newCategory: func(uid, name string) any { return &models.IncomeCategory{UserID: uid, Name: name} },
	},
	"debt": {
		Kind: "debt", Table: "debt_categories", EntryTables: []string{"debts"},
		newCategory: func(uid, name string) any { return &models.DebtCategory{UserID: uid, Name: name} },
	},
}

// DefaultCategories are created for every new account so the first expense
// can be logged without visiting Settings.
var DefaultCategories = map[string][]string{
	"expense": {"Food", "Transport", "Groceries", "Bills", "Health", "Shopping", "Other"},
	"income":  {"Salary", "Freelance", "Other"},
	"debt":    {"Friends", "Family"},
}

type categoryRow struct {
	ID     string
	UserID string
	Name   string
}

var errCategoryExists = errors.New("category exists")

// nameTaken reports whether the user already has a category of this kind with
// the same name, ignoring case. exceptID excludes the category being renamed.
func nameTaken(tx *gorm.DB, k categoryKind, uid, name, exceptID string) (bool, error) {
	var n int64
	q := tx.Table(k.Table).Where("user_id = ? AND LOWER(name) = LOWER(?)", uid, name)
	if exceptID != "" {
		q = q.Where("id <> ?", exceptID)
	}
	err := q.Count(&n).Error
	return n > 0, err
}

func findCategory(tx *gorm.DB, k categoryKind, uid, id string) (categoryRow, error) {
	var row categoryRow
	err := tx.Table(k.Table).Where("id = ? AND user_id = ?", id, uid).Take(&row).Error
	return row, err
}

// createCategory validates and inserts a category, returning (id, name).
// It writes the error response itself and returns ok=false on failure.
func createCategory(c *gin.Context, db *gorm.DB, k categoryKind, rawName string) (id, name string, ok bool) {
	name, msg := cleanName("Name", rawName, maxCategoryName)
	if msg != "" {
		validationErr(c, msg)
		return "", "", false
	}
	uid := currentUser(c).ID
	taken, err := nameTaken(db, k, uid, name, "")
	if dbErr(c, err) {
		return "", "", false
	}
	if taken {
		errResp(c, http.StatusConflict, "conflict", "A category called \""+name+"\" already exists")
		return "", "", false
	}
	row := k.newCategory(uid, name)
	if err := db.Create(row).Error; err != nil {
		if isUniqueViolation(err) {
			errResp(c, http.StatusConflict, "conflict", "A category called \""+name+"\" already exists")
		} else {
			dbErr(c, err)
		}
		return "", "", false
	}
	var created categoryRow
	if dbErr(c, db.Table(k.Table).Where("user_id = ? AND name = ?", uid, name).Take(&created).Error) {
		return "", "", false
	}
	return created.ID, created.Name, true
}

// renameCategory renames a category and every entry that uses its old name.
func renameCategory(c *gin.Context, db *gorm.DB, k categoryKind, id, rawName string) (name string, ok bool) {
	name, msg := cleanName("Name", rawName, maxCategoryName)
	if msg != "" {
		validationErr(c, msg)
		return "", false
	}
	uid := currentUser(c).ID
	err := db.Transaction(func(tx *gorm.DB) error {
		cat, err := findCategory(tx, k, uid, id)
		if err != nil {
			return err
		}
		taken, err := nameTaken(tx, k, uid, name, id)
		if err != nil {
			return err
		}
		if taken {
			return errCategoryExists
		}
		if err := tx.Table(k.Table).Where("id = ?", id).Update("name", name).Error; err != nil {
			return err
		}
		for _, t := range k.EntryTables {
			if err := tx.Table(t).Where("user_id = ? AND category = ?", uid, cat.Name).Update("category", name).Error; err != nil {
				return err
			}
		}
		return nil
	})
	switch {
	case err == nil:
		return name, true
	case errors.Is(err, gorm.ErrRecordNotFound):
		notFound(c, "Category")
	case errors.Is(err, errCategoryExists) || isUniqueViolation(err):
		errResp(c, http.StatusConflict, "conflict", "A category called \""+name+"\" already exists")
	default:
		dbErr(c, err)
	}
	return "", false
}

// entriesUsing counts entries of this kind that reference the category name.
func entriesUsing(tx *gorm.DB, k categoryKind, uid, name string) (int64, error) {
	var total int64
	for _, t := range k.EntryTables {
		var n int64
		if err := tx.Table(t).Where("user_id = ? AND category = ?", uid, name).Count(&n).Error; err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

type inUseError struct{ count int64 }

func (e inUseError) Error() string { return "category in use" }

// deleteCategory removes a category. If entries still use it, the request must
// name another category of the same kind in ?moveTo=<id>; those entries are
// moved there first. Without moveTo an in-use category is refused with 409 and
// the number of entries, so the UI can ask where to move them.
func deleteCategory(c *gin.Context, db *gorm.DB, k categoryKind, id string) bool {
	uid := currentUser(c).ID
	moveTo := c.Query("moveTo")
	err := db.Transaction(func(tx *gorm.DB) error {
		cat, err := findCategory(tx, k, uid, id)
		if err != nil {
			return err
		}
		n, err := entriesUsing(tx, k, uid, cat.Name)
		if err != nil {
			return err
		}
		if n > 0 {
			if moveTo == "" || moveTo == id {
				return inUseError{n}
			}
			target, err := findCategory(tx, k, uid, moveTo)
			if err != nil {
				return errMoveTarget
			}
			if err := moveEntries(tx, k, uid, cat.Name, target.Name); err != nil {
				return err
			}
		}
		return tx.Table(k.Table).Where("id = ?", id).Delete(nil).Error
	})
	var inUse inUseError
	switch {
	case err == nil:
		return true
	case errors.Is(err, gorm.ErrRecordNotFound):
		notFound(c, "Category")
	case errors.As(err, &inUse):
		c.JSON(http.StatusConflict, gin.H{"error": gin.H{
			"code":    "category_in_use",
			"message": "This category is used by entries. Choose another category to move them to.",
			"inUse":   inUse.count,
		}})
	case errors.Is(err, errMoveTarget):
		validationErr(c, "moveTo must be another category of the same kind")
	default:
		dbErr(c, err)
	}
	return false
}

var errMoveTarget = errors.New("bad move target")

// moveEntries renames entries from one category name to another. Budgets are
// unique per (category, month): where the target already has a budget for a
// month, the moved budget is dropped and the target's is kept.
func moveEntries(tx *gorm.DB, k categoryKind, uid, from, to string) error {
	for _, t := range k.EntryTables {
		if t == "budgets" {
			if err := tx.Exec(`DELETE FROM budgets b WHERE b.user_id = ? AND b.category = ?
				AND EXISTS (SELECT 1 FROM budgets o WHERE o.user_id = b.user_id AND o.category = ? AND o.month = b.month)`,
				uid, from, to).Error; err != nil {
				return err
			}
		}
		if err := tx.Table(t).Where("user_id = ? AND category = ?", uid, from).Update("category", to).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedDefaultCategories creates DefaultCategories for a new user inside tx.
func seedDefaultCategories(tx *gorm.DB, uid string) error {
	for kind, names := range DefaultCategories {
		k := categoryKinds[kind]
		for _, name := range names {
			if err := tx.Create(k.newCategory(uid, name)).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// categoryHandlers returns list/create/rename/delete handlers for one kind,
// shared by /expense-categories, /income/categories and /debt-categories.
func categoryHandlers(kind string) (create, rename, del func(db *gorm.DB) gin.HandlerFunc) {
	k := categoryKinds[kind]
	create = func(db *gorm.DB) gin.HandlerFunc {
		return func(c *gin.Context) {
			var body struct {
				Name string `json:"name" binding:"required"`
			}
			if !bindJSON(c, &body) {
				return
			}
			if id, name, ok := createCategory(c, db, k, body.Name); ok {
				c.JSON(http.StatusCreated, gin.H{"id": id, "userId": currentUser(c).ID, "name": name})
			}
		}
	}
	rename = func(db *gorm.DB) gin.HandlerFunc {
		return func(c *gin.Context) {
			var body struct {
				Name string `json:"name" binding:"required"`
			}
			if !bindJSON(c, &body) {
				return
			}
			if name, ok := renameCategory(c, db, k, c.Param("id"), body.Name); ok {
				c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "userId": currentUser(c).ID, "name": name})
			}
		}
	}
	del = func(db *gorm.DB) gin.HandlerFunc {
		return func(c *gin.Context) {
			if deleteCategory(c, db, k, c.Param("id")) {
				c.Status(http.StatusNoContent)
			}
		}
	}
	return
}

// kindOfCategory finds which category table holds id for this user.
func kindOfCategory(db *gorm.DB, uid, id string) (categoryKind, bool, error) {
	if _, err := uuid.Parse(id); err != nil {
		return categoryKind{}, false, nil
	}
	for _, kind := range []string{"income", "expense", "debt"} {
		k := categoryKinds[kind]
		var n int64
		if err := db.Table(k.Table).Where("id = ? AND user_id = ?", id, uid).Count(&n).Error; err != nil {
			return categoryKind{}, false, err
		}
		if n > 0 {
			return k, true, nil
		}
	}
	return categoryKind{}, false, nil
}

// listCategories returns the user's categories of a kind, ordered by name.
func listCategories(c *gin.Context, db *gorm.DB, kind string, dst any) bool {
	return !dbErr(c, db.Table(categoryKinds[kind].Table).
		Where("user_id = ?", currentUser(c).ID).Order("LOWER(name)").Find(dst).Error)
}
