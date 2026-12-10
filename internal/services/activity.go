package services

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ticketflow/internal/mail"
	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
)

var ErrAdminOnly = errors.New("administrator access required")

type Activity struct {
	repo   *repositories.Activity
	mailer mail.Sender
	logger *slog.Logger
	now    func() time.Time
}

func NewActivity(repo *repositories.Activity, sender mail.Sender, logger *slog.Logger) *Activity {
	if logger == nil {
		logger = slog.Default()
	}
	return &Activity{repo: repo, mailer: sender, logger: logger, now: time.Now}
}
func (a *Activity) Record(ctx context.Context, actor models.User, action string, data map[string]any) error {
	return a.RecordInOrg(ctx, actor, actor.OrganizationID, action, data)
}
func (a *Activity) RecordInOrg(ctx context.Context, actor models.User, organizationID *int64, action string, data map[string]any) error {
	event := models.AuditEntry{UserID: actor.ID, OrganizationID: organizationID, At: a.now(), Action: action, Data: data}
	if err := a.repo.RecordAudit(ctx, event); err != nil {
		a.logger.ErrorContext(ctx, "audit write failed", "actor_id", actor.ID, "action", action, "error", err)
		return err
	}
	a.logger.InfoContext(ctx, "audit event", "actor_id", actor.ID, "organization_id", organizationID, "action", action)
	return nil
}
func (a *Activity) QueueEmail(ctx context.Context, email, kind, title, body string) error {
	return a.repo.AddNotification(ctx, email, kind, title, body, a.now())
}
func (a *Activity) NotifyUser(ctx context.Context, userID int64, kind, title, body string) {
	email, err := a.repo.UserEmail(ctx, userID)
	if err != nil {
		a.logger.WarnContext(ctx, "notification recipient unavailable", "user_id", userID, "error", err)
		return
	}
	if err = a.repo.AddNotification(ctx, email, kind, title, body, a.now()); err != nil {
		a.logger.ErrorContext(ctx, "notification persistence failed", "user_id", userID, "error", err)
		return
	}
	if err = a.mailer.Send(ctx, mail.Message{To: email, Subject: title, Body: body, CreatedAt: a.now()}); err != nil {
		a.logger.ErrorContext(ctx, "notification email failed", "user_id", userID, "error", err)
	}
}
func (a *Activity) ListNotifications(ctx context.Context, actor models.User) ([]models.Notification, error) {
	return a.repo.ListNotifications(ctx, actor.ID)
}
func (a *Activity) ListAudit(ctx context.Context, actor models.User, values url.Values) ([]models.AuditEntry, int, error) {
	orgID := int64(0)
	global := actor.Role == models.RoleGlobalAdmin
	if !global {
		if actor.Role != models.RoleOrgAdmin || actor.OrganizationID == nil {
			return nil, 0, ErrAdminOnly
		}
		orgID = *actor.OrganizationID
	}
	action := strings.TrimSpace(values.Get("action"))
	userID := int64(0)
	if raw := values.Get("user_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			return nil, 0, errors.New("invalid user_id")
		}
		userID = parsed
	}
	limit, offset := 50, 0
	if raw := values.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return nil, 0, errors.New("limit must be between 1 and 100")
		}
		limit = n
	}
	if raw := values.Get("offset"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return nil, 0, errors.New("invalid offset")
		}
		offset = n
	}
	return a.repo.ListAudit(ctx, orgID, global, action, userID, limit, offset)
}
