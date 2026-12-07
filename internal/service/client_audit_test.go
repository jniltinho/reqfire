package service

import (
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

func TestAuditClientSanitizes(t *testing.T) {
	s := newSvc(t)
	s.AuditClient(admin, "client.send", "POST", apiclient.AuditTarget("https://user:pw@api.example.org/orders?key=abc#f", ""), 201, "")
	s.AuditClient(admin, "client.send", "GET", apiclient.AuditTarget("https://api.example.org/t/s3cr3t", "/t/{{token}}"), 0, "dns")
	s.AuditClient(admin, "client.send", "GET", apiclient.AuditTarget("https://other.example.org/", ""), 0, apiclient.RefusedSecret)
	var ev []model.Event
	s.DB.Order("id").Find(&ev)
	if len(ev) != 3 {
		t.Fatalf("%d events", len(ev))
	}
	all := ""
	for _, e := range ev {
		all += e.Target + " " + e.Detail + "|"
	}
	for _, bad := range []string{"abc", "pw", "s3cr3t", "#f"} {
		if strings.Contains(all, bad) {
			t.Fatalf("leaked %q: %s", bad, all)
		}
	}
	if ev[0].Target != "POST https://api.example.org/orders" || ev[0].Result != "ok" || ev[0].Detail != "status 201" {
		t.Fatalf("%+v", ev[0])
	}
	if ev[1].Target != "GET https://api.example.org/t/{{token}}" || ev[1].Result != "error" || ev[1].Detail != "dns" {
		t.Fatalf("%+v", ev[1])
	}
	if ev[2].Result != "denied" || ev[2].Detail != apiclient.RefusedSecret {
		t.Fatalf("%+v", ev[2])
	}
}
