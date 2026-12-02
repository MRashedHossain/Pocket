package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type User struct {
	ID             string    `gorm:"primaryKey;type:varchar(36)" json:"id"`
	Name           string    `gorm:"not null" json:"name"`
	Email          string    `gorm:"uniqueIndex;not null" json:"email"`
	HashedPassword string    `gorm:"not null" json:"-"`
	CreatedAt      time.Time `json:"createdAt"`
	// TokenVersion must match the "ver" claim of an access token. Logout and
	// a password change increment it, ending every earlier token.
	TokenVersion int `gorm:"not null;default:0" json:"-"`

	// Role is "user" or "admin". Admins are made by ADMIN_EMAILS, never
	// through the API.
	Role string `gorm:"type:varchar(16);not null;default:'user'" json:"-"`
	// BlockedAt is set while the account is blocked: every request and login
	// then gets 403 account_blocked.
	BlockedAt     *time.Time `json:"-"`
	BlockedReason string     `gorm:"not null;default:''" json:"-"`
	// LastSeenAt is refreshed by Auth at most every few minutes.
	LastSeenAt *time.Time `json:"-"`
}

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

func (u *User) IsAdmin() bool   { return u.Role == RoleAdmin }
func (u *User) IsBlocked() bool { return u.BlockedAt != nil }

func (u *User) BeforeCreate(_ *gorm.DB) error {
	if u.ID == "" {
		u.ID = uuid.New().String()
	}
	return nil
}

type UserSettings struct {
	ID             string `gorm:"primaryKey;type:varchar(36)" json:"id"`
	UserID         string `gorm:"uniqueIndex;not null;type:varchar(36)" json:"userId"`
	CurrencySymbol string `gorm:"default:'৳'" json:"currencySymbol"`
	Density        string `gorm:"default:'Comfortable'" json:"density"`
	ShowTrend      bool   `gorm:"default:true" json:"showTrend"`
	// AutoOpenAddExpense opens the Add expense popup when the homepage loads.
	AutoOpenAddExpense bool `gorm:"default:true" json:"autoOpenAddExpense"`
	// Which system notifications the user wants.
	NotifyBudget bool `gorm:"not null;default:true" json:"notifyBudget"`
	NotifyIOU    bool `gorm:"column:notify_iou;not null;default:true" json:"notifyIou"`
	// PushSystem also sends budget and IOU alerts to the user's devices by
	// Web Push; admin messages are always pushed.
	PushSystem bool `gorm:"not null;default:false" json:"pushSystem"`
}

func (s *UserSettings) BeforeCreate(_ *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.New().String()
	}
	return nil
}
