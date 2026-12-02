package handlers

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/MRashedHossain/pocket/internal/middleware"
	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// BcryptCost is the work factor used for password hashing. Set once from config
// at startup; defaults to the bcrypt library default.
var BcryptCost = bcrypt.DefaultCost

func makeToken(u *models.User, secret string, expMins int) (string, error) {
	return middleware.IssueToken(u, secret, time.Duration(expMins)*time.Minute)
}

type authOut struct {
	Token string  `json:"token"`
	User  userOut `json:"user"`
}

type userOut struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	// Role is "user" or "admin"; the web app shows admin pages to admins.
	Role string `json:"role"`
}

func toUserOut(u *models.User) userOut {
	role := u.Role
	if role == "" {
		role = models.RoleUser
	}
	return userOut{ID: u.ID, Name: u.Name, Email: u.Email, Role: role}
}

// Register creates an account, its settings row and the default categories
// in one transaction, then returns a token.
func Register(db *gorm.DB, secret string, expMins int) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name     string `json:"name" binding:"required"`
			Email    string `json:"email" binding:"required"`
			Password string `json:"password" binding:"required,min=6"`
		}
		if !bindJSON(c, &body) {
			return
		}
		name, msg := cleanName("name", body.Name, 80)
		if msg != "" {
			validationErr(c, msg)
			return
		}
		email := normalizeEmail(body.Email)
		if !validEmail(email) {
			validationErr(c, "email must be a valid email address")
			return
		}

		var n int64
		if dbErr(c, db.Model(&models.User{}).Where("LOWER(email) = ?", email).Count(&n).Error) {
			return
		}
		if n > 0 {
			errResp(c, http.StatusConflict, "conflict", "Email already registered")
			return
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), BcryptCost)
		if err != nil {
			errResp(c, http.StatusInternalServerError, "server_error", "Failed to create user")
			return
		}
		user := models.User{Name: name, Email: email, HashedPassword: string(hash)}
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&user).Error; err != nil {
				return err
			}
			settings := models.UserSettings{UserID: user.ID, CurrencySymbol: "৳", Density: "Comfortable", ShowTrend: true, AutoOpenAddExpense: true, NotifyBudget: true, NotifyIOU: true}
			if err := tx.Create(&settings).Error; err != nil {
				return err
			}
			return seedDefaultCategories(tx, user.ID)
		})
		if isUniqueViolation(err) {
			errResp(c, http.StatusConflict, "conflict", "Email already registered")
			return
		}
		if dbErr(c, err) {
			return
		}

		token, err := makeToken(&user, secret, expMins)
		if err != nil {
			errResp(c, http.StatusInternalServerError, "server_error", "Could not issue token")
			return
		}
		c.JSON(http.StatusCreated, authOut{Token: token, User: toUserOut(&user)})
	}
}

var (
	dummyHashOnce sync.Once
	dummyHash     []byte
)

// hashPassword is the bcrypt hash stored for a new password.
func hashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), BcryptCost)
	return string(h), err
}

// compareWithDummy spends the same bcrypt time as a real check, so a login
// for an unknown email can't be told apart from a wrong password by timing.
func compareWithDummy(password string) {
	dummyHashOnce.Do(func() {
		dummyHash, _ = bcrypt.GenerateFromPassword([]byte("pocket-timing-equaliser"), BcryptCost)
	})
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
}

