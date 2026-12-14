package agent

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/yarie4481/fareaudit/internal/models"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

const PromptVersion = "v2.0"
const MaxSteps = 8

type Engine struct {
	DB      *gorm.DB
	Gemini  *Gemini
	Tools   *ToolRuntime
}

type Resolution struct {
	Cause         string           `json:"cause"`
	Confidence    float64          `json:"confidence"`
	Explanation   string           `json:"explanation"`
	PolicyRule    string           `json:"policy_rule"`
	PassengerMsg  string           `json:"passenger_msg"`
	DriverMsg     string           `json:"driver_msg"`
	Actions       []ProposedAction `json:"actions"`
}

type ProposedAction struct {
	Type         string `json:"type"`
	AmountSantim int64  `json:"amount_santim"`
}

func (e *Engine) Investigate(caseID uint) error {
	var c models.Case
	if err := e.DB.Preload("Trip").First(&c, caseID).Error; err != nil {
		return err
	}
	e.DB.Model(&c).Update("status", models.CaseStatusInvestigating)

	run := models.AgentRun{
		CaseID:        caseID,
		PromptVersion: PromptVersion,
		ModelName:     e.Gemini.Model,
		Status:        "running",
		StartedAt:     time.Now().UTC(),
	}
	if err := e.DB.Create(&run).Error; err != nil {
		return err
	}

	if !e.Gemini.Enabled() {
		res := heuristicResolution(c)
		if err := e.applyResolution(caseID, run.ID, res); err != nil {
			return err
		}
		now := time.Now().UTC()
		e.DB.Model(&run).Updates(map[string]any{"status": "heuristic", "finished_at": &now, "steps_used": 0})
		return nil
	}

	system := `You are FareAudit, an AI trip dispute and fare audit analyst for a ride-hailing company in Addis Ababa.
Investigate the current case using tools. Never invent money amounts: call recalculate_fare.
Choose cause from: gps_fault, detour, fare_mismatch, rain_delay, underpay, unjustified, unclear.
Name the policy rule code you used (P1-P7).
Finish by calling propose_resolution.
Actions allowed: refund_passenger, recover_driver, pay_driver, warn_driver, review_driver, dismiss, escalate.
Keep passenger_msg and driver_msg short and clear. Use Amharic if the case language is am, otherwise English.`

	contents := []Content{{
		Role: "user",
		Parts: []Part{{Text: fmt.Sprintf("Investigate case_id=%d. Flag reasons: %s. Overcharge santim estimated by backend: %d. Language: %s",
			caseID, string(c.FlagReasons), c.OverchargeSantim, c.Language)}},
	}}

	tools := ToolDeclarations()
	tokensIn, tokensOut := 0, 0

	for step := 0; step < MaxSteps; step++ {
		content, tin, tout, err := e.Gemini.Generate(system, contents, tools)
		tokensIn += tin
		tokensOut += tout
		if err != nil {
			e.failRun(run.ID, err.Error())
			return e.applyResolution(caseID, run.ID, heuristicResolution(c))
		}
		contents = append(contents, content)

		var calls []FunctionCall
		for _, p := range content.Parts {
			if p.FunctionCall != nil {
				calls = append(calls, *p.FunctionCall)
			}
		}
		if len(calls) == 0 {
			// model replied with text only; force heuristic
			break
		}

		responseParts := []Part{}
		finished := false
		var final Resolution

		for _, call := range calls {
			start := time.Now()
			result, done, res, err := e.dispatch(caseID, call)
			dur := int(time.Since(start).Milliseconds())
			outRaw, _ := json.Marshal(result)
			inRaw := call.Args
			if inRaw == nil {
				inRaw = json.RawMessage(`{}`)
			}
			_ = e.DB.Create(&models.AgentStep{
				RunID:      run.ID,
				CaseID:     caseID,
				StepIndex:  step,
				ToolName:   call.Name,
				InputJSON:  datatypes.JSON(inRaw),
				OutputJSON: datatypes.JSON(outRaw),
				DurationMS: dur,
			}).Error

			if err != nil {
				result = map[string]any{"error": err.Error()}
			}
			fr := &FunctionResponse{Name: call.Name, Response: result, ID: call.ID}
			responseParts = append(responseParts, Part{FunctionResponse: fr})
			if done {
				finished = true
				final = res
			}
		}

		contents = append(contents, Content{Role: "user", Parts: responseParts})
		if finished {
			if err := e.applyResolution(caseID, run.ID, final); err != nil {
				return err
			}
			now := time.Now().UTC()
			e.DB.Model(&run).Updates(map[string]any{
				"status":      "done",
				"steps_used":  step + 1,
				"tokens_in":   tokensIn,
				"tokens_out":  tokensOut,
				"finished_at": &now,
			})
			return nil
		}
	}

	res := heuristicResolution(c)
	_ = e.applyResolution(caseID, run.ID, res)
	now := time.Now().UTC()
	e.DB.Model(&run).Updates(map[string]any{
		"status": "timeout_heuristic", "steps_used": MaxSteps, "tokens_in": tokensIn, "tokens_out": tokensOut, "finished_at": &now,
	})
	return nil
}

