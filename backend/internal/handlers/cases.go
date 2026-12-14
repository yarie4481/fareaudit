package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yarie4481/fareaudit/internal/ledger"
	"github.com/yarie4481/fareaudit/internal/models"
	"github.com/yarie4481/fareaudit/internal/notify"
	"github.com/yarie4481/fareaudit/internal/telegram"
)

type ApprovalAPI struct {
	API
	Email *notify.EmailSender
	TG    *telegram.Bot
}

func (a *ApprovalAPI) ApproveCase(c *gin.Context) {
	var caseRow models.Case
	if err := a.DB.Preload("Passenger").Preload("Driver").First(&caseRow, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "case not found"})
		return
	}
	role, _ := c.Get("role")
	r := role.(models.Role)
	if caseRow.Status != models.CaseStatusPendingApproval {
		c.JSON(http.StatusBadRequest, gin.H{"error": "case is not waiting for approval"})
		return
	}
	if caseRow.AutonomyRequired == models.AutonomySupervisor && r != models.RoleSupervisor {
		c.JSON(http.StatusForbidden, gin.H{"error": "supervisor approval required"})
		return
	}

	var actions []models.ProposedAction
	a.DB.Where("case_id = ? AND status = ?", caseRow.ID, models.ActionProposed).Find(&actions)
	type mailJob struct {
		caseID  uint
		to      string
		subject string
		body    string
	}
	var mails []mailJob
	passengerDraft := ""
	driverDraft := ""
	for _, act := range actions {
		if err := ledger.ExecuteAction(a.DB, act, caseRow); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		act.Status = models.ActionExecuted
		a.DB.Save(&act)

		switch act.Type {
		case models.ActionRefundPassenger, models.ActionDismiss:
			if act.MessageDraft != "" && passengerDraft == "" {
				passengerDraft = act.MessageDraft
			}
			if act.MessageDraft != "" && caseRow.Passenger != nil && caseRow.Passenger.Email != "" {
				mails = append(mails, mailJob{
					caseID:  caseRow.ID,
					to:      caseRow.Passenger.Email,
					subject: "FareAudit case update",
					body:    act.MessageDraft,
				})
			}
		case models.ActionWarnDriver, models.ActionRecoverDriver, models.ActionPayDriver, models.ActionReviewDriver:
			if act.MessageDraft != "" && driverDraft == "" {
				driverDraft = act.MessageDraft
			}
		}
	}

	now := time.Now().UTC()
	caseRow.Status = models.CaseStatusClosed
	caseRow.ClosedAt = &now
	a.DB.Save(&caseRow)

	paxMsg := buildApprovedPassengerMsg(caseRow, actions, passengerDraft)
	drvMsg := buildApprovedDriverMsg(caseRow, driverDraft)
	_ = a.DB.Create(&models.CaseMessage{
		CaseID: caseRow.ID, Sender: "operator", Body: paxMsg, Language: caseRow.Language,
	}).Error

	// Never block the HTTP response on email/Telegram.
	email := a.Email
	tg := a.TG
	pax := caseRow.Passenger
	drv := caseRow.Driver
	caseID := caseRow.ID
	go func() {
		if email != nil {
			for _, m := range mails {
				id := m.caseID
				if err := email.Send(&id, m.to, m.subject, m.body); err != nil {
					log.Printf("approve email case #%d: %v", m.caseID, err)
				}
			}
		}
		if tg != nil && tg.Enabled() {
			id := caseID
			if pax != nil && pax.TelegramChatID != "" {
				if err := tg.SendForCase(&id, pax.TelegramChatID, paxMsg); err != nil {
					log.Printf("approve telegram passenger case #%d: %v", caseID, err)
				}
			}
			if drv != nil && drv.TelegramChatID != "" && drvMsg != "" {
				if err := tg.SendForCase(&id, drv.TelegramChatID, drvMsg); err != nil {
					log.Printf("approve telegram driver case #%d: %v", caseID, err)
				}
			}
		}
	}()

	c.JSON(http.StatusOK, gin.H{"case": caseRow, "actions_executed": len(actions)})
}

