package seed

import (
	"encoding/json"

	"github.com/yarie4481/fareaudit/internal/auth"
	"github.com/yarie4481/fareaudit/internal/models"
	"gorm.io/gorm"
)

func Run(db *gorm.DB) error {
	if err := seedUsers(db); err != nil {
		return err
	}
	if err := seedPeople(db); err != nil {
		return err
	}
	if err := seedPolicy(db); err != nil {
		return err
	}
	if err := seedSettings(db); err != nil {
		return err
	}
	return seedLedgerAccounts(db)
}

func seedUsers(db *gorm.DB) error {
	users := []struct {
		Email, Name, Password string
		Role                  models.Role
	}{
		{"operator@fareaudit.local", "Sara Operator", "operator123", models.RoleOperator},
		{"supervisor@fareaudit.local", "Kidus Supervisor", "supervisor123", models.RoleSupervisor},
	}
	for _, u := range users {
		var existing models.User
		err := db.Where("email = ?", u.Email).First(&existing).Error
		if err == nil {
			continue
		}
		hash, err := auth.HashPassword(u.Password)
		if err != nil {
			return err
		}
		if err := db.Create(&models.User{
			Email:        u.Email,
			Name:         u.Name,
			PasswordHash: hash,
			Role:         u.Role,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedPeople(db *gorm.DB) error {
	drivers := []models.Driver{
		{Code: "DRV-001", Name: "Abebe Tadesse", Phone: "+251911000001", Language: "am"},
		{Code: "DRV-002", Name: "Helen Bekele", Phone: "+251911000002", Language: "en"},
		{Code: "DRV-003", Name: "Mulugeta Alemu", Phone: "+251911000003", Language: "am"},
		{Code: "DRV-004", Name: "Sara Getachew", Phone: "+251911000004", Language: "en"},
	}
	for _, d := range drivers {
		var existing models.Driver
		if err := db.Where("code = ?", d.Code).First(&existing).Error; err == nil {
			continue
		}
		if err := db.Create(&d).Error; err != nil {
			return err
		}
	}
	passengers := []models.Passenger{
		{Code: "PAX-001", Name: "Yonas Hailu", Email: "yonas.demo@example.com", Phone: "+251922000001", Language: "en"},
		{Code: "PAX-002", Name: "Marta Kebede", Email: "marta.demo@example.com", Phone: "+251922000002", Language: "am"},
		{Code: "PAX-003", Name: "Daniel Worku", Email: "daniel.demo@example.com", Phone: "+251922000003", Language: "en"},
		{Code: "PAX-004", Name: "Liya Tesfaye", Email: "liya.demo@example.com", Phone: "+251922000004", Language: "am"},
	}
	for _, p := range passengers {
		var existing models.Passenger
		if err := db.Where("code = ?", p.Code).First(&existing).Error; err == nil {
			continue
		}
		if err := db.Create(&p).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedPolicy(db *gorm.DB) error {
	rules := []models.PolicyRule{
		{Code: "P1", Title: "GPS fault", Body: "GPS fault: the passenger pays the fare for the cleaned distance. The company covers the difference. The driver is not penalised.", Active: true},
		{Code: "P2", Title: "Detour", Body: "Detour of more than 25% with no rain or road reason: the passenger pays the fare of the expected route. The difference is recovered from the driver, and the driver gets a warning.", Active: true},
		{Code: "P3", Title: "Repeat detour", Body: "Three detour cases in 30 days: the driver is sent for review.", Active: true},
		{Code: "P4", Title: "Fare mismatch", Body: "Fare differs from the tariff: the difference is corrected, the company covers it, and the case is marked as a system fault.", Active: true},
		{Code: "P5", Title: "Under-recorded distance", Body: "Recorded distance far below the expected route: the driver is paid the difference. The passenger is not charged more.", Active: true},
		{Code: "P6", Title: "Rain delay", Body: "Slow trip in rain or heavy traffic with a normal route: no refund. The reason is explained to the passenger.", Active: true},
		{Code: "P7", Title: "Frequent refunds", Body: "A passenger with more than three refunds in 30 days gets no automatic refund. An operator decides.", Active: true},
	}
	for _, r := range rules {
		var existing models.PolicyRule
		if err := db.Where("code = ?", r.Code).First(&existing).Error; err == nil {
			continue
		}
		if err := db.Create(&r).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedSettings(db *gorm.DB) error {
	defaults := map[string]any{
		"distance_pct":          0.25,
		"distance_min_m":        1000,
		"gps_jump_kmh":          150,
		"fare_pct":              0.05,
		"duration_factor":       2.0,
		"rain_duration_factor":  2.5,
		"auto_refund_max_birr":  100,
		"auto_refund_confidence": 0.85,
		"operator_refund_max_birr": 300,
	}
	for k, v := range defaults {
		var existing models.Setting
		if err := db.Where("key = ?", k).First(&existing).Error; err == nil {
			continue
		}
		raw, _ := json.Marshal(v)
		if err := db.Create(&models.Setting{Key: k, Value: string(raw)}).Error; err != nil {
			return err
		}
	}
	return nil
}

func seedLedgerAccounts(db *gorm.DB) error {
	accounts := []models.LedgerAccount{
		{Code: "company_revenue", Name: "Company revenue", Kind: "company_revenue"},
		{Code: "company_loss", Name: "Company losses", Kind: "company_loss"},
	}
	for _, a := range accounts {
		var existing models.LedgerAccount
		if err := db.Where("code = ?", a.Code).First(&existing).Error; err == nil {
			continue
		}
		if err := db.Create(&a).Error; err != nil {
			return err
		}
	}
	return nil
}
