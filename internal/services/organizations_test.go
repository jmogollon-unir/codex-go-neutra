package services

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"ticketflow/internal/mail"
	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
)

func organizationFixture(t *testing.T) (*Auth, *OrganizationService, *mail.Memory) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err = repositories.Init(db); err != nil {
		t.Fatal(err)
	}
	m := mail.NewMemory()
	a := NewAuth(repositories.NewAuth(db), m, time.Hour, time.Hour)
	o := NewOrganizationService(repositories.NewOrganizations(db), m, 24*time.Hour)
	t.Cleanup(func() { db.Close() })
	return a, o, m
}
func TestOrganizationRolesInvitationAndDeactivation(t *testing.T) {
	ctx := context.Background()
	a, o, m := organizationFixture(t)
	global := models.User{ID: 99, Role: models.RoleGlobalAdmin}
	org, err := o.Create(global, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = o.Create(models.User{Role: models.RoleAgent}, "Nope"); err != ErrForbidden {
		t.Fatalf("non-global create error=%v", err)
	}
	admin, err := a.Register(ctx, "owner@example.com", "Owner", "owner-password")
	if err != nil {
		t.Fatal(err)
	}
	admin.Role = models.RoleOrgAdmin
	admin.OrganizationID = &org.ID
	if err = o.Invite(ctx, admin, org.ID, "new@example.com", models.RoleClient, "https://tickets.example"); err != nil {
		t.Fatal(err)
	}
	msg := m.Messages()[0]
	parsed, err := url.Parse(strings.TrimSpace(strings.TrimPrefix(msg.Body, "Acepta la invitación en este enlace: ")))
	if err != nil {
		t.Fatal(err)
	}
	invitation := parsed.Query().Get("token")
	if invitation == "" {
		t.Fatal("invitation link missing token")
	}
	client, err := o.AcceptInvitation(ctx, invitation, "New Client", "new-password")
	if err != nil {
		t.Fatal(err)
	}
	if client.Role != models.RoleClient || client.OrganizationID == nil || *client.OrganizationID != org.ID {
		t.Fatalf("wrong membership: %+v", client)
	}
	if _, err = o.AcceptInvitation(ctx, invitation, "Replay", "other-password"); err != ErrInvitation {
		t.Fatalf("single use not enforced: %v", err)
	}
	clientSession, err := a.Login(ctx, client.Email, "new-password")
	if err != nil {
		t.Fatal(err)
	}
	if err = o.SetUserActive(ctx, admin, org.ID, client.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Authenticate(ctx, clientSession.Token); err == nil {
		t.Fatal("disabled user session remained valid")
	}
	if _, err = a.Login(ctx, client.Email, "new-password"); err == nil {
		t.Fatal("disabled user could sign in")
	}
	if err = o.SetUserActive(ctx, admin, org.ID, client.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Login(ctx, client.Email, "new-password"); err != nil {
		t.Fatal("reactivated user could not sign in:", err)
	}
	otherOrg, err := o.Create(global, "Other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = o.ListUsers(ctx, admin, otherOrg.ID); err != ErrForbidden {
		t.Fatalf("cross-organization list error=%v", err)
	}
	if err = o.DeactivateOrganization(global, org.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Login(ctx, client.Email, "new-password"); err == nil {
		t.Fatal("member of inactive organization could sign in")
	}
}

func TestOrgAdminCannotAssignGlobalRole(t *testing.T) {
	_, o, _ := organizationFixture(t)
	global := models.User{ID: 1, Role: models.RoleGlobalAdmin}
	org, err := o.Create(global, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	admin := models.User{ID: 2, Role: models.RoleOrgAdmin, OrganizationID: &org.ID}
	if err = o.ChangeRole(context.Background(), admin, org.ID, 3, models.RoleGlobalAdmin); err == nil {
		t.Fatal("organization admin assigned global role")
	}
}
