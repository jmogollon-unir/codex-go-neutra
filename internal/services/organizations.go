package services

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	netmail "net/mail"
	"strings"
	"time"

	"ticketflow/internal/mail"
	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
)

var ErrForbidden = errors.New("forbidden")
var ErrOrganization = errors.New("organization not found or inactive")
var ErrInvitation = errors.New("invitation invalid or expired")

type OrganizationService struct {
	repo      *repositories.Organizations
	mail      mail.Sender
	activity  *Activity
	inviteTTL time.Duration
	now       func() time.Time
}

func NewOrganizationService(repo *repositories.Organizations, m mail.Sender, ttl time.Duration, activity ...*Activity) *OrganizationService {
	s := &OrganizationService{repo: repo, mail: m, inviteTTL: ttl, now: time.Now}
	if len(activity) > 0 {
		s.activity = activity[0]
	}
	return s
}
func (s *OrganizationService) Create(actor models.User, name string) (models.Organization, error) {
	if actor.Role != models.RoleGlobalAdmin {
		return models.Organization{}, ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return models.Organization{}, errors.New("el nombre es obligatorio")
	}
	return s.repo.Create(context.Background(), name, s.now())
}
func (s *OrganizationService) List(actor models.User) ([]models.Organization, error) {
	if actor.Role != models.RoleGlobalAdmin {
		return nil, ErrForbidden
	}
	return s.repo.List(context.Background())
}
func (s *OrganizationService) Get(actor models.User, id int64) (models.Organization, error) {
	if actor.Role != models.RoleGlobalAdmin {
		return models.Organization{}, ErrForbidden
	}
	return s.repo.ByID(context.Background(), id)
}
func (s *OrganizationService) DeactivateOrganization(actor models.User, id int64) error {
	if actor.Role != models.RoleGlobalAdmin {
		return ErrForbidden
	}
	return s.repo.Deactivate(context.Background(), id)
}
func (s *OrganizationService) scope(actor models.User, orgID int64) error {
	if actor.Role != models.RoleGlobalAdmin && (actor.Role != models.RoleOrgAdmin || actor.OrganizationID == nil || *actor.OrganizationID != orgID) {
		return ErrForbidden
	}
	org, err := s.repo.ByID(context.Background(), orgID)
	if err != nil || !org.Active {
		return ErrOrganization
	}
	return nil
}
func (s *OrganizationService) ListUsers(ctx context.Context, actor models.User, orgID int64) ([]models.User, error) {
	if err := s.scope(actor, orgID); err != nil {
		return nil, err
	}
	return s.repo.ListUsers(ctx, orgID)
}
func (s *OrganizationService) Invite(ctx context.Context, actor models.User, orgID int64, email string, role models.Role, baseURL string) error {
	if err := s.scope(actor, orgID); err != nil {
		return err
	}
	if role != models.RoleAgent && role != models.RoleClient && role != models.RoleOrgAdmin {
		return errors.New("rol no válido")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := netmail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return errors.New("correo no válido")
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	if err = s.repo.CreateInvitation(ctx, email, digest(token), orgID, role, now.Add(s.inviteTTL), now); err != nil {
		return err
	}
	link := strings.TrimRight(baseURL, "/") + "/app/accept-invitation?token=" + token
	subject, body := "Invitación a TicketFlow", fmt.Sprintf("Acepta la invitación en este enlace: %s", link)
	if s.activity != nil {
		if err = s.activity.QueueEmail(ctx, email, "invitation", subject, body); err != nil {
			return err
		}
		if err = s.activity.RecordInOrg(ctx, actor, &orgID, "user.invited", map[string]any{"email": email, "role": role, "organization_id": orgID}); err != nil {
			return err
		}
	}
	return s.mail.Send(ctx, mail.Message{To: email, Subject: subject, Body: body, CreatedAt: now})
}
func (s *OrganizationService) AcceptInvitation(ctx context.Context, token, name, password string) (models.User, error) {
	if len(password) < 8 || strings.TrimSpace(name) == "" {
		return models.User{}, errors.New("nombre y contraseña de al menos 8 caracteres son obligatorios")
	}
	u, err := s.repo.AcceptInvitation(ctx, digest(strings.TrimSpace(token)), strings.TrimSpace(name), passwordHash(password), s.now())
	if errors.Is(err, repositories.ErrNotFound) {
		return models.User{}, ErrInvitation
	}
	if errors.Is(err, repositories.ErrDuplicate) {
		return models.User{}, ErrEmailTaken
	}
	return u, err
}
func (s *OrganizationService) ChangeRole(ctx context.Context, actor models.User, orgID, userID int64, role models.Role) error {
	if err := s.scope(actor, orgID); err != nil {
		return err
	}
	if role != models.RoleOrgAdmin && role != models.RoleAgent && role != models.RoleClient {
		return errors.New("rol no válido")
	}
	oldRole, err := s.activityRole(ctx, userID, orgID)
	if err != nil {
		return err
	}
	if err = s.repo.SetRole(ctx, userID, orgID, role); err != nil {
		return err
	}
	if s.activity != nil {
		return s.activity.RecordInOrg(ctx, actor, &orgID, "user.role_changed", map[string]any{"user_id": userID, "from": oldRole, "to": role})
	}
	return nil
}
func (s *OrganizationService) SetUserActive(ctx context.Context, actor models.User, orgID, userID int64, active bool) error {
	if err := s.scope(actor, orgID); err != nil {
		return err
	}
	if actor.Role == models.RoleOrgAdmin && actor.ID == userID {
		return ErrForbidden
	}
	if err := s.repo.SetActive(ctx, userID, orgID, active); err != nil {
		return err
	}
	if s.activity != nil {
		action := "user.deactivated"
		if active {
			action = "user.reactivated"
		}
		return s.activity.RecordInOrg(ctx, actor, &orgID, action, map[string]any{"user_id": userID})
	}
	return nil
}

func (s *OrganizationService) activityRole(ctx context.Context, userID, orgID int64) (models.Role, error) {
	if s.activity != nil {
		return s.activity.repo.UserRole(ctx, userID, orgID)
	}
	users, err := s.repo.ListUsers(ctx, orgID)
	if err != nil {
		return "", err
	}
	for _, user := range users {
		if user.ID == userID {
			return user.Role, nil
		}
	}
	return "", repositories.ErrNotFound
}
