package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"git.y9i.net/tools/diagbot/internal/domain"
	gh "git.y9i.net/tools/diagbot/internal/github"
	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db *sql.DB
}

var _ Store = (*SQLiteStore)(nil)

func NewSQLiteStore(dsn string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite: %w", err)
	}

	s := &SQLiteStore{db: db}
	if err := s.init(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) init() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS deliveries (
			delivery_id TEXT PRIMARY KEY
		)`,
		`CREATE TABLE IF NOT EXISTS issues (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			installation_id INTEGER,
			org TEXT,
			repo TEXT,
			number INTEGER,
			title TEXT,
			body TEXT,
			created_at TEXT,
			project TEXT,
			environment TEXT,
			severity TEXT,
			status TEXT,
			opened_by TEXT,
			updated_at TEXT,
			UNIQUE(org, repo, number)
		)`,
		`CREATE TABLE IF NOT EXISTS runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			issue_ref TEXT,
			status TEXT,
			trigger_type TEXT,
			requested_by TEXT,
			approval_status TEXT,
			created_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS approvals (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			issue_ref TEXT,
			requested_from TEXT,
			status TEXT,
			requested_by TEXT,
			created_at TEXT,
			decision_by TEXT,
			decision_note TEXT,
			decision_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS evidence (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			issue_ref TEXT,
			source_ref TEXT,
			source_type TEXT,
			query TEXT,
			start_at TEXT,
			end_at TEXT,
			line_count INTEGER,
			sample_lines TEXT,
			artifact_path TEXT,
			artifact_size INTEGER,
			summary TEXT,
			findings TEXT,
			next_steps TEXT,
			truncated BOOLEAN,
			status TEXT,
			error TEXT,
			captured_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS recent_webhooks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			delivery_id TEXT,
			event_name TEXT,
			action TEXT,
			repo TEXT,
			issue_ref TEXT,
			received_at TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_issues_ref ON issues(org, repo, number)`,
		`CREATE INDEX IF NOT EXISTS idx_runs_issue ON runs(issue_ref)`,
		`CREATE INDEX IF NOT EXISTS idx_approvals_issue ON approvals(issue_ref)`,
		`CREATE INDEX IF NOT EXISTS idx_evidence_issue ON evidence(issue_ref)`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("failed to execute init query: %w", err)
		}
	}
	for _, columnDef := range []string{
		"body TEXT",
		"created_at TEXT",
	} {
		if _, err := s.db.Exec("ALTER TABLE issues ADD COLUMN " + columnDef); err != nil && !strings.Contains(strings.ToLower(err.Error()), "duplicate column name") {
			return fmt.Errorf("failed to add issues column %q: %w", columnDef, err)
		}
	}
	return nil
}

func (s *SQLiteStore) Dashboard() domain.DashboardResponse {
	resp := domain.DashboardResponse{}

	// Stats
	_ = s.db.QueryRow("SELECT COUNT(DISTINCT org || '/' || repo) FROM issues").Scan(&resp.Stats.Repositories)
	_ = s.db.QueryRow("SELECT COUNT(*) FROM issues").Scan(&resp.Stats.OpenIssues)
	_ = s.db.QueryRow("SELECT COUNT(*) FROM runs WHERE status = 'queued'").Scan(&resp.Stats.QueuedRuns)
	_ = s.db.QueryRow("SELECT COUNT(*) FROM approvals WHERE status = 'pending'").Scan(&resp.Stats.AwaitingApprovals)

	// Issues
	rows, _ := s.db.Query("SELECT id, installation_id, org, repo, number, title, COALESCE(body, ''), COALESCE(created_at, ''), project, environment, severity, status, opened_by, updated_at FROM issues ORDER BY updated_at DESC LIMIT 50")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var i domain.IssueSummary
			_ = rows.Scan(&i.ID, &i.InstallationID, &i.Org, &i.Repo, &i.Number, &i.Title, &i.Body, &i.CreatedAt, &i.Project, &i.Environment, &i.Severity, &i.Status, &i.OpenedBy, &i.UpdatedAt)
			resp.Issues = append(resp.Issues, i)
		}
	}

	// Runs
	rows, _ = s.db.Query("SELECT id, issue_ref, status, trigger_type, requested_by, approval_status, created_at FROM runs ORDER BY created_at DESC LIMIT 50")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var r domain.RunSummary
			_ = rows.Scan(&r.ID, &r.IssueRef, &r.Status, &r.TriggerType, &r.RequestedBy, &r.ApprovalStatus, &r.CreatedAt)
			resp.Runs = append(resp.Runs, r)
		}
	}

	// Approvals
	rows, _ = s.db.Query("SELECT id, issue_ref, requested_from, status, requested_by, created_at, decision_by, decision_note, decision_at FROM approvals ORDER BY created_at DESC LIMIT 50")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var a domain.ApprovalSummary
			var dBy, dNote, dAt sql.NullString
			_ = rows.Scan(&a.ID, &a.IssueRef, &a.RequestedFrom, &a.Status, &a.RequestedBy, &a.CreatedAt, &dBy, &dNote, &dAt)
			a.DecisionBy = dBy.String
			a.DecisionNote = dNote.String
			a.DecisionAt = dAt.String
			resp.Approvals = append(resp.Approvals, a)
		}
	}

	// Recent webhooks
	rows, _ = s.db.Query("SELECT delivery_id, event_name, action, repo, issue_ref, received_at FROM recent_webhooks ORDER BY received_at DESC LIMIT 10")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var v domain.WebhookEventView
			_ = rows.Scan(&v.DeliveryID, &v.EventName, &v.Action, &v.Repo, &v.IssueRef, &v.ReceivedAt)
			resp.Recent = append(resp.Recent, v)
		}
	}

	return resp
}

func (s *SQLiteStore) Issues() []domain.IssueSummary {
	var issues []domain.IssueSummary
	rows, _ := s.db.Query("SELECT id, installation_id, org, repo, number, title, COALESCE(body, ''), COALESCE(created_at, ''), project, environment, severity, status, opened_by, updated_at FROM issues ORDER BY updated_at DESC")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var i domain.IssueSummary
			_ = rows.Scan(&i.ID, &i.InstallationID, &i.Org, &i.Repo, &i.Number, &i.Title, &i.Body, &i.CreatedAt, &i.Project, &i.Environment, &i.Severity, &i.Status, &i.OpenedBy, &i.UpdatedAt)
			issues = append(issues, i)
		}
	}
	return issues
}

func (s *SQLiteStore) FindIssue(org, repo string, number int64) (domain.IssueSummary, bool) {
	var i domain.IssueSummary
	err := s.db.QueryRow("SELECT id, installation_id, org, repo, number, title, COALESCE(body, ''), COALESCE(created_at, ''), project, environment, severity, status, opened_by, updated_at FROM issues WHERE org = ? AND repo = ? AND number = ?", org, repo, number).
		Scan(&i.ID, &i.InstallationID, &i.Org, &i.Repo, &i.Number, &i.Title, &i.Body, &i.CreatedAt, &i.Project, &i.Environment, &i.Severity, &i.Status, &i.OpenedBy, &i.UpdatedAt)
	if err != nil {
		return domain.IssueSummary{}, false
	}
	return i, true
}

func (s *SQLiteStore) Runs() []domain.RunSummary {
	var runs []domain.RunSummary
	rows, _ := s.db.Query("SELECT id, issue_ref, status, trigger_type, requested_by, approval_status, created_at FROM runs ORDER BY created_at DESC")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var r domain.RunSummary
			_ = rows.Scan(&r.ID, &r.IssueRef, &r.Status, &r.TriggerType, &r.RequestedBy, &r.ApprovalStatus, &r.CreatedAt)
			runs = append(runs, r)
		}
	}
	return runs
}

func (s *SQLiteStore) Approvals() []domain.ApprovalSummary {
	var approvals []domain.ApprovalSummary
	rows, _ := s.db.Query("SELECT id, issue_ref, requested_from, status, requested_by, created_at, decision_by, decision_note, decision_at FROM approvals ORDER BY created_at DESC")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var a domain.ApprovalSummary
			var dBy, dNote, dAt sql.NullString
			_ = rows.Scan(&a.ID, &a.IssueRef, &a.RequestedFrom, &a.Status, &a.RequestedBy, &a.CreatedAt, &dBy, &dNote, &dAt)
			a.DecisionBy = dBy.String
			a.DecisionNote = dNote.String
			a.DecisionAt = dAt.String
			approvals = append(approvals, a)
		}
	}
	return approvals
}

func (s *SQLiteStore) HasPendingApproval(issueRef string) bool {
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM approvals WHERE issue_ref = ? AND status = 'pending'", issueRef).Scan(&count)
	return count > 0
}

func (s *SQLiteStore) Evidence() []domain.EvidenceSummary {
	var evidence []domain.EvidenceSummary
	rows, _ := s.db.Query("SELECT id, issue_ref, source_ref, source_type, query, start_at, end_at, line_count, sample_lines, artifact_path, artifact_size, summary, findings, next_steps, truncated, status, error, captured_at FROM evidence ORDER BY captured_at DESC")
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			e := s.scanEvidence(rows)
			evidence = append(evidence, e)
		}
	}
	return evidence
}

func (s *SQLiteStore) FindEvidence(id int64) (domain.EvidenceSummary, bool) {
	rows, _ := s.db.Query("SELECT id, issue_ref, source_ref, source_type, query, start_at, end_at, line_count, sample_lines, artifact_path, artifact_size, summary, findings, next_steps, truncated, status, error, captured_at FROM evidence WHERE id = ?", id)
	if rows != nil {
		defer rows.Close()
		if rows.Next() {
			return s.scanEvidence(rows), true
		}
	}
	return domain.EvidenceSummary{}, false
}

func (s *SQLiteStore) EvidenceByIssue(issueRef string) []domain.EvidenceSummary {
	var evidence []domain.EvidenceSummary
	rows, _ := s.db.Query("SELECT id, issue_ref, source_ref, source_type, query, start_at, end_at, line_count, sample_lines, artifact_path, artifact_size, summary, findings, next_steps, truncated, status, error, captured_at FROM evidence WHERE issue_ref = ? ORDER BY captured_at DESC", issueRef)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			e := s.scanEvidence(rows)
			evidence = append(evidence, e)
		}
	}
	return evidence
}

func (s *SQLiteStore) scanEvidence(rows *sql.Rows) domain.EvidenceSummary {
	var e domain.EvidenceSummary
	var sampleLinesJSON, findingsJSON, nextStepsJSON string
	_ = rows.Scan(&e.ID, &e.IssueRef, &e.SourceRef, &e.SourceType, &e.Query, &e.StartAt, &e.EndAt, &e.LineCount, &sampleLinesJSON, &e.ArtifactPath, &e.ArtifactSize, &e.Summary, &findingsJSON, &nextStepsJSON, &e.Truncated, &e.Status, &e.Error, &e.CapturedAt)
	_ = json.Unmarshal([]byte(sampleLinesJSON), &e.SampleLines)
	_ = json.Unmarshal([]byte(findingsJSON), &e.Findings)
	_ = json.Unmarshal([]byte(nextStepsJSON), &e.NextSteps)
	return e
}

func (s *SQLiteStore) SaveEvidence(e domain.EvidenceSummary) (domain.EvidenceSummary, error) {
	sampleLines, _ := json.Marshal(e.SampleLines)
	findings, _ := json.Marshal(e.Findings)
	nextSteps, _ := json.Marshal(e.NextSteps)

	res, err := s.db.Exec(`INSERT INTO evidence (issue_ref, source_ref, source_type, query, start_at, end_at, line_count, sample_lines, artifact_path, artifact_size, summary, findings, next_steps, truncated, status, error, captured_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.IssueRef, e.SourceRef, e.SourceType, e.Query, e.StartAt, e.EndAt, e.LineCount, string(sampleLines), e.ArtifactPath, e.ArtifactSize, e.Summary, string(findings), string(nextSteps), e.Truncated, e.Status, e.Error, e.CapturedAt)
	if err != nil {
		return domain.EvidenceSummary{}, err
	}
	e.ID, _ = res.LastInsertId()
	return e, nil
}

func (s *SQLiteStore) ApproveApproval(id int64, actor, note string) (domain.ApprovalSummary, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.ApprovalSummary{}, err
	}
	defer tx.Rollback()

	var a domain.ApprovalSummary
	err = tx.QueryRow("SELECT id, issue_ref, status FROM approvals WHERE id = ?", id).Scan(&a.ID, &a.IssueRef, &a.Status)
	if err != nil {
		return domain.ApprovalSummary{}, ErrNotFound
	}
	if a.Status != "pending" {
		return a, ErrAlreadyDecided
	}

	now := time.Now().Format(time.RFC3339)
	_, err = tx.Exec("UPDATE approvals SET status = 'approved', decision_by = ?, decision_note = ?, decision_at = ? WHERE id = ?", actor, note, now, id)
	if err != nil {
		return domain.ApprovalSummary{}, err
	}

	if err := s.transitionIssueAndRunForApproval(tx, a.IssueRef, true, now); err != nil {
		return domain.ApprovalSummary{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.ApprovalSummary{}, err
	}

	return s.getApprovalByID(id)
}

func (s *SQLiteStore) RejectApproval(id int64, actor, note string) (domain.ApprovalSummary, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return domain.ApprovalSummary{}, err
	}
	defer tx.Rollback()

	var a domain.ApprovalSummary
	err = tx.QueryRow("SELECT id, issue_ref, status FROM approvals WHERE id = ?", id).Scan(&a.ID, &a.IssueRef, &a.Status)
	if err != nil {
		return domain.ApprovalSummary{}, ErrNotFound
	}
	if a.Status != "pending" {
		return a, ErrAlreadyDecided
	}

	now := time.Now().Format(time.RFC3339)
	_, err = tx.Exec("UPDATE approvals SET status = 'rejected', decision_by = ?, decision_note = ?, decision_at = ? WHERE id = ?", actor, note, now, id)
	if err != nil {
		return domain.ApprovalSummary{}, err
	}

	if err := s.transitionIssueAndRunForApproval(tx, a.IssueRef, false, now); err != nil {
		return domain.ApprovalSummary{}, err
	}

	if err := tx.Commit(); err != nil {
		return domain.ApprovalSummary{}, err
	}

	return s.getApprovalByID(id)
}