func (e *Engine) dispatch(caseID uint, call FunctionCall) (any, bool, Resolution, error) {
	switch call.Name {
	case "get_trip":
		r, err := e.Tools.GetTrip(caseID)
		return r, false, Resolution{}, err
	case "get_route":
		r, err := e.Tools.GetRoute(caseID)
		return r, false, Resolution{}, err
	case "get_weather":
		r, err := e.Tools.GetWeather(caseID)
		return r, false, Resolution{}, err
	case "get_driver_history":
		r, err := e.Tools.GetDriverHistory(caseID)
		return r, false, Resolution{}, err
	case "get_passenger_history":
		r, err := e.Tools.GetPassengerHistory(caseID)
		return r, false, Resolution{}, err
	case "get_policy":
		r, err := e.Tools.GetPolicy()
		return r, false, Resolution{}, err
	case "recalculate_fare":
		var args struct {
			DistanceM int `json:"distance_m"`
			DurationS int `json:"duration_s"`
		}
		_ = json.Unmarshal(call.Args, &args)
		r, err := e.Tools.RecalculateFare(args.DistanceM, args.DurationS, 0, 0, 0)
		return r, false, Resolution{}, err
	case "propose_resolution":
		var res Resolution
		if err := json.Unmarshal(call.Args, &res); err != nil {
			return map[string]any{"error": err.Error()}, false, Resolution{}, err
		}
		return map[string]any{"ok": true}, true, res, nil
	default:
		return map[string]any{"error": "unknown tool"}, false, Resolution{}, fmt.Errorf("unknown tool %s", call.Name)
	}
}