func (a *ApprovalAPI) RejectCase(c *gin.Context) {
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&body)
	var caseRow models.Case
	if err := a.DB.Preload("Passenger").First(&caseRow, c.Param("id")).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "case not found"})
		return
	}
	role, _ := c.Get("role")
	r := role.(models.Role)
	if caseRow.AutonomyRequired == models.AutonomySupervisor && r != models.RoleSupervisor {
		c.JSON(http.StatusForbidden, gin.H{"error": "supervisor approval required"})
		return
	}
	if caseRow.Status != models.CaseStatusPendingApproval {
		c.JSON(http.StatusBadRequest, gin.H{"error": "case is not waiting for approval"})
		return
	}
	a.DB.Model(&models.ProposedAction{}).Where("case_id = ? AND status = ?", caseRow.ID, models.ActionProposed).
		Update("status", models.ActionRejected)
	now := time.Now().UTC()
	caseRow.Status = models.CaseStatusRejected
	caseRow.ClosedAt = &now
	if body.Reason != "" {
		caseRow.Explanation = caseRow.Explanation + "\nRejected: " + body.Reason
	}
	a.DB.Save(&caseRow)

	reason := body.Reason
	if reason == "" {
		reason = "closed without refund"
	}
	paxMsg := fmt.Sprintf("Case #%d update: Not approved.\n%s", caseRow.ID, reason)
	_ = a.DB.Create(&models.CaseMessage{
		CaseID: caseRow.ID, Sender: "operator", Body: paxMsg, Language: caseRow.Language,
	}).Error

	tg := a.TG
	pax := caseRow.Passenger
	caseID := caseRow.ID
	go func() {
		if tg != nil && tg.Enabled() && pax != nil && pax.TelegramChatID != "" {
			id := caseID
			if err := tg.SendForCase(&id, pax.TelegramChatID, paxMsg); err != nil {
				log.Printf("reject telegram passenger case #%d: %v", caseID, err)
			}
		}
	}()

	c.JSON(http.StatusOK, gin.H{"case": caseRow})
}

func buildApprovedPassengerMsg(caseRow models.Case, actions []models.ProposedAction, draft string) string {
	draft = strings.TrimSpace(strings.ReplaceAll(draft, "(pending approval)", ""))
	draft = strings.TrimSpace(strings.ReplaceAll(draft, "pending approval", "approved"))
	var refund int64
	for _, a := range actions {
		if a.Type == models.ActionRefundPassenger && a.AmountSantim > 0 {
			refund += a.AmountSantim
		}
	}
	head := fmt.Sprintf("Case #%d update: Approved.", caseRow.ID)
	if refund > 0 {
		head += fmt.Sprintf(" Refund: %.2f ETB.", float64(refund)/100)
	}
	if draft != "" {
		return head + "\n" + draft
	}
	cause := caseRow.Cause
	if cause == "" {
		cause = "reviewed"
	}
	return fmt.Sprintf("%s\nWe finished reviewing your complaint (%s).", head, cause)
}

func buildApprovedDriverMsg(caseRow models.Case, draft string) string {
	draft = strings.TrimSpace(draft)
	if draft == "" {
		return ""
	}
	return fmt.Sprintf("Case #%d update: Approved.\n%s", caseRow.ID, draft)
}

func (a *API) ListPolicy(c *gin.Context) {
	var rules []models.PolicyRule
	a.DB.Order("code asc").Find(&rules)
	c.JSON(http.StatusOK, gin.H{"rules": rules})
}

func (a *API) ListFailedJobs(c *gin.Context) {
	var jobs []models.Job
	a.DB.Where("status = ?", models.JobFailed).Order("id desc").Limit(50).Find(&jobs)
	c.JSON(http.StatusOK, gin.H{"jobs": jobs})
}
