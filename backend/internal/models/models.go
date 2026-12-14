package models

import (
	"time"

	"gorm.io/datatypes"
)

type Role string

const (
	RoleOperator   Role = "operator"
	RoleSupervisor Role = "supervisor"
)

type User struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	Email        string    `gorm:"uniqueIndex;size:160;not null" json:"email"`
	PasswordHash string    `gorm:"size:255;not null" json:"-"`
	Name         string    `gorm:"size:120;not null" json:"name"`
	Role         Role      `gorm:"size:32;not null" json:"role"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Driver struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	Code           string    `gorm:"uniqueIndex;size:32;not null" json:"code"`
	Name           string    `gorm:"size:120;not null" json:"name"`
	Phone          string    `gorm:"size:40" json:"phone"`
	TelegramChatID string    `gorm:"size:64" json:"telegram_chat_id"`
	Language       string    `gorm:"size:16;default:en" json:"language"`
	CreatedAt      time.Time `json:"created_at"`
}

type Passenger struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	Code           string    `gorm:"uniqueIndex;size:32;not null" json:"code"`
	Name           string    `gorm:"size:120;not null" json:"name"`
	Email          string    `gorm:"size:160" json:"email"`
	Phone          string    `gorm:"size:40" json:"phone"`
	TelegramChatID string    `gorm:"size:64" json:"telegram_chat_id"`
	Language       string    `gorm:"size:16;default:en" json:"language"`
	CreatedAt      time.Time `json:"created_at"`
}

type TripStatus string

const (
	TripStatusReceived TripStatus = "received"
	TripStatusClean    TripStatus = "clean"
	TripStatusFlagged  TripStatus = "flagged"
)

type Trip struct {
	ID                 uint           `gorm:"primaryKey" json:"id"`
	ExternalID         string         `gorm:"uniqueIndex;size:64;not null" json:"external_id"`
	DriverID           uint           `gorm:"index;not null" json:"driver_id"`
	PassengerID        uint           `gorm:"index;not null" json:"passenger_id"`
	PickupLat          float64        `json:"pickup_lat"`
	PickupLng          float64        `json:"pickup_lng"`
	DropoffLat         float64        `json:"dropoff_lat"`
	DropoffLng         float64        `json:"dropoff_lng"`
	StartedAt          time.Time      `json:"started_at"`
	EndedAt            time.Time      `json:"ended_at"`
	RecordedDistanceM  int            `json:"recorded_distance_m"`
	RecordedDurationS  int            `json:"recorded_duration_s"`
	ChargedFareSantim  int64          `json:"charged_fare_santim"`
	BaseFareSantim     int64          `json:"base_fare_santim"`
	PerKmSantim        int64          `json:"per_km_santim"`
	PerMinSantim       int64          `json:"per_min_santim"`
	GPSTrace           datatypes.JSON `gorm:"type:jsonb" json:"gps_trace"`
	Status             TripStatus     `gorm:"size:32;index;not null" json:"status"`
	HiddenFaultLabel   string         `gorm:"size:64" json:"-"` // simulator ground truth; not exposed by default
	CheckResults       datatypes.JSON `gorm:"type:jsonb" json:"check_results"`
	ExpectedDistanceM  int            `json:"expected_distance_m"`
	ExpectedDurationS  int            `json:"expected_duration_s"`
	CleanedDistanceM   int            `json:"cleaned_distance_m"`
	CorrectedFareSantim int64         `json:"corrected_fare_santim"`
	CreatedAt          time.Time      `json:"created_at"`
	UpdatedAt          time.Time      `json:"updated_at"`

	Driver    Driver    `json:"driver,omitempty"`
	Passenger Passenger `json:"passenger,omitempty"`
}

type CaseSource string
type CaseStatus string
type AutonomyLevel string

const (
	CaseSourceTripCheck  CaseSource = "trip_check"
	CaseSourceComplaint  CaseSource = "complaint"
	CaseSourcePattern    CaseSource = "pattern"

	CaseStatusOpen           CaseStatus = "open"
	CaseStatusInvestigating  CaseStatus = "investigating"
	CaseStatusAwaitingPerson CaseStatus = "awaiting_person"
	CaseStatusPendingApproval CaseStatus = "pending_approval"
	CaseStatusClosed         CaseStatus = "closed"
	CaseStatusRejected       CaseStatus = "rejected"

	AutonomyAgent      AutonomyLevel = "agent"
	AutonomyOperator   AutonomyLevel = "operator"
	AutonomySupervisor AutonomyLevel = "supervisor"
)

type Case struct {
	ID               uint           `gorm:"primaryKey" json:"id"`
	TripID           *uint          `gorm:"index" json:"trip_id"`
	DriverID         *uint          `gorm:"index" json:"driver_id"`
	PassengerID      *uint          `gorm:"index" json:"passenger_id"`
	Source           CaseSource     `gorm:"size:32;not null" json:"source"`
	Status           CaseStatus     `gorm:"size:32;index;not null" json:"status"`
	FlagReasons      datatypes.JSON `gorm:"type:jsonb" json:"flag_reasons"`
	Cause            string         `gorm:"size:64" json:"cause"`
	Confidence       float64        `json:"confidence"`
	Explanation      string         `gorm:"type:text" json:"explanation"`
	PolicyRuleCode   string         `gorm:"size:16" json:"policy_rule_code"`
	AutonomyRequired AutonomyLevel  `gorm:"size:32" json:"autonomy_required"`
	OverchargeSantim int64          `json:"overcharge_santim"`
	Language         string         `gorm:"size:16;default:en" json:"language"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	ClosedAt         *time.Time     `json:"closed_at"`

	Trip      *Trip      `json:"trip,omitempty"`
	Driver    *Driver    `json:"driver,omitempty"`
	Passenger *Passenger `json:"passenger,omitempty"`
}

