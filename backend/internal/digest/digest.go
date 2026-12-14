package digest

import (
	"fmt"
	"time"

	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/notify"
	"github.com/yarie4481/fareaudit/internal/telegram"
	"gorm.io/gorm"
)

func Build(db *gorm.DB) (string, error) {
	since := time.Now().UTC().Truncate(24 * time.Hour)
	var trips, flagged, opened, closed int64
	var overcharge, refunded int64
	db.Model(&models.Trip{}).Where("created_at >= ?", since).Count(&trips)
	db.Model(&models.Trip{}).Where("created_at >= ? AND status = ?", since, models.TripStatusFlagged).Count(&flagged)
	db.Model(&models.Case{}).Where("created_at >= ?", since).Count(&opened)
	db.Model(&models.Case{}).Where("closed_at >= ?", since).Count(&closed)
	db.Model(&models.Case{}).Where("created_at >= ?", since).Select("COALESCE(SUM(overcharge_santim),0)").Scan(&overcharge)
	db.Model(&models.ProposedAction{}).
		Where("updated_at >= ? AND status = ? AND type = ?", since, models.ActionExecuted, models.ActionRefundPassenger).
		Select("COALESCE(SUM(amount_santim),0)").Scan(&refunded)

	msg := fmt.Sprintf(`FareAudit daily digest (%s UTC)
Trips checked: %d
Trips flagged: %d
Cases opened: %d
Cases closed: %d
Overcharge found: %.2f ETB
Refunds executed: %.2f ETB
`, since.Format("2006-01-02"), trips, flagged, opened, closed, float64(overcharge)/100.0, float64(refunded)/100.0)
	return msg, nil
}

func Send(db *gorm.DB, email *notify.EmailSender, tg *telegram.Bot, opsChat, mailTo string) error {
	body, err := Build(db)
	if err != nil {
		return err
	}
	if email != nil && mailTo != "" {
		_ = email.Send(nil, mailTo, "FareAudit daily digest", body)
	}
	if tg != nil && tg.Enabled() && opsChat != "" {
		_ = tg.Send(opsChat, body)
	}
	return nil
}