func (e *Engine) applyResolution(caseID uint, runID uint, res Resolution) error {
	var c models.Case
	if err := e.DB.Preload("Trip").First(&c, caseID).Error; err != nil {
		return err
	}

	// Cap refund to backend overcharge.
	maxRefund := c.OverchargeSantim
	if c.Trip != nil && c.Trip.CorrectedFareSantim > 0 {
		diff := c.Trip.ChargedFareSantim - c.Trip.CorrectedFareSantim
		if diff > 0 {
			maxRefund = diff
		}
	}

	autonomy := models.AutonomyOperator
	for i := range res.Actions {
		if res.Actions[i].Type == "refund_passenger" {
			if res.Actions[i].AmountSantim <= 0 || res.Actions[i].AmountSantim > maxRefund {
				res.Actions[i].AmountSantim = maxRefund
			}
			birr := float64(res.Actions[i].AmountSantim) / 100.0
			if birr <= 100 && res.Confidence >= 0.85 && (res.Cause == "gps_fault" || res.Cause == "fare_mismatch" || res.Cause == "detour") {
				autonomy = models.AutonomyAgent
			}
			if birr > 300 {
				autonomy = models.AutonomySupervisor
			}
		}
		if res.Actions[i].Type == "review_driver" {
			autonomy = models.AutonomySupervisor
		}
	}

	c.Cause = res.Cause
	c.Confidence = res.Confidence
	c.Explanation = res.Explanation
	c.PolicyRuleCode = res.PolicyRule
	c.AutonomyRequired = autonomy
	c.Status = models.CaseStatusPendingApproval
	if err := e.DB.Save(&c).Error; err != nil {
		return err
	}

	// Replace previous proposals.
	e.DB.Where("case_id = ?", caseID).Delete(&models.ProposedAction{})
	for i, a := range res.Actions {
		msg := res.PassengerMsg
		if a.Type == "warn_driver" || a.Type == "recover_driver" || a.Type == "pay_driver" || a.Type == "review_driver" {
			msg = res.DriverMsg
		}
		pa := models.ProposedAction{
			CaseID:         caseID,
			Type:           models.ActionType(a.Type),
			AmountSantim:   a.AmountSantim,
			MessageDraft:   msg,
			IdempotencyKey: fmt.Sprintf("case-%d-run-%d-action-%d", caseID, runID, i),
			Status:         models.ActionProposed,
		}
		if err := e.DB.Create(&pa).Error; err != nil {
			return err
		}
	}

	if res.PassengerMsg != "" {
		_ = e.DB.Create(&models.CaseMessage{CaseID: caseID, Sender: "agent", Body: res.PassengerMsg, Language: c.Language}).Error
	}
	return nil
}

func (e *Engine) failRun(runID uint, msg string) {
	now := time.Now().UTC()
	e.DB.Model(&models.AgentRun{}).Where("id = ?", runID).Updates(map[string]any{
		"status": "error:" + msg, "finished_at": &now,
	})
}

func heuristicResolution(c models.Case) Resolution {
	reasons := []string{}
	_ = json.Unmarshal(c.FlagReasons, &reasons)
	cause := "unclear"
	rule := "P4"
	actions := []ProposedAction{}

	has := func(s string) bool {
		for _, r := range reasons {
			if r == s {
				return true
			}
		}
		return false
	}

	switch {
	case has("gps_jump"):
		cause = "gps_fault"
		rule = "P1"
		if c.OverchargeSantim > 0 {
			actions = append(actions, ProposedAction{Type: "refund_passenger", AmountSantim: c.OverchargeSantim})
		}
	case has("distance"):
		cause = "detour"
		rule = "P2"
		if c.OverchargeSantim > 0 {
			actions = append(actions, ProposedAction{Type: "refund_passenger", AmountSantim: c.OverchargeSantim})
			actions = append(actions, ProposedAction{Type: "recover_driver", AmountSantim: c.OverchargeSantim})
			actions = append(actions, ProposedAction{Type: "warn_driver"})
		}
	case has("fare"):
		cause = "fare_mismatch"
		rule = "P4"
		if c.OverchargeSantim > 0 {
			actions = append(actions, ProposedAction{Type: "refund_passenger", AmountSantim: c.OverchargeSantim})
		}
	case has("duration"):
		cause = "rain_delay"
		rule = "P6"
		actions = append(actions, ProposedAction{Type: "dismiss"})
	default:
		actions = append(actions, ProposedAction{Type: "escalate"})
	}

	birr := float64(c.OverchargeSantim) / 100.0
	return Resolution{
		Cause:        cause,
		Confidence:   0.7,
		Explanation:  fmt.Sprintf("Heuristic resolution from failed checks: %v. Estimated overcharge %.2f birr.", reasons, birr),
		PolicyRule:   rule,
		PassengerMsg: fmt.Sprintf("We reviewed your trip. Finding: %s. Proposed adjustment: %.2f ETB (pending approval).", cause, birr),
		DriverMsg:    fmt.Sprintf("Trip audit finding: %s. Please review the case details.", cause),
		Actions:      actions,
	}
}
