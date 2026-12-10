package repositories

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ticketflow/internal/models"
)

type Tickets struct{ db *sql.DB }

func NewTickets(db *sql.DB) *Tickets { return &Tickets{db: db} }

type TicketQuery struct {
	OrganizationID int64
	CreatorID      int64
	Search         string
	Status         models.TicketStatus
	Priority       models.TicketPriority
	Category       string
	Tag            string
	AgentID        int64
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
	Sort           string
	Descending     bool
	Limit          int
	Offset         int
}

func (r *Tickets) Create(ctx context.Context, t *models.Ticket, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stamp := now.UTC().Format(time.RFC3339Nano)
	res, err := tx.ExecContext(ctx, `INSERT INTO tickets(organization_id,title,description,priority,status,category,created_by,assigned_agent_id,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, t.OrganizationID, t.Title, t.Description, t.Priority, t.Status, t.Category, t.CreatedBy, t.AssignedAgentID, stamp, stamp)
	if err != nil {
		return err
	}
	t.ID, err = res.LastInsertId()
	if err != nil {
		return err
	}
	for _, tag := range t.Tags {
		if _, err = tx.ExecContext(ctx, `INSERT INTO ticket_tags(ticket_id,tag) VALUES(?,?)`, t.ID, tag); err != nil {
			return err
		}
	}
	t.CreatedAt = now.UTC()
	t.UpdatedAt = t.CreatedAt
	return tx.Commit()
}
func (r *Tickets) ByID(ctx context.Context, id int64) (models.Ticket, error) {
	row := r.db.QueryRowContext(ctx, `SELECT id,organization_id,title,description,priority,status,category,created_by,assigned_agent_id,created_at,updated_at FROM tickets WHERE id=?`, id)
	t, err := scanTicket(row)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, err
	}
	t.Tags, err = r.tags(ctx, t.ID)
	return t, err
}

type scanner interface{ Scan(...any) error }

func scanTicket(row scanner) (models.Ticket, error) {
	var t models.Ticket
	var assigned sql.NullInt64
	var created, updated string
	err := row.Scan(&t.ID, &t.OrganizationID, &t.Title, &t.Description, &t.Priority, &t.Status, &t.Category, &t.CreatedBy, &assigned, &created, &updated)
	if err != nil {
		return t, err
	}
	if assigned.Valid {
		t.AssignedAgentID = &assigned.Int64
	}
	t.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	t.Tags = []string{}
	return t, nil
}
func (r *Tickets) tags(ctx context.Context, id int64) ([]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT tag FROM ticket_tags WHERE ticket_id=? ORDER BY tag`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var tag string
		if err = rows.Scan(&tag); err != nil {
			return nil, err
		}
		out = append(out, tag)
	}
	return out, rows.Err()
}

