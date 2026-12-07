package service

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/model"
)

func status(err error) int {
	var se *Error
	if errors.As(err, &se) {
		return se.Status
	}
	return 0
}

func mustUser(t *testing.T, s *Service, id uint, in UserInput) *model.User {
	t.Helper()
	u, err := s.SaveUser(id, in)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// The administrator password is "pending" while it is still the one generated at first start.
func TestFirstPassword(t *testing.T) {
	s := newSvc(t)
	file, err := s.EnsureAdmin()
	if err != nil || file == "" {
		t.Fatalf("first start: %q %v", file, err)
	}
	u := s.PendingAdmin()
	if u == nil || u.Username != "admin" {
		t.Fatalf("pending: %+v", u)
	}
	b, _ := os.ReadFile(file)
	generated := strings.TrimSpace(string(b))
	other, _, err := s.Login("admin", generated, "10.0.0.9")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ChooseFirstPassword(u.ID, "1234567", ""); status(err) != 422 || s.PendingAdmin() == nil {
		t.Fatalf("short password: %v", err)
	}
	if err := s.ChooseFirstPassword(u.ID+1, "long-enough-pw", ""); status(err) != 409 || s.PendingAdmin() == nil {
		t.Fatalf("another account: %v", err)
	}
	if err := s.ChooseFirstPassword(u.ID, "chosen-password", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the generated-password file is still there: %v", err)
	}
	if s.PendingAdmin() != nil {
		t.Fatal("still pending after a password was chosen")
	}
	if _, _, err := s.Login("admin", generated, "10.0.0.9"); status(err) != 401 {
		t.Fatalf("the generated password still signs in: %v", err)
	}
	if _, _, err := s.Login("admin", "chosen-password", "10.0.0.9"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(other); err == nil {
		t.Fatal("the account's other session survived")
	}
	if err := s.ChooseFirstPassword(u.ID, "another-password", ""); status(err) != 409 {
		t.Fatalf("chosen twice: %v", err)
	}

	// a configured password is a chosen one
	s = newSvc(t)
	s.Cfg.AdminPassword = "configured-pw"
	if file, err := s.EnsureAdmin(); err != nil || file != "" || s.PendingAdmin() != nil {
		t.Fatalf("configured: %q %v", file, err)
	}

	// the file left behind after the password was changed means nothing
	s = newSvc(t)
	if _, err := s.EnsureAdmin(); err != nil {
		t.Fatal(err)
	}
	u = s.PendingAdmin()
	mustUser(t, s, u.ID, UserInput{Username: "admin", Role: model.RoleAdmin, Enabled: true, Password: "reset-by-hand"})
	if s.PendingAdmin() != nil {
		t.Fatal("pending with a stale file")
	}
}

// Two answers to the first-password page at once (or a reset on the command line meanwhile): one password wins,
// and it is not written over.
func TestFirstPasswordOnce(t *testing.T) {
	s := newSvc(t)
	if _, err := s.EnsureAdmin(); err != nil {
		t.Fatal(err)
	}
	u := s.PendingAdmin()
	var wg sync.WaitGroup
	start := make(chan struct{})
	won := make(chan string, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pw := "chosen-password-" + string(rune('a'+i))
			<-start
			switch err := s.ChooseFirstPassword(u.ID, pw, ""); {
			case err == nil:
				won <- pw
			case status(err) != 409:
				t.Errorf("%s: %v", pw, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(won)
	if len(won) != 1 {
		t.Fatalf("%d passwords were accepted", len(won))
	}
	if _, _, err := s.Login("admin", <-won, "127.0.0.1"); err != nil {
		t.Fatalf("the accepted password does not sign in: %v", err)
	}
}

func TestSignInLimit(t *testing.T) {
	s := newSvc(t)
	mustUser(t, s, 0, UserInput{Username: "admin", Role: model.RoleAdmin, Enabled: true, Password: "right-password"})
	for i := 0; i < 5; i++ {
		if _, _, err := s.Login("admin", "wrong", "192.168.1.50"); status(err) != 401 {
			t.Fatalf("failure %d: %v", i, err)
		}
	}
	if _, _, err := s.Login("admin", "wrong", "192.168.1.50"); status(err) != 429 {
		t.Fatalf("sixth from the same address: %v", err)
	}
	if _, _, err := s.Login("admin", "right-password", "192.168.1.51"); status(err) != 429 {
		t.Fatalf("the user from another address of the network: %v", err)
	}
	// the owner, on the machine itself, is not locked out by the network's failures
	if _, _, err := s.Login("admin", "right-password", "127.0.0.1"); err != nil {
		t.Fatalf("loopback: %v", err)
	}

	// twenty failures from one address, whatever the user name
	s = newSvc(t)
	for i := 0; i < 20; i++ {
		if _, _, err := s.Login("user"+string(rune('a'+i)), "wrong", "192.168.1.60"); status(err) != 401 {
			t.Fatalf("failure %d: %v", i, err)
		}
	}
	if _, _, err := s.Login("someone-else", "wrong", "192.168.1.60"); status(err) != 429 {
		t.Fatalf("21st from the address: %v", err)
	}
	// a refused address cannot grow the counters with made-up names, however long
	before := len(s.throttle.hits)
	for i := 0; i < 200; i++ {
		_, _, _ = s.Login(strings.Repeat("x", 500)+string(rune('a'+i%26))+string(rune('a'+i/26)), "wrong", "192.168.1.60")
	}
	if len(s.throttle.hits) != before {
		t.Fatalf("the counters grew from %d to %d keys", before, len(s.throttle.hits))
	}
	for k := range s.throttle.hits {
		if len(k) > 40 {
			t.Fatalf("a counter is keyed by %d bytes of what was typed", len(k))
		}
	}

	// right sign-ins are not counted
	s = newSvc(t)
	mustUser(t, s, 0, UserInput{Username: "admin", Role: model.RoleAdmin, Enabled: true, Password: "right-password"})
	for i := 0; i < 8; i++ {
		if _, _, err := s.Login("admin", "right-password", "192.168.1.70"); err != nil {
			t.Fatalf("right sign-in %d: %v", i, err)
		}
	}

	// attempts that arrive together: five are compared, the others refused
	var wg sync.WaitGroup
	start := make(chan struct{})
	codes := make(chan int, 50)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := s.Login("admin", "wrong", "192.168.1.80")
			codes <- status(err)
		}()
	}
	close(start)
	wg.Wait()
	close(codes)
	n := map[int]int{}
	for c := range codes {
		n[c]++
	}
	if n[401] != 5 || n[429] != 45 {
		t.Fatalf("burst: %v", n)
	}
}

// The account keeps the theme the page picked; the server bounds it without knowing the themes.
func TestSetTheme(t *testing.T) {
	s := newSvc(t)
	u := mustUser(t, s, 0, UserInput{Username: "op", Role: model.RoleOperator, Enabled: true, Password: "password-0123"})
	for _, ok := range []string{"navy", "windows-10-dark:flat", "a-theme-of-tomorrow:volume", ""} {
		if err := s.SetTheme(u.ID, ok); err != nil {
			t.Fatalf("%q: %v", ok, err)
		}
		var got model.User
		if s.DB.First(&got, u.ID); got.Theme != ok {
			t.Fatalf("kept %q, want %q", got.Theme, ok)
		}
	}
	for _, bad := range []string{"Navy", "navy flat", "navy;drop", "<script>", "../x", strings.Repeat("a", 65)} {
		if err := s.SetTheme(u.ID, bad); status(err) != 422 {
			t.Fatalf("%q: %v", bad, err)
		}
	}
	// saving the account from Users does not lose it
	_ = s.SetTheme(u.ID, "matrix:flat")
	mustUser(t, s, u.ID, UserInput{Username: "op", FullName: "Op", Role: model.RoleOperator, Enabled: true})
	var got model.User
	if s.DB.First(&got, u.ID); got.Theme != "matrix:flat" {
		t.Fatalf("after an edit of the account: %q", got.Theme)
	}
	// nor does an edit that is still hashing a password when the user picks another theme
	done := make(chan error, 1)
	go func() {
		_, err := s.SaveUser(u.ID, UserInput{Username: "op", Role: model.RoleOperator, Enabled: true, Password: "another-password"})
		done <- err
	}()
	time.Sleep(10 * time.Millisecond)
	if err := s.SetTheme(u.ID, "graphite:volume"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got = model.User{}
	if s.DB.First(&got, u.ID); got.Theme != "graphite:volume" {
		t.Fatalf("an edit of the account wrote the theme back: %q", got.Theme)
	}
}

func TestRememberWindow(t *testing.T) {
	s := newSvc(t)
	now := time.Now()
	s.Now = func() time.Time { return now }
	in := UserInput{Username: "op", Role: model.RoleOperator, Enabled: true, Password: "password-0123"}
	u := mustUser(t, s, 0, in)
	in.Password = ""
	remember := func() {
		t.Helper()
		var cur model.User
		s.DB.First(&cur, u.ID)
		if err := s.RememberWindow(&cur); err != nil {
			t.Fatal(err)
		}
	}
	who := func() uint {
		if r := s.RememberedUser(); r != nil {
			return r.ID
		}
		return 0
	}
	if who() != 0 {
		t.Fatal("remembered before anybody asked")
	}
	remember()
	// each opening counts the days again
	for i := 0; i < 3; i++ {
		now = now.AddDate(0, 0, RememberDays-1)
		if who() != u.ID {
			t.Fatalf("opening %d: forgotten", i)
		}
	}
	now = now.AddDate(0, 0, RememberDays+1)
	if who() != 0 || s.remembered() != nil {
		t.Fatal("remembered after the days were over")
	}

	// disabled, and enabled again before the window next starts
	remember()
	off := in
	off.Enabled = false
	mustUser(t, s, u.ID, off)
	mustUser(t, s, u.ID, in)
	if who() != 0 {
		t.Fatal("remembered after the account was disabled and enabled again")
	}
	// disabled behind the service's back
	remember()
	s.DB.Model(&model.User{}).Where("id = ?", u.ID).Update("enabled", false)
	if who() != 0 {
		t.Fatal("a disabled account is remembered")
	}
	mustUser(t, s, u.ID, in)

	remember()
	role := in
	role.Role = model.RoleViewer
	mustUser(t, s, u.ID, role)
	if who() != 0 {
		t.Fatal("remembered after the role changed")
	}
	remember()
	pw := role
	pw.Password = "another-password"
	mustUser(t, s, u.ID, pw)
	if who() != 0 {
		t.Fatal("remembered after the password was set in Users")
	}
	remember()
	if err := s.ChangePassword(u.ID, "another-password", "a-third-password", ""); err != nil {
		t.Fatal(err)
	}
	if who() != 0 {
		t.Fatal("remembered after the user changed the password")
	}

	remember()
	s.ForgetWindow(u.ID + 1)
	if who() != u.ID {
		t.Fatal("another user's sign-out ended it")
	}
	s.ForgetWindow(u.ID)
	if who() != 0 {
		t.Fatal("still remembered after the sign-out")
	}
}

func TestNetworkChoice(t *testing.T) {
	s := newSvc(t)
	if n := s.Network(); n.Enabled || n.Port != 8080 {
		t.Fatalf("default: %+v", n)
	}
	for _, c := range []struct {
		n     Network
		field string
	}{
		{Network{true, "999.1.1.1", 8080}, "host"},
		{Network{true, "my-pc.local", 8080}, "host"},
		{Network{true, "::1", 8080}, "host"},
		{Network{true, "192.0.2.1", 8080}, "host"}, // a documentation address: not on this computer
		{Network{true, "0.0.0.0", 80}, "port"},
		{Network{true, "0.0.0.0", 70000}, "port"},
	} {
		err := s.SaveNetwork(c.n)
		var se *Error
		if !errors.As(err, &se) || se.Status != 422 || se.Errors[c.field] == "" {
			t.Errorf("%+v: %v", c.n, err)
		}
	}
	if n := s.Network(); n.Enabled {
		t.Fatalf("a refused choice was stored: %+v", n)
	}
	// turning it off must work when the address is no longer here
	if err := s.SaveNetwork(Network{false, "192.0.2.1", 8080}); err != nil {
		t.Fatal(err)
	}
	want := Network{true, "0.0.0.0", 54321}
	if err := s.SaveNetwork(want); err != nil || s.Network() != want {
		t.Fatalf("save: %v %+v", err, s.Network())
	}

	// not part of the export, not changed by an import
	b, _ := json.Marshal(s.Export())
	if strings.Contains(string(b), "54321") || strings.Contains(string(b), "desktop") {
		t.Fatalf("the network choice is in the export: %s", b)
	}
	var bundle Bundle
	_ = json.Unmarshal(b, &bundle)
	if _, err := s.Import(admin, bundle); err != nil || s.Network() != want {
		t.Fatalf("import: %v %+v", err, s.Network())
	}

	// refused while the administrator password is still the generated one
	s = newSvc(t)
	if _, err := s.EnsureAdmin(); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveNetwork(want); status(err) != 409 || s.Network().Enabled {
		t.Fatalf("pending: %v", err)
	}
	if err := s.SaveNetwork(Network{false, "0.0.0.0", 54321}); err != nil {
		t.Fatal(err)
	}
}
