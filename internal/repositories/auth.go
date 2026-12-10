package repositories

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ticketflow/internal/models"
)

var ErrNotFound = errors.New("not found")
var ErrDuplicate = errors.New("duplicate")

type Auth struct{ db *sql.DB }

func NewAuth(db *sql.DB) *Auth { return &Auth{db: db} }
func (r *Auth) CreateUser(ctx context.Context, email, name, hash string, now time.Time) (models.User, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO users(email,name,password_hash,role,active,created_at) VALUES(?,?,?,'client',1,?)`, email, name, hash, now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique constraint") {
			return models.User{}, ErrDuplicate
		}
		return models.User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.User{}, err
	}
	return models.User{ID: id, Email: email, Name: name, Role: models.RoleClient, Active: true, CreatedAt: now.UTC()}, nil
}
func (r *Auth) CreateGlobalAdmin(ctx context.Context, email, name, hash string, now time.Time) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO users(email,name,password_hash,role,active,created_at) VALUES(?,?,?,'global_admin',1,?)`, email, name, hash, now.UTC().Format(time.RFC3339Nano))
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique constraint") {
		return ErrDuplicate
	}
	return err
}
func (r *Auth) UserByEmail(ctx context.Context, email string) (models.User, string, error) {
	var u models.User
	var hash, created string
	var orgID sql.NullInt64
	err := r.db.QueryRowContext(ctx, `SELECT id,email,name,password_hash,role,organization_id,active,created_at FROM users WHERE email=?`, email).Scan(&u.ID, &u.Email, &u.Name, &hash, &u.Role, &orgID, &u.Active, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return u, "", ErrNotFound
	}
	if err != nil {
		return u, "", err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if orgID.Valid {
		u.OrganizationID = &orgID.Int64
		var active int
		if e := r.db.QueryRowContext(ctx, `SELECT active FROM organizations WHERE id=?`, orgID.Int64).Scan(&active); e != nil || active == 0 {
			u.Active = false
		}
	}
	return u, hash, nil
}
func (r *Auth) UserByID(ctx context.Context, id int64) (models.User, error) {
	var u models.User
	var created string
	var orgID sql.NullInt64
	err := r.db.QueryRowContext(ctx, `SELECT id,email,name,role,organization_id,active,created_at FROM users WHERE id=?`, id).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &orgID, &u.Active, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	if err != nil {
		return u, err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if orgID.Valid {
		u.OrganizationID = &orgID.Int64
		var active int
		if e := r.db.QueryRowContext(ctx, `SELECT active FROM organizations WHERE id=?`, orgID.Int64).Scan(&active); e != nil || active == 0 {
			u.Active = false
		}
	}
	if !u.Active {
		return models.User{}, ErrNotFound
	}
	return u, nil
}
func (r *Auth) CreateSession(ctx context.Context, s models.Session) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES(?,?,?)`, s.TokenHash, s.UserID, s.ExpiresAt.UTC().Format(time.RFC3339Nano))
	return err
}
func (r *Auth) SessionUser(ctx context.Context, hash string, now time.Time) (models.User, error) {
	var id int64
	var exp string
	err := r.db.QueryRowContext(ctx, `SELECT user_id,expires_at FROM sessions WHERE token_hash=?`, hash).Scan(&id, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return models.User{}, ErrNotFound
	}
	if err != nil {
		return models.User{}, err
	}
	expires, _ := time.Parse(time.RFC3339Nano, exp)
	if !now.Before(expires) {
		_, _ = r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hash)
		return models.User{}, ErrNotFound
	}
	return r.UserByID(ctx, id)
}
func (r *Auth) DeleteSession(ctx context.Context, hash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash=?`, hash)
	return err
}
func (r *Auth) SaveReset(ctx context.Context, userID int64, hash string, expires time.Time) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO password_resets(user_id,code_hash,expires_at) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET code_hash=excluded.code_hash,expires_at=excluded.expires_at,used=0`, userID, hash, expires.UTC().Format(time.RFC3339Nano))
	return err
}
func (r *Auth) ConsumeReset(ctx context.Context, email, codeHash, newHash string, now time.Time) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT u.id FROM users u JOIN password_resets p ON p.user_id=u.id WHERE u.email=? AND p.code_hash=? AND p.used=0 AND p.expires_at>?`, email, codeHash, now.UTC().Format(time.RFC3339Nano)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET password_hash=? WHERE id=?`, newHash, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE password_resets SET used=1 WHERE user_id=?`, id); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=?`, id)
	if err != nil {
		return err
	}
	return tx.Commit()
}
func Init(db *sql.DB) error {
	_, err := db.Exec(`PRAGMA foreign_keys=ON;
	CREATE TABLE organizations(id INTEGER PRIMARY KEY,name TEXT NOT NULL,active INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL);
	CREATE TABLE users(id INTEGER PRIMARY KEY,email TEXT NOT NULL UNIQUE,name TEXT NOT NULL,password_hash TEXT NOT NULL,role TEXT NOT NULL DEFAULT 'client',organization_id INTEGER REFERENCES organizations(id),active INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL);
	CREATE TABLE sessions(token_hash TEXT PRIMARY KEY,user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,expires_at TEXT NOT NULL);
	CREATE TABLE password_resets(user_id INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,code_hash TEXT NOT NULL,expires_at TEXT NOT NULL,used INTEGER NOT NULL DEFAULT 0);
	CREATE TABLE invitations(token_hash TEXT PRIMARY KEY,email TEXT NOT NULL,organization_id INTEGER NOT NULL REFERENCES organizations(id),role TEXT NOT NULL,expires_at TEXT NOT NULL,used INTEGER NOT NULL DEFAULT 0,created_at TEXT NOT NULL);
	CREATE TABLE tickets(id INTEGER PRIMARY KEY,organization_id INTEGER NOT NULL REFERENCES organizations(id),title TEXT NOT NULL,description TEXT NOT NULL,priority TEXT NOT NULL,status TEXT NOT NULL,category TEXT NOT NULL,created_by INTEGER NOT NULL REFERENCES users(id),assigned_agent_id INTEGER REFERENCES users(id),created_at TEXT NOT NULL,updated_at TEXT NOT NULL);
	CREATE TABLE ticket_tags(ticket_id INTEGER NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,tag TEXT NOT NULL,PRIMARY KEY(ticket_id,tag));
	CREATE TABLE audit_events(id INTEGER PRIMARY KEY,user_id INTEGER NOT NULL REFERENCES users(id),organization_id INTEGER REFERENCES organizations(id),occurred_at TEXT NOT NULL,action TEXT NOT NULL,data_json TEXT NOT NULL);
	CREATE INDEX audit_org_time_idx ON audit_events(organization_id,occurred_at);
	CREATE TABLE notifications(id INTEGER PRIMARY KEY,user_id INTEGER REFERENCES users(id),recipient_email TEXT NOT NULL,type TEXT NOT NULL,title TEXT NOT NULL,body TEXT NOT NULL,created_at TEXT NOT NULL,read_at TEXT);
	CREATE INDEX notifications_user_time_idx ON notifications(user_id,created_at);
	CREATE INDEX users_org_idx ON users(organization_id,active);
	CREATE INDEX tickets_org_idx ON tickets(organization_id,created_at);
	CREATE INDEX tickets_status_idx ON tickets(status);
	CREATE INDEX ticket_tags_tag_idx ON ticket_tags(tag,ticket_id);
	`)
	return err
}
