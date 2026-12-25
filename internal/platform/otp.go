package platform

import (
	"crypto/rand"
	"crypto/subtle"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type OTPProvider interface {
	Start(phone, ip string) bool
	Verify(phone, ip, code string) bool
}

type challenge struct {
	code     string
	sent     time.Time
	attempts int
}

type developmentInbox struct {
	mu       sync.Mutex
	codes    map[string]challenge
	attempts map[string][]time.Time
}

func newInbox() *developmentInbox {
	return &developmentInbox{codes: make(map[string]challenge), attempts: make(map[string][]time.Time)}
}

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

var (
	separators    = strings.NewReplacer(" ", "", "(", "", ")", "", "-", "", ".", "")
	international = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
)

func normalize(country, number string) string {
	n := separators.Replace(strings.TrimSpace(number))
	if !strings.HasPrefix(n, "+") {
		switch country {
		case "+1":
			if len(n) == 11 && n[0] == '1' {
				n = n[1:]
			}
		case "+55":
			n = strings.TrimPrefix(n, "0")
		default:
			return ""
		}
		n = country + n
	}
	if !international.MatchString(n) || (strings.HasPrefix(n, "+1") && len(n) != 12) || (strings.HasPrefix(n, "+55") && len(n) != 13 && len(n) != 14) {
		return ""
	}
	return n
}

func (d *developmentInbox) allow(key string, limit int, now time.Time) bool {
	prev := d.attempts[key]
	for len(prev) > 0 && now.Sub(prev[0]) >= 15*time.Minute {
		prev = prev[1:]
	}
	if len(prev) >= limit {
		return false
	}
	d.attempts[key] = append(prev, now)
	return true
}

func (d *developmentInbox) Start(phone, ip string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	for k, times := range d.attempts {
		if now.Sub(times[len(times)-1]) >= 15*time.Minute {
			delete(d.attempts, k)
		}
	}
	for k, v := range d.codes {
		if now.Sub(v.sent) >= 5*time.Minute {
			delete(d.codes, k)
		}
	}
	if phone == "" || !d.allow("send:"+ip, 40, now) || now.Sub(d.codes[phone].sent) < time.Minute || !d.allow("sendPhone:"+phone, 5, now) {
		return false
	}
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return false
	}
	d.codes[phone] = challenge{code: n.Add(n, big.NewInt(100000)).String(), sent: now}
	return true
}

func (d *developmentInbox) Verify(phone, ip, code string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	item, ok := d.codes[phone]
	if !d.allow("verify:"+ip, 80, now) || !ok || !d.allow("verifyPhone:"+phone, 12, now) || item.attempts >= 5 || now.Sub(item.sent) >= 5*time.Minute {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(item.code)) != 1 {
		item.attempts++
		d.codes[phone] = item
		return false
	}
	delete(d.codes, phone)
	return true
}

func (d *developmentInbox) read(phone string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	item := d.codes[phone]
	if time.Since(item.sent) >= 5*time.Minute || item.attempts >= 5 {
		return ""
	}
	return item.code
}