func Login(db *gorm.DB, secret string, expMins int) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Email    string `json:"email" binding:"required"`
			Password string `json:"password" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}

		var user models.User
		err := db.Where("LOWER(email) = ?", normalizeEmail(body.Email)).Order("created_at").First(&user).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			dbErr(c, err)
			return
		}
		if err != nil {
			compareWithDummy(body.Password)
			errResp(c, http.StatusUnauthorized, "unauthorized", "Invalid credentials")
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(user.HashedPassword), []byte(body.Password)) != nil {
			errResp(c, http.StatusUnauthorized, "unauthorized", "Invalid credentials")
			return
		}
		// Checked only after the password, so the response doesn't tell a
		// stranger which emails belong to blocked accounts.
		if user.IsBlocked() {
			middleware.Blocked(c)
			return
		}

		token, err := makeToken(&user, secret, expMins)
		if err != nil {
			errResp(c, http.StatusInternalServerError, "server_error", "Could not issue token")
			return
		}
		c.JSON(http.StatusOK, authOut{Token: token, User: toUserOut(&user)})
	}
}

// bumpTokenVersion ends every token issued to the user so far.
func bumpTokenVersion(db *gorm.DB, userID string) error {
	err := db.Model(&models.User{}).Where("id = ?", userID).
		UpdateColumn("token_version", gorm.Expr("token_version + 1")).Error
	middleware.ForgetUser(userID)
	return err
}

// Logout signs the user out everywhere: their token_version moves on, so
// every token issued before (this device's and any other's) stops working,
// on every server and after restarts.
// An optional body {"endpoint": …} also removes this device's push
// subscription, so a signed-out device gets no more notifications.
func Logout(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Endpoint string `json:"endpoint"`
		}
		_ = c.ShouldBindJSON(&body) // the body is optional
		if dbErr(c, forgetDevice(db, currentUser(c).ID, body.Endpoint)) {
			return
		}
		if dbErr(c, bumpTokenVersion(db, currentUser(c).ID)) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

type meOut struct {
	userOut
	// Token is a fresh access token (sliding session): an app opened at least
	// once per token lifetime stays signed in.
	Token string `json:"token"`
}

func GetMe(secret string, expMins int) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := currentUser(c)
		token, err := makeToken(u, secret, expMins)
		if err != nil {
			errResp(c, http.StatusInternalServerError, "server_error", "Could not issue token")
			return
		}
		c.JSON(http.StatusOK, meOut{userOut: toUserOut(u), Token: token})
	}
}

// UpdateMe changes the caller's name, email and/or password.
//
// The user in the request context is a partial row (no password hash), so it
// must never be saved directly: that would overwrite those columns with zero
// values. Instead the row is loaded and only the changed columns are written.
// A new password also bumps token_version, signing out every other session;
// the response carries a token for the new version so this one continues.
func UpdateMe(db *gorm.DB, secret string, expMins int) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name     *string `json:"name"`
			Email    *string `json:"email"`
			Password *string `json:"password"`
		}
		if !bindJSON(c, &body) {
			return
		}

		var user models.User
		if err := db.Where("id = ?", currentUser(c).ID).First(&user).Error; err != nil {
			errResp(c, http.StatusUnauthorized, "unauthorized", "User not found")
			return
		}

		updates := map[string]any{}
		if body.Name != nil {
			name := strings.TrimSpace(*body.Name)
			if name == "" {
				validationErr(c, "Name cannot be empty")
				return
			}
			updates["name"] = name
		}
		if body.Email != nil {
			email := normalizeEmail(*body.Email)
			if !validEmail(email) {
				validationErr(c, "Invalid email address")
				return
			}
			var other models.User
			if db.Where("LOWER(email) = ? AND id <> ?", email, user.ID).First(&other).Error == nil {
				errResp(c, http.StatusConflict, "conflict", "Email already in use")
				return
			}
			updates["email"] = email
		}
		if body.Password != nil {
			if len(*body.Password) < 6 {
				validationErr(c, "Password must be at least 6 characters")
				return
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(*body.Password), BcryptCost)
			if err != nil {
				errResp(c, http.StatusInternalServerError, "server_error", "Could not update password")
				return
			}
			updates["hashed_password"] = string(hash)
			updates["token_version"] = gorm.Expr("token_version + 1")
		}

		if len(updates) > 0 {
			if err := db.Model(&models.User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
				errResp(c, http.StatusInternalServerError, "server_error", "Could not update profile")
				return
			}
			middleware.ForgetUser(user.ID)
			if dbErr(c, db.Where("id = ?", user.ID).First(&user).Error) {
				return
			}
		}

		token, err := makeToken(&user, secret, expMins)
		if err != nil {
			errResp(c, http.StatusInternalServerError, "server_error", "Could not issue token")
			return
		}
		c.JSON(http.StatusOK, authOut{Token: token, User: toUserOut(&user)})
	}
}

// validEmail accepts a bare address like "a@b.co" (no display name).
func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Address == email
}

// normalizeEmail trims and lower-cases an email address so lookups and
// uniqueness checks are case-insensitive.
func normalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
