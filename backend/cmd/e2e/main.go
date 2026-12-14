package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/yarie4481/fareaudit/internal/config"
	"github.com/yarie4481/fareaudit/internal/db"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/simulator"
	"github.com/yarie4481/fareaudit/internal/telegram"
)

func main() {
	_ = godotenv.Load("../.env")
	_ = godotenv.Load(".env")
	cfg, err := config.Load()
	must(err)
	gdb, err := db.Connect(cfg.DatabaseURL)
	must(err)

	fmt.Println("=== FareAudit E2E dry run ===")

	// 1) Simulator
	gen, err := simulator.Generate(gdb, simulator.GenerateRequest{Count: 1, Fault: "wrong_fare"})
	must(err)
	var trip models.Trip
	must(gdb.First(&trip, gen.TripIDs[0]).Error)
	fmt.Printf("1) Simulator OK trip=%s fault=%s\n", trip.ExternalID, trip.HiddenFaultLabel)

	// 2) Telegram complaint (reuse real chat if available)
	chatID := ""
	var p models.Passenger
	if err := gdb.Where("telegram_chat_id <> ''").Order("id asc").First(&p).Error; err == nil {
		chatID = p.TelegramChatID
	}
	if chatID == "" {
		chatID = "e2e-local-chat"
		fmt.Println("2) No real Telegram chat found; using local chat id (reply may skip)")
	} else {
		fmt.Printf("2) Using linked Telegram chat for passenger #%d\n", p.ID)
	}

	bot := telegram.New(cfg.TelegramBotToken, gdb)
	text := "My fare was too high on trip " + trip.ExternalID
	must(bot.HandleIncoming(chatID, text))

	var caseRow models.Case
	must(gdb.Where("source = ? AND trip_id = ?", models.CaseSourceComplaint, trip.ID).
		Order("id desc").First(&caseRow).Error)
	fmt.Printf("2) Telegram complaint OK case=#%d\n", caseRow.ID)

	// 3) Wait for worker/investigation via API (or run direct if jobs pending too long)
	base := "http://127.0.0.1:18080"
	token := login(base)
	fmt.Println("3) Waiting for inbox investigation...")
	deadline := time.Now().Add(90 * time.Second)
	for {
		detail := getCase(base, token, caseRow.ID)
		status, _ := detail["case"].(map[string]any)["status"].(string)
		cause, _ := detail["case"].(map[string]any)["cause"].(string)
		steps, _ := detail["steps"].([]any)
		if status == "pending_approval" && cause != "" {
			fmt.Printf("3) Inbox OK status=%s cause=%s steps=%d\n", status, cause, len(steps))
			actions, _ := detail["actions"].([]any)
			for _, a := range actions {
				am := a.(map[string]any)
				fmt.Printf("   action=%v amount_santim=%v\n", am["type"], am["amount_santim"])
			}
			break
		}
		if time.Now().After(deadline) {
			// kick investigate once
			fmt.Println("3) Timeout waiting worker; forcing investigate")
			_, err := postJSON(base+"/internal/jobs/investigate", map[string]any{"case_id": caseRow.ID}, map[string]string{
				"X-Internal-Secret": cfg.InternalJobSecret,
			})
			must(err)
			time.Sleep(8 * time.Second)
			detail = getCase(base, token, caseRow.ID)
			status, _ = detail["case"].(map[string]any)["status"].(string)
			cause, _ = detail["case"].(map[string]any)["cause"].(string)
			steps, _ = detail["steps"].([]any)
			fmt.Printf("3) After force status=%s cause=%s steps=%d\n", status, cause, len(steps))
			break
		}
		time.Sleep(2 * time.Second)
	}

	// 4) Approve
	_, err = postJSON(fmt.Sprintf("%s/api/cases/%d/approve", base, caseRow.ID), map[string]any{}, map[string]string{
		"Authorization": "Bearer " + token,
	})
	must(err)
	detail := getCase(base, token, caseRow.ID)
	status, _ := detail["case"].(map[string]any)["status"].(string)
	fmt.Printf("4) Approve OK status=%s\n", status)

	var ledgerCount int64
	gdb.Model(&models.LedgerEntry{}).Where("case_id = ?", caseRow.ID).Count(&ledgerCount)
	fmt.Printf("4) Ledger entries for case: %d\n", ledgerCount)
	fmt.Println("=== E2E PASS ===")
	fmt.Printf("Open UI case: http://localhost:3000/cases/%d\n", caseRow.ID)
}

func login(base string) string {
	raw, err := postJSON(base+"/api/auth/login", map[string]any{
		"email":    "operator@fareaudit.local",
		"password": "operator123",
	}, nil)
	must(err)
	var out struct {
		Token string `json:"token"`
	}
	must(json.Unmarshal(raw, &out))
	if out.Token == "" {
		must(fmt.Errorf("empty token"))
	}
	return out.Token
}

func getCase(base, token string, id uint) map[string]any {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/cases/%d", base, id), nil)
	must(err)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	must(err)
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		must(fmt.Errorf("get case: %s", string(b)))
	}
	var out map[string]any
	must(json.Unmarshal(b, &out))
	return out
}

func postJSON(url string, body any, headers map[string]string) ([]byte, error) {
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return b, fmt.Errorf("%s => %s", url, string(b))
	}
	return b, nil
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "E2E FAIL:", err)
		os.Exit(1)
	}
}
