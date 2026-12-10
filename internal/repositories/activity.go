package repositories

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ticketflow/internal/models"
)

type Activity struct{ db *sql.DB }

func NewActivity(db *sql.DB) *Activity { return &Activity{db: db} }
func (r *Activity) RecordAudit(ctx context.Context, event models.AuditEntry) error {
	data, err := json.Marshal(event.Data)
	if err != nil {
		return err
	}
	stamp := event.At.UTC().Format(time.RFC3339Nano)
	_, err = r.db.ExecContext(ctx, `INSERT INTO audit_events(user_id,organization_id,occurred_at,action,data_json) VALUES(?,?,?,?,?)`, event.UserID, event.OrganizationID, stamp, event.Action, string(data))
	return err
}
func (r *Activity) ListAudit(ctx context.Context, orgID int64, global bool, action string, userID int64, limit, offset int) ([]models.AuditEntry, int, error) {
	where := []string{"1=1"}
	args := []any{}
	if !global {
		where = append(where, "e.organization_id=?")
		args = append(args, orgID)
	}
	if action != "" {
		where = append(where, "e.action=?")
		args = append(args, action)
	}
	if userID > 0 {
		where = append(where, "e.user_id=?")
		args = append(args, userID)
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT count(*) FROM audit_events e WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.QueryContext(ctx, `SELECT e.id,e.user_id,e.organization_id,e.occurred_at,e.action,e.data_json FROM audit_events e WHERE `+clause+` ORDER BY e.id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []models.AuditEntry{}
	for rows.Next() {
		var event models.AuditEntry
		var org sql.NullInt64
		var at, data string
		if err = rows.Scan(&event.ID, &event.UserID, &org, &at, &event.Action, &data); err != nil {
			return nil, 0, err
		}
		event.At, _ = time.Parse(time.RFC3339Nano, at)
		if org.Valid {
			event.OrganizationID = &org.Int64
		}
		if err = json.Unmarshal([]byte(data), &event.Data); err != nil {
			return nil, 0, err
		}
		out = append(out, event)
	}
	return out, total, rows.Err()
}
func (r *Activity) AddNotification(ctx context.Context, email, kind, title, body string, now time.Time) error {
	var userID sql.NullInt64
	_ = r.db.QueryRowContext(ctx, `SELECT id FROM users WHERE lower(email)=lower(?)`, email).Scan(&userID)
	_, err := r.db.ExecContext(ctx, `INSERT INTO notifications(user_id,recipient_email,type,title,body,created_at) VALUES(?,?,?,?,?,?)`, nullableInt(userID), email, kind, title, body, now.UTC().Format(time.RFC3339Nano))
	return err
}
func nullableInt(v sql.NullInt64) any {
	if v.Valid {
		return v.Int64
	}
	return nil
}
func (r *Activity) AttachPending(ctx context.Context, userID int64, email string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE notifications SET user_id=? WHERE user_id IS NULL AND lower(recipient_email)=lower(?)`, userID, email)
	return err
}
func (r *Activity) ListNotifications(ctx context.Context, userID int64) ([]models.Notification, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,user_id,type,title,body,created_at,read_at FROM notifications WHERE user_id=? ORDER BY id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Notification{}
	for rows.Next() {
		var n models.Notification
		var created string
		var read sql.NullString
		if err = rows.Scan(&n.ID, &n.UserID, &n.Type, &n.Title, &n.Body, &created, &read); err != nil {
			return nil, err
		}
		n.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if read.Valid {
			v, _ := time.Parse(time.RFC3339Nano, read.String)
			n.ReadAt = &v
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
func (r *Activity) UserEmail(ctx context.Context, userID int64) (string, error) {
	var email string
	err := r.db.QueryRowContext(ctx, `SELECT email FROM users WHERE id=? AND active=1`, userID).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return email, err
}
func (r *Activity) UserRole(ctx context.Context, userID, orgID int64) (models.Role, error) {
	var role models.Role
	err := r.db.QueryRowContext(ctx, `SELECT role FROM users WHERE id=? AND organization_id=?`, userID, orgID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return role, err
}
