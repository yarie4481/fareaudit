package telegram

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/tripaudit"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type Bot struct {
	Token  string
	DB     *gorm.DB
	HTTP   *http.Client
	OnCase func(caseID uint) // optional: enqueue investigation
	offset int
}

func New(token string, db *gorm.DB) *Bot {
	return &Bot{
		Token: token,
		DB:    db,
		HTTP:  &http.Client{Timeout: 45 * time.Second},
	}
}

func (b *Bot) Enabled() bool {
	return b != nil && b.Token != ""
}

func (b *Bot) apiURL(method string) string {
	return "https://api.telegram.org/bot" + b.Token + "/" + method
}

func (b *Bot) Send(chatID, text string) error {
	return b.SendForCase(nil, chatID, text)
}

func (b *Bot) SendForCase(caseID *uint, chatID, text string) error {
	if !b.Enabled() || chatID == "" {
		return fmt.Errorf("telegram not configured")
	}
	form := url.Values{}
	form.Set("chat_id", chatID)
	form.Set("text", text)
	resp, err := b.HTTP.PostForm(b.apiURL("sendMessage"), form)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("telegram send: %s", string(body))
	}
	_ = b.DB.Create(&models.Notification{
		CaseID:  caseID,
		Channel: "telegram",
		ToAddr:  chatID,
		Body:    text,
		Status:  "sent",
	}).Error
	return nil
}

func (b *Bot) StartPolling() {
	if !b.Enabled() {
		log.Println("telegram: disabled (no token)")
		return
	}
	go func() {
		log.Println("telegram: long polling started")
		for {
			if err := b.pollOnce(); err != nil {
				log.Printf("telegram poll: %v", err)
				time.Sleep(3 * time.Second)
			}
		}
	}()
}

type update struct {
	UpdateID int `json:"update_id"`
	Message  *struct {
		MessageID int `json:"message_id"`
		Text      string `json:"text"`
		Chat      struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		From *struct {
			ID        int64  `json:"id"`
			FirstName string `json:"first_name"`
			Username  string `json:"username"`
		} `json:"from"`
	} `json:"message"`
}

