package services

import (
	"context"
	"database/sql"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
	"ticketflow/internal/mail"
	"ticketflow/internal/models"
	"ticketflow/internal/repositories"
)

func ticketActors(t *testing.T) (*TicketService, models.User, models.User, models.User, int64) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err = repositories.Init(db); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m := mail.NewMemory()
	orgService := NewOrganizationService(repositories.NewOrganizations(db), m, time.Hour)
	ctx := context.Background()
	global := models.User{ID: 900, Role: models.RoleGlobalAdmin, Active: true}
	org, err := orgService.Create(global, "Ticket Org")
	if err != nil {
		t.Fatal(err)
	}
	makeUser := func(email, name string, role models.Role) models.User {
		t.Helper()
		if e := orgService.Invite(ctx, global, org.ID, email, role, "https://ticketflow.local"); e != nil {
			t.Fatal(e)
		}
		messages := m.Messages()
		body := messages[len(messages)-1].Body
		parsed, e := url.Parse(strings.TrimPrefix(body, "Acepta la invitación en este enlace: "))
		if e != nil {
			t.Fatal(e)
		}
		u, e := orgService.AcceptInvitation(ctx, parsed.Query().Get("token"), name, "ticket-password")
		if e != nil {
			t.Fatal(e)
		}
		return u
	}
	client := makeUser("owner@example.com", "Owner", models.RoleClient)
	other := makeUser("other@example.com", "Other", models.RoleClient)
	agent := makeUser("agent@example.com", "Agent", models.RoleAgent)
	svc := NewTicketService(repositories.NewTickets(db), repositories.NewReports(db))
	return svc, client, other, agent, org.ID
}