func (s *SQLiteStore) getApprovalByID(id int64) (domain.ApprovalSummary, error) {
	var a domain.ApprovalSummary
	var dBy, dNote, dAt sql.NullString
	err := s.db.QueryRow("SELECT id, issue_ref, requested_from, status, requested_by, created_at, decision_by, decision_note, decision_at FROM approvals WHERE id = ?", id).
		Scan(&a.ID, &a.IssueRef, &a.RequestedFrom, &a.Status, &a.RequestedBy, &a.CreatedAt, &dBy, &dNote, &dAt)
	if err != nil {
		return domain.ApprovalSummary{}, ErrNotFound
	}
	a.DecisionBy = dBy.String
	a.DecisionNote = dNote.String
	a.DecisionAt = dAt.String
	return a, nil
}

func (s *SQLiteStore) RecordWebhook(event gh.WebhookEvent, project, environment, severity string, intake IntakeState) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if strings.TrimSpace(event.DeliveryID) != "" {
		var exists int
		_ = tx.QueryRow("SELECT 1 FROM deliveries WHERE delivery_id = ?", event.DeliveryID).Scan(&exists)
		if exists == 1 {
			return ErrDuplicateDelivery
		}
		_, _ = tx.Exec("INSERT INTO deliveries (delivery_id) VALUES (?)", event.DeliveryID)
	}

	now := time.Now().Format(time.RFC3339)
	issueRef := event.OrgName + "/" + event.RepoName + "#" + strconv.FormatInt(event.IssueNumber, 10)

	_, _ = tx.Exec("INSERT INTO recent_webhooks (delivery_id, event_name, action, repo, issue_ref, received_at) VALUES (?, ?, ?, ?, ?, ?)",
		event.DeliveryID, event.EventName, event.Action, event.OrgName+"/"+event.RepoName, issueRef, now)

	if event.EventName == "issues" && (event.Action == "opened" || event.Action == "reopened") {
		_, err = tx.Exec(`INSERT INTO issues (installation_id, org, repo, number, title, body, created_at, project, environment, severity, status, opened_by, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(org, repo, number) DO UPDATE SET
				title = excluded.title,
				body = CASE WHEN excluded.body != '' THEN excluded.body ELSE issues.body END,
				created_at = CASE WHEN excluded.created_at != '' THEN excluded.created_at ELSE issues.created_at END,
				project = excluded.project,
				environment = excluded.environment,
				severity = excluded.severity,
				status = excluded.status,
				updated_at = excluded.updated_at`,
			event.InstallationID, event.OrgName, event.RepoName, event.IssueNumber, event.Title, event.Body, firstNonEmptyString(event.IssueCreatedAt, now), project, environment, severity, intake.IssueStatus, event.SenderLogin, now)
		if err != nil {
			return err
		}

		_, err = tx.Exec("INSERT INTO runs (issue_ref, status, trigger_type, requested_by, approval_status, created_at) VALUES (?, ?, ?, ?, ?, ?)",
			issueRef, intake.RunStatus, "issue_opened", event.SenderLogin, intake.ApprovalStatus, now)
		if err != nil {
			return err
		}

		if intake.NeedsApproval {
			_, err = tx.Exec("INSERT INTO approvals (issue_ref, requested_from, status, requested_by, created_at) VALUES (?, ?, ?, ?, ?)",
				issueRef, "sre", "pending", event.SenderLogin, now)
			if err != nil {
				return err
			}
		}
	} else if event.EventName == "issue_comment" && event.Action == "created" {
		// Update issue if exists
		_, _ = tx.Exec(`UPDATE issues SET
			title = CASE WHEN ? != '' THEN ? ELSE title END,
			body = CASE WHEN ? != '' THEN ? ELSE body END,
			created_at = CASE WHEN created_at = '' AND ? != '' THEN ? ELSE created_at END,
			project = CASE WHEN ? != '' THEN ? ELSE project END,
			environment = CASE WHEN ? != '' AND ? != 'unknown' THEN ? ELSE environment END,
			severity = CASE WHEN ? != '' THEN ? ELSE severity END,
			status = ?,
			updated_at = ?
			WHERE org = ? AND repo = ? AND number = ?`,
			event.Title, event.Title,
			event.Body, event.Body,
			event.IssueCreatedAt, event.IssueCreatedAt,
			project, project,
			environment, environment, environment,
			severity, severity,
			intake.IssueStatus, now,
			event.OrgName, event.RepoName, event.IssueNumber)

		_, err = tx.Exec("INSERT INTO runs (issue_ref, status, trigger_type, requested_by, approval_status, created_at) VALUES (?, ?, ?, ?, ?, ?)",
			issueRef, intake.RunStatus, "issue_comment", event.SenderLogin, intake.ApprovalStatus, now)
		if err != nil {
			return err
		}

		if intake.NeedsApproval {
			var pendingExists int
			_ = tx.QueryRow("SELECT 1 FROM approvals WHERE issue_ref = ? AND status = 'pending'", issueRef).Scan(&pendingExists)
			if pendingExists == 0 {
				_, err = tx.Exec("INSERT INTO approvals (issue_ref, requested_from, status, requested_by, created_at) VALUES (?, ?, ?, ?, ?)",
					issueRef, "sre", "pending", event.SenderLogin, now)
				if err != nil {
					return err
				}
			}
		}
	}

	return tx.Commit()
}

func (s *SQLiteStore) transitionIssueAndRunForApproval(tx *sql.Tx, issueRef string, approved bool, now string) error {
	var issueStatus, runStatus, runApprovalStatus string
	if approved {
		issueStatus = "collecting"
		runStatus = "queued"
		runApprovalStatus = "approved"
	} else {
		issueStatus = "manual_review"
		runStatus = "canceled"
		runApprovalStatus = "rejected"
	}

	_, err := tx.Exec("UPDATE issues SET status = ?, updated_at = ? WHERE org || '/' || repo || '#' || CAST(number AS TEXT) = ? AND status = 'awaiting_approval'", issueStatus, now, issueRef)
	if err != nil {
		return err
	}

	_, err = tx.Exec("UPDATE runs SET status = ?, approval_status = ? WHERE issue_ref = ? AND status = 'blocked'", runStatus, runApprovalStatus, issueRef)
	if err != nil {
		return err
	}

	// Also update run approval status if it wasn't blocked but still pending
	_, err = tx.Exec("UPDATE runs SET approval_status = ? WHERE issue_ref = ? AND approval_status = 'pending'", runApprovalStatus, issueRef)
	return err
}