type ActionType string
type ActionStatus string

const (
	ActionRefundPassenger ActionType = "refund_passenger"
	ActionRecoverDriver   ActionType = "recover_driver"
	ActionPayDriver       ActionType = "pay_driver"
	ActionWarnDriver      ActionType = "warn_driver"
	ActionReviewDriver    ActionType = "review_driver"
	ActionDismiss         ActionType = "dismiss"
	ActionEscalate        ActionType = "escalate"
	ActionAskPerson       ActionType = "ask_person"

	ActionProposed  ActionStatus = "proposed"
	ActionApproved  ActionStatus = "approved"
	ActionRejected  ActionStatus = "rejected"
	ActionExecuted  ActionStatus = "executed"
	ActionFailed    ActionStatus = "failed"
)

type ProposedAction struct {
	ID            uint         `gorm:"primaryKey" json:"id"`
	CaseID        uint         `gorm:"index;not null" json:"case_id"`
	Type          ActionType   `gorm:"size:40;not null" json:"type"`
	AmountSantim  int64        `json:"amount_santim"`
	TargetRole    string       `gorm:"size:32" json:"target_role"` // passenger|driver|ops
	MessageDraft  string       `gorm:"type:text" json:"message_draft"`
	IdempotencyKey string      `gorm:"uniqueIndex;size:96;not null" json:"idempotency_key"`
	Status        ActionStatus `gorm:"size:32;index;not null" json:"status"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}

type PolicyRule struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Code      string    `gorm:"uniqueIndex;size:16;not null" json:"code"`
	Title     string    `gorm:"size:120;not null" json:"title"`
	Body      string    `gorm:"type:text;not null" json:"body"`
	Active    bool      `gorm:"default:true" json:"active"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Setting struct {
	Key       string    `gorm:"primaryKey;size:64" json:"key"`
	Value     string    `gorm:"type:text;not null" json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

type JobStatus string

const (
	JobPending JobStatus = "pending"
	JobRunning JobStatus = "running"
	JobDone    JobStatus = "done"
	JobFailed  JobStatus = "failed"
)

type Job struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	Type        string         `gorm:"size:64;index;not null" json:"type"`
	Payload     datatypes.JSON `gorm:"type:jsonb" json:"payload"`
	Status      JobStatus      `gorm:"size:32;index;not null" json:"status"`
	Attempts    int            `json:"attempts"`
	MaxAttempts int            `gorm:"default:5" json:"max_attempts"`
	LastError   string         `gorm:"type:text" json:"last_error"`
	RunAfter    time.Time      `gorm:"index" json:"run_after"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

type AgentRun struct {
	ID           uint      `gorm:"primaryKey" json:"id"`
	CaseID       uint      `gorm:"index;not null" json:"case_id"`
	PromptVersion string   `gorm:"size:32" json:"prompt_version"`
	ModelName    string    `gorm:"size:64" json:"model_name"`
	Status       string    `gorm:"size:32" json:"status"`
	StepsUsed    int       `json:"steps_used"`
	TokensIn     int       `json:"tokens_in"`
	TokensOut    int       `json:"tokens_out"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
}

type AgentStep struct {
	ID         uint           `gorm:"primaryKey" json:"id"`
	RunID      uint           `gorm:"index;not null" json:"run_id"`
	CaseID     uint           `gorm:"index;not null" json:"case_id"`
	StepIndex  int            `json:"step_index"`
	ToolName   string         `gorm:"size:64" json:"tool_name"`
	InputJSON  datatypes.JSON `gorm:"type:jsonb" json:"input_json"`
	OutputJSON datatypes.JSON `gorm:"type:jsonb" json:"output_json"`
	DurationMS int            `json:"duration_ms"`
	CreatedAt  time.Time      `json:"created_at"`
}

type LedgerAccount struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	Code      string    `gorm:"uniqueIndex;size:64;not null" json:"code"`
	Name      string    `gorm:"size:120;not null" json:"name"`
	Kind      string    `gorm:"size:32;not null" json:"kind"` // passenger|driver|company_revenue|company_loss
	OwnerType string    `gorm:"size:32" json:"owner_type"`
	OwnerID   *uint     `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
}

type LedgerEntry struct {
	ID             uint      `gorm:"primaryKey" json:"id"`
	AccountID      uint      `gorm:"index;not null" json:"account_id"`
	CaseID         *uint     `gorm:"index" json:"case_id"`
	ActionID       *uint     `gorm:"index" json:"action_id"`
	IdempotencyKey string    `gorm:"uniqueIndex;size:96;not null" json:"idempotency_key"`
	DebitSantim    int64     `json:"debit_santim"`
	CreditSantim   int64     `json:"credit_santim"`
	Memo           string    `gorm:"size:255" json:"memo"`
	CreatedAt      time.Time `json:"created_at"`
}

type Notification struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	CaseID    *uint     `gorm:"index" json:"case_id"`
	Channel   string    `gorm:"size:32;not null" json:"channel"` // telegram|email
	ToAddr    string    `gorm:"size:160" json:"to_addr"`
	Subject   string    `gorm:"size:200" json:"subject"`
	Body      string    `gorm:"type:text" json:"body"`
	Status    string    `gorm:"size:32" json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type CaseMessage struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	CaseID    uint      `gorm:"index;not null" json:"case_id"`
	Sender    string    `gorm:"size:32;not null" json:"sender"` // passenger|driver|agent|operator
	Body      string    `gorm:"type:text;not null" json:"body"`
	Language  string    `gorm:"size:16" json:"language"`
	CreatedAt time.Time `json:"created_at"`
}

type PatternFinding struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	Kind        string         `gorm:"size:64;index;not null" json:"kind"`
	SubjectType string         `gorm:"size:32" json:"subject_type"`
	SubjectID   *uint          `json:"subject_id"`
	Summary     string         `gorm:"type:text" json:"summary"`
	Details     datatypes.JSON `gorm:"type:jsonb" json:"details"`
	CreatedAt   time.Time      `json:"created_at"`
}

type EvalRun struct {
	ID        uint           `gorm:"primaryKey" json:"id"`
	Label     string         `gorm:"size:120" json:"label"`
	Summary   datatypes.JSON `gorm:"type:jsonb" json:"summary"`
	CreatedAt time.Time      `json:"created_at"`
}

type EvalResult struct {
	ID              uint    `gorm:"primaryKey" json:"id"`
	RunID           uint    `gorm:"index;not null" json:"run_id"`
	Scenario        string  `gorm:"size:64" json:"scenario"`
	ExpectedCause   string  `gorm:"size:64" json:"expected_cause"`
	ActualCause     string  `gorm:"size:64" json:"actual_cause"`
	Detected        bool    `json:"detected"`
	AmountErrorSantim int64 `json:"amount_error_santim"`
	Confidence      float64 `json:"confidence"`
	Steps           int     `json:"steps"`
	Correct         bool    `json:"correct"`
}

func AllModels() []any {
	return []any{
		&User{},
		&Driver{},
		&Passenger{},
		&Trip{},
		&Case{},
		&ProposedAction{},
		&PolicyRule{},
		&Setting{},
		&Job{},
		&AgentRun{},
		&AgentStep{},
		&LedgerAccount{},
		&LedgerEntry{},
		&Notification{},
		&CaseMessage{},
		&PatternFinding{},
		&EvalRun{},
		&EvalResult{},
	}
}
