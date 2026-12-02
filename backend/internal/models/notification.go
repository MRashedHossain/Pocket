package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Notification kinds.
const (
	KindBudgetOver = "budget_over"
	KindBudgetNear = "budget_near"
	KindIOUDue     = "iou_due"
	KindIOUOverdue = "iou_overdue"
	KindAdmin      = "admin"

	SourceSystem = "system"
	SourceAdmin  = "admin"
)

// Notification is one message in a user's bell. The table comes from
// migrations/00003_notifications.sql (not AutoMigrate).
type Notification struct {
	ID        string  `gorm:"primaryKey;type:varchar(36)"`
	UserID    string  `gorm:"type:varchar(36);not null"`
	Kind      string  `gorm:"not null"`
	Title     string  `gorm:"not null"`
	Body      string  `gorm:"not null"`
	Link      *string // an app path such as /budgets
	Source    string  `gorm:"not null"`
	SenderID  *string `gorm:"type:varchar(36)"`
	DedupeKey *string // one notification per user and key, e.g. budget_over:2026-12:Food
	CreatedAt time.Time
	ReadAt    *time.Time
}

func (n *Notification) BeforeCreate(_ *gorm.DB) error {
	if n.ID == "" {
		n.ID = uuid.New().String()
	}
	return nil
}

// AdminAudit records one admin action. AdminID is nil for actions the
// system takes itself (e.g. promoting ADMIN_EMAILS on start).
type AdminAudit struct {
	ID           string  `gorm:"primaryKey;type:varchar(36)"`
	AdminID      *string `gorm:"type:varchar(36)"`
	Action       string  `gorm:"not null"`
	TargetUserID *string `gorm:"type:varchar(36)"`
	Detail       string  `gorm:"type:jsonb;not null;default:'{}'"`
	CreatedAt    time.Time
}

func (AdminAudit) TableName() string { return "admin_audit" }

func (a *AdminAudit) BeforeCreate(_ *gorm.DB) error {
	if a.ID == "" {
		a.ID = uuid.New().String()
	}
	if a.Detail == "" {
		a.Detail = "{}"
	}
	return nil
}

// PasswordReset is a one-time reset link made by an admin. Only the sha256
// of the token is kept. The table comes from migrations/00004.
type PasswordReset struct {
	ID        string  `gorm:"primaryKey;type:varchar(36)"`
	UserID    string  `gorm:"type:varchar(36);not null"`
	TokenHash string  `gorm:"type:char(64);not null"`
	CreatedBy *string `gorm:"type:varchar(36)"`
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (p *PasswordReset) BeforeCreate(_ *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	return nil
}

// PushSubscription is one device that accepted Web Push. migrations/00005.
type PushSubscription struct {
	ID         string `gorm:"primaryKey;type:varchar(36)"`
	UserID     string `gorm:"type:varchar(36);not null"`
	Endpoint   string `gorm:"not null"`
	P256dh     string `gorm:"column:p256dh;not null"`
	Auth       string `gorm:"not null"`
	UserAgent  string `gorm:"not null;default:''"`
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

func (p *PushSubscription) BeforeCreate(_ *gorm.DB) error {
	if p.ID == "" {
		p.ID = uuid.New().String()
	}
	return nil
}

// Announcement is one admin message to every active user. migrations/00006.
type Announcement struct {
	ID         string  `gorm:"primaryKey;type:varchar(36)"`
	AdminID    *string `gorm:"type:varchar(36)"`
	Title      string
	Body       string
	Link       *string
	Status     string
	Total      int
	Sent       int
	CreatedAt  time.Time
	FinishedAt *time.Time
}

func (a *Announcement) BeforeCreate(_ *gorm.DB) error {
	if a.ID == "" {
		a.ID = uuid.New().String()
	}
	return nil
}
