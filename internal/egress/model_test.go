package egress

import "testing"

func TestMemberRoutes(t *testing.T) {
	p := Plan{Revision: 7, Policies: []Policy{{Members: []string{"east"}}, {Members: []string{"north"}}}}
	if len(p.Routes("east")) != 0 {
		t.Fatal("published before ack")
	}
	p.Report = &Report{Revision: 6, Results: []Result{{IPs: []string{"198.51.100.10"}}, {IPs: []string{"198.51.100.10"}}}}
	if len(p.Routes("")) != 0 {
		t.Fatal("stale revision")
	}
	p.Report.Revision = 7
	for _, id := range []string{"east", "north", ""} {
		if got := p.Routes(id); len(got) != 1 || got[0] != "198.51.100.10/32" {
			t.Fatal(id, got)
		}
	}
	if len(p.Routes("west")) != 0 {
		t.Fatal("unauthorized route")
	}
}
func TestValidate(t *testing.T) {
	r := Policy{Target: "office.demo.test", Members: []string{"east"}, Group: "team", Port: 443, Primary: "wan", Backup: "private"}
	sources := map[string]string{"east": "100.64.1.1"}
	if err := Validate([]Policy{r}, sources); err != nil {
		t.Fatal(err)
	}
	if Validate([]Policy{r}, nil) == nil || Validate([]Policy{r, r}, sources) == nil {
		t.Fatal("foreign member or duplicate")
	}
	for _, v := range []string{"100.64.1.1", "localhost", "0.0.0.0/0", "127.0.0.1", "*.test", "10.0.0.1", "169.254.169.254", "224.0.0.1", "::1"} {
		r.Target = v
		if Validate([]Policy{r}, sources) == nil {
			t.Fatal(v)
		}
	}
}
