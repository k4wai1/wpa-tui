package backend

import "time"

type StageStatus string

const (
	StagePending  StageStatus = "pending"
	StageRunning  StageStatus = "running"
	StageOK       StageStatus = "ok"
	StageWarn     StageStatus = "warn"
	StageFailed   StageStatus = "failed"
	StageSkipped  StageStatus = "skipped"
	StageRepaired StageStatus = "repaired"
)

type StageState struct {
	Name       string
	Status     StageStatus
	Message    string
	Detail     string
	StartedAt  time.Time
	FinishedAt time.Time
	Repairs    []string
}

type ConnectRequest struct {
	Interface      string
	Network        Network
	Profile        *Profile
	Credentials    Credentials
	SaveProfile    bool
	Hidden         bool
	AutoRepair     string
	VerifyInternet bool
	DNSHost        string
	HTTPURL        string
}

type ConnectResult struct {
	Success      bool
	Status       ConnectionStatus
	Stages       []StageState
	Verification Verification
	Err          error
}

type ConnectRequestInfo struct {
	Request ConnectRequest
}
