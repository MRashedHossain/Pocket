package db

import (
	"time"

	"github.com/MRashedHossain/pocket/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func Connect(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		// Warn only: per-statement Info logging added noticeable latency to the
		// dashboard, which fires a dozen aggregate queries per request.
		Logger:      logger.Default.LogMode(logger.Warn),
		PrepareStmt: true,
	})
	if err != nil {
		return nil, err
	}

	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(20)
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(time.Hour)
	}

	err = db.AutoMigrate(
		&models.User{},
		&models.UserSettings{},
		&models.ExpenseCategory{},
		&models.Expense{},
		&models.IncomeCategory{},
		&models.Income{},
		&models.Budget{},
		&models.Account{},
		&models.DebtCategory{},
		&models.Debt{},
		&models.Payment{},
		&models.Project{},
		&models.ProjectMember{},
		&models.Contribution{},
	)
	if err != nil {
		return nil, err
	}

	if err := Migrate(db); err != nil {
		return nil, err
	}
	return db, nil
}
