package repositories

import (
	"context"
	"database/sql"
	"time"

	"ticketflow/internal/models"
)

type Reports struct{ db *sql.DB }

func NewReports(db *sql.DB) *Reports { return &Reports{db: db} }

func (r *Reports) MonthlyByAgent(ctx context.Context, orgID, creatorID int64, month string, start, end time.Time) ([]models.MonthlyAgentReport, error) {
	query := `SELECT t.organization_id,t.assigned_agent_id,COALESCE(u.name,'Sin asignar'),SUM(CASE WHEN t.status='abierto' AND julianday(t.created_at)>=julianday(?) AND julianday(t.created_at)<julianday(?) THEN 1 ELSE 0 END),SUM(CASE WHEN t.status='cerrado' AND julianday(t.updated_at)>=julianday(?) AND julianday(t.updated_at)<julianday(?) THEN 1 ELSE 0 END) FROM tickets t LEFT JOIN users u ON u.id=t.assigned_agent_id WHERE ((t.status='abierto' AND julianday(t.created_at)>=julianday(?) AND julianday(t.created_at)<julianday(?)) OR (t.status='cerrado' AND julianday(t.updated_at)>=julianday(?) AND julianday(t.updated_at)<julianday(?)))`
	startText, endText := start.UTC().Format(time.RFC3339Nano), end.UTC().Format(time.RFC3339Nano)
	args := []any{startText, endText, startText, endText, startText, endText, startText, endText}
	if orgID > 0 {
		query += ` AND t.organization_id=?`
		args = append(args, orgID)
	}
	if creatorID > 0 {
		query += ` AND t.created_by=?`
		args = append(args, creatorID)
	}
	query += ` GROUP BY t.organization_id,t.assigned_agent_id,u.name ORDER BY t.organization_id,COALESCE(u.name,'Sin asignar')`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.MonthlyAgentReport{}
	for rows.Next() {
		var row models.MonthlyAgentReport
		var agent sql.NullInt64
		if err = rows.Scan(&row.OrganizationID, &agent, &row.AgentName, &row.Opened, &row.Closed); err != nil {
			return nil, err
		}
		row.Month = month
		if agent.Valid {
			row.AgentID = &agent.Int64
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