func (r *Tickets) List(ctx context.Context, q TicketQuery) ([]models.Ticket, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if q.OrganizationID > 0 {
		where = append(where, "t.organization_id=?")
		args = append(args, q.OrganizationID)
	}
	if q.CreatorID > 0 {
		where = append(where, "t.created_by=?")
		args = append(args, q.CreatorID)
	}
	if q.Search != "" {
		where = append(where, "(lower(t.title) LIKE ? OR lower(t.description) LIKE ?)")
		like := "%" + strings.ToLower(q.Search) + "%"
		args = append(args, like, like)
	}
	if q.Status != "" {
		where = append(where, "t.status=?")
		args = append(args, q.Status)
	}
	if q.Priority != "" {
		where = append(where, "t.priority=?")
		args = append(args, q.Priority)
	}
	if q.Category != "" {
		where = append(where, "lower(t.category)=lower(?)")
		args = append(args, q.Category)
	}
	if q.Tag != "" {
		where = append(where, "EXISTS(SELECT 1 FROM ticket_tags f WHERE f.ticket_id=t.id AND lower(f.tag)=lower(?))")
		args = append(args, q.Tag)
	}
	if q.AgentID > 0 {
		where = append(where, "t.assigned_agent_id=?")
		args = append(args, q.AgentID)
	}
	if q.CreatedFrom != nil {
		where = append(where, "julianday(t.created_at)>=julianday(?)")
		args = append(args, q.CreatedFrom.UTC().Format(time.RFC3339Nano))
	}
	if q.CreatedTo != nil {
		where = append(where, "julianday(t.created_at)<=julianday(?)")
		args = append(args, q.CreatedTo.UTC().Format(time.RFC3339Nano))
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM tickets t WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	sortFields := map[string]string{"id": "t.id", "organization_id": "t.organization_id", "title": "t.title", "description": "t.description", "priority": "t.priority", "status": "t.status", "category": "t.category", "created_at": "julianday(t.created_at)", "updated_at": "julianday(t.updated_at)", "created_by": "t.created_by", "assigned_agent_id": "t.assigned_agent_id", "tags": "(SELECT MIN(tag) FROM ticket_tags st WHERE st.ticket_id=t.id)"}
	sort := sortFields[q.Sort]
	if sort == "" {
		sort = sortFields["created_at"]
	}
	direction := "ASC"
	if q.Descending {
		direction = "DESC"
	}
	query := `SELECT t.id,t.organization_id,t.title,t.description,t.priority,t.status,t.category,t.created_by,t.assigned_agent_id,t.created_at,t.updated_at FROM tickets t WHERE ` + clause + ` ORDER BY ` + sort + ` ` + direction + `,t.id DESC LIMIT ? OFFSET ?`
	args = append(args, q.Limit, q.Offset)
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.Ticket{}
	for rows.Next() {
		t, e := scanTicket(rows)
		if e != nil {
			return nil, 0, e
		}
		out = append(out, t)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	for i := range out {
		out[i].Tags, err = r.tags(ctx, out[i].ID)
		if err != nil {
			return nil, 0, err
		}
	}
	return out, total, nil
}
func (r *Tickets) Update(ctx context.Context, t models.Ticket, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE tickets SET title=?,description=?,priority=?,category=?,updated_at=? WHERE id=?`, t.Title, t.Description, t.Priority, t.Category, now.UTC().Format(time.RFC3339Nano), t.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM ticket_tags WHERE ticket_id=?`, t.ID); err != nil {
		return err
	}
	for _, tag := range t.Tags {
		if _, err = tx.ExecContext(ctx, `INSERT INTO ticket_tags(ticket_id,tag) VALUES(?,?)`, t.ID, tag); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (r *Tickets) SetStatus(ctx context.Context, id int64, status models.TicketStatus, now time.Time) error {
	res, err := r.db.ExecContext(ctx, `UPDATE tickets SET status=?,updated_at=? WHERE id=?`, status, now.UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
func (r *Tickets) Assign(ctx context.Context, id int64, agentID *int64, now time.Time) error {
	res, err := r.db.ExecContext(ctx, `UPDATE tickets SET assigned_agent_id=?,updated_at=? WHERE id=?`, agentID, now.UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
func (r *Tickets) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM tickets WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
func (r *Tickets) CountByStatus(ctx context.Context, orgID, creatorID int64) (map[models.TicketStatus]int, error) {
	out := map[models.TicketStatus]int{models.StatusOpen: 0, models.StatusInProgress: 0, models.StatusWaiting: 0, models.StatusResolved: 0, models.StatusClosed: 0}
	query := `SELECT status,count(*) FROM tickets WHERE 1=1`
	args := []any{}
	if orgID > 0 {
		query += ` AND organization_id=?`
		args = append(args, orgID)
	}
	if creatorID > 0 {
		query += ` AND created_by=?`
		args = append(args, creatorID)
	}
	query += ` GROUP BY status`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s models.TicketStatus
		var n int
		if err = rows.Scan(&s, &n); err != nil {
			return nil, err
		}
		out[s] = n
	}
	return out, rows.Err()
}
func (r *Tickets) ActiveOrganization(ctx context.Context, id int64) bool {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM organizations WHERE id=? AND active=1`, id).Scan(&n)
	return err == nil && n == 1
}
func (r *Tickets) IsActiveAgent(ctx context.Context, userID, orgID int64) bool {
	var n int
	err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE id=? AND organization_id=? AND role='agent' AND active=1`, userID, orgID).Scan(&n)
	return err == nil && n == 1
}
