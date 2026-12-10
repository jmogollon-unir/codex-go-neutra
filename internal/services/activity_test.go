package services

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"ticketflow/internal/mail"
	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
)

func TestAuditEventsAndPersonalNotifications(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = repositories.Init(db); err != nil {
		t.Fatal(err)
	}
	sender := mail.NewMemory()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	activity := NewActivity(repositories.NewActivity(db), sender, logger)
	auth := NewAuth(repositories.NewAuth(db), sender, time.Hour, time.Hour, activity)
	if err = auth.BootstrapGlobalAdmin(ctx, "root@example.com", "Root", "long-bootstrap-password"); err != nil {
		t.Fatal(err)
	}
	global, _, err := auth.repo.UserByEmail(ctx, "root@example.com")
	if err != nil {
		t.Fatal(err)
	}
	orgs := NewOrganizationService(repositories.NewOrganizations(db), sender, time.Hour, activity)
	org, err := orgs.Create(global, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	invite := func(email, name string, role models.Role) models.User {
		t.Helper()
		if e := orgs.Invite(ctx, global, org.ID, email, role, "https://ticketflow.test"); e != nil {
			t.Fatal(e)
		}
		messages := sender.Messages()
		token := strings.TrimPrefix(strings.TrimSpace(messages[len(messages)-1].Body), "Acepta la invitación en este enlace: ")
		parsed, e := url.Parse(token)
		if e != nil {
			t.Fatal(e)
		}
		user, e := orgs.AcceptInvitation(ctx, parsed.Query().Get("token"), name, "ticket-test-password")
		if e != nil {
			t.Fatal(e)
		}
		return user
	}
	agent := invite("agent@example.com", "Agent", models.RoleAgent)
	client := invite("client@example.com", "Client", models.RoleClient)
	session, err := auth.Login(ctx, client.Email, "ticket-test-password")
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.Logout(ctx, session.Token); err != nil {
		t.Fatal(err)
	}
	tickets := NewTicketService(repositories.NewTickets(db), repositories.NewReports(db), activity)
	ticket, err := tickets.Create(ctx, client, 0, "VPN failure", "Cannot connect", models.PriorityHigh, "network", []string{"vpn"})
	if err != nil {
		t.Fatal(err)
	}
	if err = tickets.Assign(ctx, global, ticket.ID, &agent.ID); err != nil {
		t.Fatal(err)
	}
	if err = tickets.ChangeStatus(ctx, agent, ticket.ID, models.StatusResolved); err != nil {
		t.Fatal(err)
	}
	if err = tickets.Update(ctx, client, ticket.ID, "VPN failure updated", "Cannot connect after reboot", models.PriorityUrgent, "network", []string{"vpn", "blocking"}); err != nil {
		t.Fatal(err)
	}
	if err = tickets.RecordExport(ctx, client, "csv", url.Values{"status": {"resuelto"}}, 1); err != nil {
		t.Fatal(err)
	}
	if err = orgs.ChangeRole(ctx, global, org.ID, client.ID, models.RoleAgent); err != nil {
		t.Fatal(err)
	}
	events, total, err := activity.ListAudit(ctx, global, url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	if total < 9 {
		t.Fatalf("only %d audit records: %+v", total, events)
	}
	seen := map[string]bool{}
	for _, event := range events {
		seen[event.Action] = true
		if event.UserID == 0 || event.At.IsZero() {
			t.Errorf("audit entry missing actor or date: %+v", event)
		}
	}
	for _, action := range []string{"auth.login", "auth.logout", "user.invited", "user.role_changed", "ticket.created", "ticket.assigned", "ticket.status_changed", "ticket.updated", "ticket.exported"} {
		if !seen[action] {
			t.Errorf("missing audit action %s", action)
		}
	}
	if _, _, err = activity.ListAudit(ctx, client, url.Values{}); err != ErrAdminOnly {
		t.Fatalf("non-admin audit access: %v", err)
	}
	agentNotifications, err := activity.ListNotifications(ctx, agent)
	if err != nil {
		t.Fatal(err)
	}
	clientNotifications, err := activity.ListNotifications(ctx, client)
	if err != nil {
		t.Fatal(err)
	}
	if len(agentNotifications) != 2 || agentNotifications[0].Type != "ticket_assigned" && agentNotifications[1].Type != "ticket_assigned" {
		t.Fatalf("agent notifications=%+v", agentNotifications)
	}
	if len(clientNotifications) != 2 || clientNotifications[0].Type != "ticket_status" && clientNotifications[1].Type != "ticket_status" {
		t.Fatalf("client notifications=%+v", clientNotifications)
	}
}