func (b *Bot) pollOnce() error {
	u := b.apiURL("getUpdates") + "?timeout=25&offset=" + strconv.Itoa(b.offset)
	resp, err := b.HTTP.Get(u)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var payload struct {
		OK     bool     `json:"ok"`
		Result []update `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return err
	}
	for _, up := range payload.Result {
		b.offset = up.UpdateID + 1
		if up.Message == nil || strings.TrimSpace(up.Message.Text) == "" {
			continue
		}
		chatID := strconv.FormatInt(up.Message.Chat.ID, 10)
		text := strings.TrimSpace(up.Message.Text)
		if err := b.handleMessage(chatID, text); err != nil {
			log.Printf("telegram handle: %v", err)
			_ = b.Send(chatID, "Sorry, I could not process that. Please send your trip code (for example SIM-...) or describe the fare problem.")
		}
	}
	return nil
}

// HandleIncoming processes one user message (used by polling and local e2e).
func (b *Bot) HandleIncoming(chatID, text string) error {
	return b.handleMessage(chatID, text)
}

func (b *Bot) handleMessage(chatID, text string) error {
	lower := strings.ToLower(text)
	if lower == "/start" || lower == "hi" || lower == "hello" {
		return b.Send(chatID, "Welcome to FareAudit.\nSend a trip code (SIM-...) or describe a fare problem in English or Amharic.\nExample: My last trip fare was too high")
	}

	// Link chat to a known passenger/driver by phone-like codes later; for demo, attach to first passenger if unknown.
	pax, drv := b.findPersonByChat(chatID)
	if pax == nil && drv == nil {
		pax = b.ensureDemoPassenger(chatID)
	} else if pax != nil && pax.TelegramChatID == "" {
		pax.TelegramChatID = chatID
		b.DB.Save(pax)
	}

	// Waiting follow-up for an open awaiting_person case?
	var waiting models.Case
	err := b.DB.Where("status = ?", models.CaseStatusAwaitingPerson).
		Order("id desc").First(&waiting).Error
	if err == nil {
		_ = b.DB.Create(&models.CaseMessage{
			CaseID: waiting.ID, Sender: "passenger", Body: text, Language: "en",
		}).Error
		waiting.Status = models.CaseStatusOpen
		b.DB.Save(&waiting)
		if b.OnCase != nil {
			b.OnCase(waiting.ID)
		}
		return b.Send(chatID, "Thanks. I reopened case #"+strconv.Itoa(int(waiting.ID))+" for review.")
	}

	trip := b.findTripFromText(text)
	caseRow := models.Case{
		Source:           models.CaseSourceComplaint,
		Status:           models.CaseStatusOpen,
		AutonomyRequired: models.AutonomyOperator,
		Language:         detectLang(text),
		Explanation:      "Complaint received via Telegram: " + text,
	}
	reasonList := []string{"complaint"}

	if trip != nil {
		enriched, rep, err := tripaudit.EnrichTrip(b.DB, trip.ID, false)
		if err == nil {
			trip = &enriched
			reasonList = tripaudit.MergeReasons("complaint", rep.Reasons)
			caseRow.OverchargeSantim = rep.OverchargeSantim
		} else {
			caseRow.OverchargeSantim = max64(0, trip.ChargedFareSantim-trip.CorrectedFareSantim)
		}
		caseRow.TripID = &trip.ID
		caseRow.DriverID = &trip.DriverID
		caseRow.PassengerID = &trip.PassengerID
	} else if pax != nil {
		caseRow.PassengerID = &pax.ID
	} else if drv != nil {
		caseRow.DriverID = &drv.ID
	} else if p := b.ensureDemoPassenger(chatID); p != nil {
		caseRow.PassengerID = &p.ID
	}
	reasons, _ := json.Marshal(reasonList)
	caseRow.FlagReasons = datatypes.JSON(reasons)

	if err := b.DB.Create(&caseRow).Error; err != nil {
		return err
	}
	_ = b.DB.Create(&models.CaseMessage{
		CaseID: caseRow.ID, Sender: "passenger", Body: text, Language: caseRow.Language,
	}).Error

	payload, _ := json.Marshal(map[string]any{"case_id": caseRow.ID})
	_ = b.DB.Create(&models.Job{
		Type: "investigate_case", Payload: datatypes.JSON(payload),
		Status: models.JobPending, MaxAttempts: 5, RunAfter: time.Now().UTC(),
	}).Error

	msg := fmt.Sprintf("Complaint received. Case #%d is opened.", caseRow.ID)
	if trip != nil {
		msg += " Linked trip: " + trip.ExternalID + "."
	} else {
		msg += " If you have a trip code, send it next."
	}
	if err := b.Send(chatID, msg); err != nil {
		log.Printf("telegram reply failed for case #%d: %v", caseRow.ID, err)
	}
	return nil
}

func (b *Bot) findPersonByChat(chatID string) (*models.Passenger, *models.Driver) {
	var p models.Passenger
	if err := b.DB.Where("telegram_chat_id = ?", chatID).First(&p).Error; err == nil {
		return &p, nil
	}
	var d models.Driver
	if err := b.DB.Where("telegram_chat_id = ?", chatID).First(&d).Error; err == nil {
		return nil, &d
	}
	return nil, nil
}

func (b *Bot) ensureDemoPassenger(chatID string) *models.Passenger {
	var p models.Passenger
	if err := b.DB.Where("telegram_chat_id = ?", chatID).First(&p).Error; err == nil {
		return &p
	}
	// Attach chat to first passenger for demo convenience.
	if err := b.DB.Order("id asc").First(&p).Error; err != nil {
		return nil
	}
	p.TelegramChatID = chatID
	b.DB.Save(&p)
	return &p
}

func (b *Bot) findTripFromText(text string) *models.Trip {
	fields := strings.Fields(text)
	for _, f := range fields {
		f = strings.Trim(f, ".,;:!?")
		if strings.HasPrefix(strings.ToUpper(f), "SIM-") || strings.HasPrefix(strings.ToUpper(f), "TRIP-") {
			var trip models.Trip
			if err := b.DB.Where("external_id = ?", f).First(&trip).Error; err == nil {
				return &trip
			}
		}
	}
	// fallback: latest trip of any kind for demo if text mentions fare/overcharge keywords
	lower := strings.ToLower(text)
	if strings.Contains(lower, "fare") || strings.Contains(lower, "overcharge") || strings.Contains(lower, "refund") ||
		strings.Contains(lower, "ዋጋ") || strings.Contains(lower, "ክፍያ") {
		var trip models.Trip
		if err := b.DB.Order("id desc").First(&trip).Error; err == nil {
			return &trip
		}
	}
	return nil
}

func detectLang(text string) string {
	for _, r := range text {
		if r >= 0x1200 && r <= 0x137F {
			return "am"
		}
	}
	return "en"
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