func TestTicketScopeFiltersPaginationAndCounts(t *testing.T) {
	ctx := context.Background()
	svc, owner, other, agent, _ := ticketActors(t)
	createdAt := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return createdAt }
	first, err := svc.Create(ctx, owner, 0, "VPN login failure", "Cannot connect to VPN", models.PriorityHigh, "network", []string{"VPN", "urgent"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Create(ctx, owner, 0, "Email sync", "mail sync stopped", models.PriorityLow, "email", []string{"mail"})
	if err != nil {
		t.Fatal(err)
	}
	third, err := svc.Create(ctx, other, 0, "VPN after update", "VPN issue on laptop", models.PriorityMedium, "network", []string{"vpn"})
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Assign(ctx, agent, first.ID, &agent.ID); err != nil {
		t.Fatal(err)
	}
	if err = svc.ChangeStatus(ctx, agent, first.ID, models.StatusInProgress); err != nil {
		t.Fatal(err)
	}
	ownerList, err := svc.List(ctx, owner, url.Values{})
	if err != nil {
		t.Fatal(err)
	}
	if ownerList.Total != 2 {
		t.Fatalf("client sees %d tickets, want 2", ownerList.Total)
	}
	exported, err := svc.ExportTickets(ctx, owner, url.Values{"per_page": {"1"}})
	if err != nil || len(exported) != 2 {
		t.Fatalf("client export visibility rows=%d err=%v", len(exported), err)
	}
	for _, ticket := range exported {
		if ticket.CreatedBy != owner.ID {
			t.Fatalf("client export leaked ticket %d", ticket.ID)
		}
	}
	otherList, err := svc.List(ctx, other, url.Values{})
	if err != nil || otherList.Total != 1 {
		t.Fatalf("other client list=%+v err=%v", otherList, err)
	}
	if _, err = svc.Get(ctx, other, first.ID); err != ErrTicketNotFound {
		t.Fatalf("cross-client get err=%v", err)
	}
	agentList, err := svc.List(ctx, agent, url.Values{})
	if err != nil || agentList.Total != 3 {
		t.Fatalf("agent list=%+v err=%v", agentList, err)
	}
	filtered, err := svc.List(ctx, agent, url.Values{"q": {"vpn"}, "status": {"en_progreso"}, "priority": {"alta"}, "category": {"network"}, "tag": {"urgent"}, "agent_id": {"3"}, "created_from": {"2026-02-01T00:00:00Z"}, "created_to": {"2026-02-01T23:59:59Z"}})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.Total != 1 || filtered.Items[0].ID != first.ID {
		t.Fatalf("combined filter result=%+v", filtered)
	}
	page, err := svc.List(ctx, agent, url.Values{"per_page": {"1"}, "page": {"2"}, "sort": {"title"}, "dir": {"asc"}})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0].Title != "VPN after update" {
		t.Fatalf("pagination/sort=%+v", page)
	}
	counts, err := svc.Counts(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if counts[models.StatusInProgress] != 1 || counts[models.StatusOpen] != 1 {
		t.Fatalf("client counts=%v", counts)
	}
	if err = svc.Update(ctx, owner, second.ID, "Email delivery", "Mail server down", models.PriorityUrgent, "email", []string{"mail", "blocking"}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, owner, second.ID)
	if err != nil || got.Priority != models.PriorityUrgent || len(got.Tags) != 2 {
		t.Fatalf("updated ticket=%+v err=%v", got, err)
	}
	if err = svc.Delete(ctx, agent, third.ID); err != ErrTicketForbidden {
		t.Fatalf("agent delete err=%v", err)
	}
	if err = svc.Delete(ctx, owner, second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.List(ctx, agent, url.Values{"sort": {"whatever"}}); err != ErrTicketInvalid {
		t.Fatalf("unsafe sort error=%v", err)
	}
}

func TestGlobalTicketRequiresOrganizationAndClientCannotChangeStatus(t *testing.T) {
	ctx := context.Background()
	svc, client, _, _, orgID := ticketActors(t)
	global := client
	global.Role = models.RoleGlobalAdmin
	if _, err := svc.Create(ctx, global, 0, "Global ticket", "Need help", models.PriorityMedium, "general", nil); err != ErrOrganization {
		t.Fatalf("global without org error=%v", err)
	}
	ticket, err := svc.Create(ctx, client, 0, "Cannot resolve", "Needs support", models.PriorityMedium, "general", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.ChangeStatus(ctx, client, ticket.ID, models.StatusResolved); err != ErrTicketForbidden {
		t.Fatalf("client status change error=%v", err)
	}
	created, err := svc.Create(ctx, global, orgID, "Global ticket", "Need help", models.PriorityMedium, "general", nil)
	if err != nil {
		t.Fatal(err)
	}
	globalList, err := svc.List(ctx, global, url.Values{"organization_id": {strconv.FormatInt(orgID, 10)}})
	if err != nil || globalList.Total != 2 {
		t.Fatalf("global organization filter=%+v err=%v", globalList, err)
	}
	if err = svc.Delete(ctx, global, created.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.List(ctx, global, url.Values{"organization_id": {"not-an-id"}}); err != ErrTicketInvalid {
		t.Fatalf("invalid global organization filter error=%v", err)
	}
}

func TestMonthlyReportGroupsVisibleOpenedAndClosedByAgent(t *testing.T) {
	ctx := context.Background()
	svc, client, other, agent, _ := ticketActors(t)
	at := time.Date(2026, 3, 5, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return at }
	open, err := svc.Create(ctx, client, 0, "Still open", "Current open ticket", models.PriorityLow, "ops", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Assign(ctx, agent, open.ID, &agent.ID); err != nil {
		t.Fatal(err)
	}
	closed, err := svc.Create(ctx, client, 0, "Closed this month", "Closed in March", models.PriorityMedium, "ops", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Assign(ctx, agent, closed.ID, &agent.ID); err != nil {
		t.Fatal(err)
	}
	if err = svc.ChangeStatus(ctx, agent, closed.ID, models.StatusClosed); err != nil {
		t.Fatal(err)
	}
	otherTicket, err := svc.Create(ctx, other, 0, "Other customer's ticket", "Also open", models.PriorityLow, "ops", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = svc.Assign(ctx, agent, otherTicket.ID, &agent.ID); err != nil {
		t.Fatal(err)
	}
	clientRows, err := svc.MonthlyReport(ctx, client, "2026-03")
	if err != nil {
		t.Fatal(err)
	}
	if len(clientRows) != 1 || clientRows[0].Opened != 1 || clientRows[0].Closed != 1 || clientRows[0].AgentID == nil || *clientRows[0].AgentID != agent.ID {
		t.Fatalf("client monthly rows=%+v", clientRows)
	}
	agentRows, err := svc.MonthlyReport(ctx, agent, "2026-03")
	if err != nil {
		t.Fatal(err)
	}
	if len(agentRows) != 1 || agentRows[0].Opened != 2 || agentRows[0].Closed != 1 {
		t.Fatalf("agent monthly rows=%+v", agentRows)
	}
	if _, err = svc.MonthlyReport(ctx, client, "2026-13"); err != ErrTicketInvalid {
		t.Fatalf("invalid month error=%v", err)
	}
}
