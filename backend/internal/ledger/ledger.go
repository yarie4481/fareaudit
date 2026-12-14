package ledger

import (
	"fmt"

	"github.com/yarie4481/fareaudit/internal/models"
	"gorm.io/gorm"
)

func EnsureOwnerAccount(db *gorm.DB, kind string, ownerType string, ownerID uint, code, name string) (models.LedgerAccount, error) {
	var acc models.LedgerAccount
	err := db.Where("code = ?", code).First(&acc).Error
	if err == nil {
		return acc, nil
	}
	acc = models.LedgerAccount{
		Code:      code,
		Name:      name,
		Kind:      kind,
		OwnerType: ownerType,
		OwnerID:   &ownerID,
	}
	if err := db.Create(&acc).Error; err != nil {
		return acc, err
	}
	return acc, nil
}

func companyAccount(db *gorm.DB, code string) (models.LedgerAccount, error) {
	var acc models.LedgerAccount
	err := db.Where("code = ?", code).First(&acc).Error
	return acc, err
}

// PostDoubleEntry writes two balancing rows. Idempotent via unique keys.
func PostDoubleEntry(db *gorm.DB, caseID, actionID uint, debitCode, creditCode string, amount int64, memo string) error {
	if amount <= 0 {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		debit, err := companyOrFind(tx, debitCode)
		if err != nil {
			return err
		}
		credit, err := companyOrFind(tx, creditCode)
		if err != nil {
			return err
		}
		cid, aid := caseID, actionID
		rows := []models.LedgerEntry{
			{
				AccountID: debit.ID, CaseID: &cid, ActionID: &aid,
				IdempotencyKey: fmt.Sprintf("a%d-debit", actionID),
				DebitSantim: amount, Memo: memo,
			},
			{
				AccountID: credit.ID, CaseID: &cid, ActionID: &aid,
				IdempotencyKey: fmt.Sprintf("a%d-credit", actionID),
				CreditSantim: amount, Memo: memo,
			},
		}
		for _, r := range rows {
			var existing models.LedgerEntry
			if err := tx.Where("idempotency_key = ?", r.IdempotencyKey).First(&existing).Error; err == nil {
				continue
			}
			if err := tx.Create(&r).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func companyOrFind(tx *gorm.DB, code string) (models.LedgerAccount, error) {
	var acc models.LedgerAccount
	if err := tx.Where("code = ?", code).First(&acc).Error; err != nil {
		return acc, fmt.Errorf("ledger account %s: %w", code, err)
	}
	return acc, nil
}

func ExecuteAction(db *gorm.DB, action models.ProposedAction, c models.Case) error {
	switch action.Type {
	case models.ActionRefundPassenger:
		if c.PassengerID == nil {
			return fmt.Errorf("no passenger")
		}
		paxCode := fmt.Sprintf("passenger-%d", *c.PassengerID)
		_, err := EnsureOwnerAccount(db, "passenger", "passenger", *c.PassengerID, paxCode, paxCode)
		if err != nil {
			return err
		}
		// company_loss debit, passenger credit
		return PostDoubleEntry(db, c.ID, action.ID, "company_loss", paxCode, action.AmountSantim, "passenger refund")
	case models.ActionRecoverDriver:
		if c.DriverID == nil {
			return fmt.Errorf("no driver")
		}
		drvCode := fmt.Sprintf("driver-%d", *c.DriverID)
		_, err := EnsureOwnerAccount(db, "driver", "driver", *c.DriverID, drvCode, drvCode)
		if err != nil {
			return err
		}
		return PostDoubleEntry(db, c.ID, action.ID, drvCode, "company_revenue", action.AmountSantim, "recover from driver")
	case models.ActionPayDriver:
		if c.DriverID == nil {
			return fmt.Errorf("no driver")
		}
		drvCode := fmt.Sprintf("driver-%d", *c.DriverID)
		_, err := EnsureOwnerAccount(db, "driver", "driver", *c.DriverID, drvCode, drvCode)
		if err != nil {
			return err
		}
		return PostDoubleEntry(db, c.ID, action.ID, "company_loss", drvCode, action.AmountSantim, "pay driver")
	default:
		// warn/review/dismiss: no money movement
		return nil
	}
}
