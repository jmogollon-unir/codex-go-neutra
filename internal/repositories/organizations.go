package repositories

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"ticketflow/internal/models"
)

type Organizations struct{ db *sql.DB }

func NewOrganizations(db *sql.DB) *Organizations { return &Organizations{db} }
func (r *Organizations) Create(ctx context.Context, name string, now time.Time) (models.Organization, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO organizations(name,active,created_at) VALUES(?,1,?)`, name, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return models.Organization{}, err
	}
	id, err := res.LastInsertId()
	return models.Organization{ID: id, Name: name, Active: true, CreatedAt: now.UTC()}, err
}
func (r *Organizations) ByID(ctx context.Context, id int64) (models.Organization, error) {
	var o models.Organization
	var active int
	var created string
	err := r.db.QueryRowContext(ctx, `SELECT id,name,active,created_at FROM organizations WHERE id=?`, id).Scan(&o.ID, &o.Name, &active, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, err
	}
	o.Active = active == 1
	o.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return o, nil
}
func (r *Organizations) List(ctx context.Context) ([]models.Organization, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,active,created_at FROM organizations ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Organization{}
	for rows.Next() {
		var o models.Organization
		var active int
		var created string
		if err = rows.Scan(&o.ID, &o.Name, &active, &created); err != nil {
			return nil, err
		}
		o.Active = active == 1
		o.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, o)
	}
	return out, rows.Err()
}
func (r *Organizations) Deactivate(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE organizations SET active=0 WHERE id=? AND active=1`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET active=0 WHERE organization_id=?`, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id IN (SELECT id FROM users WHERE organization_id=?)`, id); err != nil {
		return err
	}
	return tx.Commit()
}
func (r *Organizations) ListUsers(ctx context.Context, orgID int64) ([]models.User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,email,name,role,organization_id,active,created_at FROM users WHERE organization_id=? ORDER BY id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.User{}
	for rows.Next() {
		var u models.User
		var oid int64
		var active int
		var created string
		if err = rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &oid, &active, &created); err != nil {
			return nil, err
		}
		u.OrganizationID = &oid
		u.Active = active == 1
		u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		out = append(out, u)
	}
	return out, rows.Err()
}
func (r *Organizations) CreateInvitation(ctx context.Context, email, tokenHash string, orgID int64, role models.Role, expires, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO invitations(token_hash,email,organization_id,role,expires_at,created_at) VALUES(?,?,?,?,?,?)`, tokenHash, email, orgID, role, expires.UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano))
	return err
}
func (r *Organizations) AcceptInvitation(ctx context.Context, tokenHash, name, passwordHash string, now time.Time) (models.User, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return models.User{}, err
	}
	defer tx.Rollback()
	var email, expires string
	var orgID int64
	var role models.Role
	err = tx.QueryRowContext(ctx, `SELECT email,organization_id,role,expires_at FROM invitations WHERE token_hash=? AND used=0`, tokenHash).Scan(&email, &orgID, &role, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return models.User{}, ErrNotFound
	}
	if err != nil {
		return models.User{}, err
	}
	exp, _ := time.Parse(time.RFC3339Nano, expires)
	if !now.Before(exp) {
		return models.User{}, ErrNotFound
	}
	var active int
	if err = tx.QueryRowContext(ctx, `SELECT active FROM organizations WHERE id=?`, orgID).Scan(&active); err != nil || active == 0 {
		return models.User{}, ErrNotFound
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO users(email,name,password_hash,role,organization_id,active,created_at) VALUES(?,?,?,?,?,1,?)`, email, name, passwordHash, role, orgID, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return models.User{}, ErrDuplicate
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.User{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE invitations SET used=1 WHERE token_hash=?`, tokenHash); err != nil {
		return models.User{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE notifications SET user_id=? WHERE user_id IS NULL AND lower(recipient_email)=lower(?)`, id, email); err != nil {
		return models.User{}, err
	}
	if err = tx.Commit(); err != nil {
		return models.User{}, err
	}
	return models.User{ID: id, Email: email, Name: name, Role: role, OrganizationID: &orgID, Active: true, CreatedAt: now.UTC()}, nil
}
func (r *Organizations) SetRole(ctx context.Context, userID int64, orgID int64, role models.Role) error {
	res, err := r.db.ExecContext(ctx, `UPDATE users SET role=? WHERE id=? AND organization_id=? AND active=1`, role, userID, orgID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
func (r *Organizations) SetActive(ctx context.Context, userID, orgID int64, active bool) error {
	v := 0
	if active {
		v = 1
	}
	res, err := r.db.ExecContext(ctx, `UPDATE users SET active=? WHERE id=? AND organization_id=?`, v, userID, orgID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if !active {
		_, err = r.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, userID)
	}
	return err
}
