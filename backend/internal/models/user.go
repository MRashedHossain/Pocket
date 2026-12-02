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
}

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
}

func (s *UserSettings) BeforeCreate(_ *gorm.DB) error {
	if s.ID == "" {
		s.ID = uuid.New().String()
	}
	return nil
}
