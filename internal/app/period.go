package app

// Коды проблем целостности периодов (System.CheckIntegrity).
const (
	IssuePeriodGap        IntegrityCode = "PERIOD_GAP"
	IssuePeriodStuck      IntegrityCode = "PERIOD_STUCK_CLOSING"
	IssueClosingTxn       IntegrityCode = "CLOSING_TXN_INVALID"
	IssueClosingNotZero   IntegrityCode = "CLOSING_RESULT_NOT_ZERO"
	IssueSnapshotMismatch IntegrityCode = "SNAPSHOT_MISMATCH"
)
