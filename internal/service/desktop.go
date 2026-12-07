package service

import (
	"encoding/json"
	"net"
	"strconv"
	"time"

	"github.com/jniltinho/reqfire/internal/model"
)

// What only a desktop window uses: who it is remembered for, and whether it serves the console on the network.
// Both are rows of their own in the settings table, not part of Settings: that document is readable by every role
// and is written into the settings export, and neither belongs in another installation.
const (
	rememberKey = "desktop.remember"
	networkKey  = "desktop.network"
)

// RememberDays is how long a window stays signed in without being opened.
const RememberDays = 30

// remembered is the user a desktop window opens signed in as.
type remembered struct {
	UserID uint `json:"user_id"`
	// Check is the hash of the user's stored password hash: a changed password ends the remembering, wherever it
	// was changed (the console, the Users page, the command line).
	Check     string    `json:"check"`
	ExpiresAt time.Time `json:"expires_at"`
}

// RememberWindow makes the desktop window open signed in as u, for RememberDays from now.
func (s *Service) RememberWindow(u *model.User) error {
	b, _ := json.Marshal(remembered{UserID: u.ID, Check: tokenHash(u.PasswordHash), ExpiresAt: s.now().AddDate(0, 0, RememberDays)})
	return s.DB.Save(&model.Setting{Key: rememberKey, Value: string(b)}).Error
}

// ForgetWindow ends the remembering of userID; of whoever it is when userID is 0.
func (s *Service) ForgetWindow(userID uint) error {
	if r := s.remembered(); r != nil && (userID == 0 || r.UserID == userID) {
		return s.DB.Delete(&model.Setting{}, "key = ?", rememberKey).Error
	}
	return nil
}

func (s *Service) remembered() *remembered {
	var rows []model.Setting
	var r remembered
	if s.DB.Find(&rows, "key = ?", rememberKey).Error != nil || len(rows) == 0 || json.Unmarshal([]byte(rows[0].Value), &r) != nil {
		return nil
	}
	return &r
}

// RememberedUser is the user the desktop window opens signed in as, and counts the RememberDays again from now.
// It is nil, and the remembering ends, once the time is over, the account is disabled or its password changed.
func (s *Service) RememberedUser() *model.User {
	r := s.remembered()
	if r == nil {
		return nil
	}
	var u model.User
	if s.now().After(r.ExpiresAt) || s.DB.Limit(1).Find(&u, r.UserID).Error != nil || !u.Enabled || r.Check != tokenHash(u.PasswordHash) {
		_ = s.ForgetWindow(0)
		return nil
	}
	if s.RememberWindow(&u) != nil {
		return nil
	}
	return &u
}

// Network is whether a desktop window serves the console on the network, and where.
type Network struct {
	Enabled bool `json:"enabled"`
	// Host is one IPv4 address of this computer, or 0.0.0.0 for all of them.
	Host string `json:"host"`
	Port int    `json:"port"`
}

// AllAddresses is the Host that listens on every address of the computer.
const AllAddresses = "0.0.0.0"

// Network returns the stored choice: off, on port 8080, until an administrator saves one.
func (s *Service) Network() Network {
	n := Network{Port: 8080}
	var rows []model.Setting
	if s.DB.Find(&rows, "key = ?", networkKey).Error == nil && len(rows) > 0 {
		_ = json.Unmarshal([]byte(rows[0].Value), &n)
	}
	return n
}

// SaveNetwork validates and stores the choice. Turning it on is refused while the administrator's password is
// still the generated one: the console must not be reachable from the network with a password nobody chose.
func (s *Service) SaveNetwork(n Network) error {
	f := map[string]string{}
	ip := net.ParseIP(n.Host).To4()
	switch {
	case ip == nil:
		f["host"] = "an IPv4 address of this computer, or " + AllAddresses + " for all of them"
	case n.Enabled && n.Host != AllAddresses && !ip.IsLoopback() && !oneOf(n.Host, LocalIPv4()...):
		f["host"] = "this computer has no address " + n.Host + " now"
	}
	if n.Port < 1024 || n.Port > 65535 {
		f["port"] = "1024 to 65535"
	}
	if len(f) > 0 {
		return Invalid(f)
	}
	if n.Enabled && s.PendingAdmin() != nil {
		return Conflict("choose the administrator password before serving the console on the network")
	}
	n.Host = ip.String()
	b, _ := json.Marshal(n)
	return s.DB.Save(&model.Setting{Key: networkKey, Value: string(b)}).Error
}

// Addr is the address the choice listens on.
func (n Network) Addr() string { return net.JoinHostPort(n.Host, strconv.Itoa(n.Port)) }

// LocalIPv4 lists the IPv4 addresses of this computer's network interfaces, loopback left out.
func LocalIPv4() []string {
	out := []string{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip := n.IP.To4(); ip != nil && !ip.IsLoopback() {
				out = append(out, ip.String())
			}
		}
	}
	return out
}
