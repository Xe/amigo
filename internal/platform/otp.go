package platform

import (
	"context"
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
	Start(ctx context.Context, phone, ip, locale string) (string, bool)
	Verify(ctx context.Context, phone, ip, sid, code string) bool
}

type challenge struct {
	code, sid string
	sent      time.Time
	attempts  int
}

type developmentInbox struct{ limiter }
type limiter struct {
	mu       sync.Mutex
	codes    map[string]challenge
	attempts map[string][]time.Time
}

func newInbox() *developmentInbox {
	return &developmentInbox{newLimiter()}
}
func newLimiter() limiter {
	return limiter{codes: make(map[string]challenge), attempts: make(map[string][]time.Time)}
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

func (d *limiter) allow(key string, limit int, now time.Time) bool {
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

func (d *limiter) reserve(phone, ip string) bool {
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
	d.codes[phone] = challenge{sent: now}
	return true
}

func (d *limiter) set(phone, sid, code string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.codes[phone] = challenge{sent: time.Now(), sid: sid, code: code}
}

func (d *limiter) attempt(phone, ip, sid string) (challenge, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	item, ok := d.codes[phone]
	if !d.allow("verify:"+ip, 80, now) || !ok || sid == "" || item.sid != sid || !d.allow("verifyPhone:"+phone, 12, now) || item.attempts >= 5 || now.Sub(item.sent) >= 5*time.Minute {
		return challenge{}, false
	}
	item.attempts++
	d.codes[phone] = item
	return item, true
}
func (d *limiter) consume(phone, sid string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	item := d.codes[phone]
	if sid == "" || item.sid != sid {
		return false
	}
	item.sid = ""
	item.code = ""
	d.codes[phone] = item
	return true
}
func (d *developmentInbox) Start(ctx context.Context, phone, ip, locale string) (string, bool) {
	if !d.reserve(phone, ip) {
		return "", false
	}
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", false
	}
	sid := rand.Text()
	d.set(phone, sid, n.Add(n, big.NewInt(100000)).String())
	return sid, true
}

func (d *developmentInbox) Verify(ctx context.Context, phone, ip, sid, code string) bool {
	item, ok := d.attempt(phone, ip, sid)
	return ok && subtle.ConstantTimeCompare([]byte(code), []byte(item.code)) == 1 && d.consume(phone, sid)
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
