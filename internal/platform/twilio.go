package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Xe/amigo/internal/core"
)

var (
	accountPattern      = regexp.MustCompile(`^AC[0-9a-fA-F]{32}$`)
	servicePattern      = regexp.MustCompile(`^VA[0-9a-fA-F]{32}$`)
	verificationPattern = regexp.MustCompile(`^VE[0-9a-fA-F]{32}$`)
	codePattern         = regexp.MustCompile(`^[0-9]{6}$`)
)

type twilio struct {
	limiter
	client                  *http.Client
	account, token, service string
}

func RegisterStaging(a *core.App, key []byte, accountSID, authToken, serviceSID string) error {
	if len(key) < 32 || bytes.Equal(key, make([]byte, len(key))) || !accountPattern.MatchString(accountSID) || !servicePattern.MatchString(serviceSID) || strings.TrimSpace(authToken) == "" {
		return errors.New("invalid staging session or verification configuration")
	}
	provider := &twilio{limiter: newLimiter(), account: accountSID, token: authToken, service: serviceSID, client: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	s := &server{App: a, key: bytes.Clone(key), otp: provider}
	s.register()
	return nil
}

type verification struct{ SID, Status, To string }

func (t *twilio) post(ctx context.Context, path string, form url.Values) (verification, bool) {
	var v verification
	endpoint := "https://verify.twilio.com/v2/Services/" + t.service + "/" + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return v, false
	}
	req.SetBasicAuth(t.account, t.token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(req)
	if err != nil {
		return v, false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return v, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || json.Unmarshal(body, &v) != nil {
		return verification{}, false
	}
	return v, true
}

func (t *twilio) Start(ctx context.Context, phone, ip, locale string) (string, bool) {
	if !international.MatchString(phone) || !t.reserve(phone, ip) {
		return "", false
	}
	language := "en"
	if locale == "pt-BR" {
		language = "pt-BR"
	}
	v, ok := t.post(ctx, "Verifications", url.Values{"To": {phone}, "Channel": {"whatsapp"}, "Locale": {language}})
	if !ok || v.Status != "pending" || v.To != phone || !verificationPattern.MatchString(v.SID) {
		return "", false
	}
	t.set(phone, v.SID, "")
	return v.SID, true
}

func (t *twilio) Verify(ctx context.Context, phone, ip, sid, code string) bool {
	if _, ok := t.attempt(phone, ip, sid); !ok || !codePattern.MatchString(code) {
		return false
	}
	v, ok := t.post(ctx, "VerificationCheck", url.Values{"VerificationSid": {sid}, "Code": {code}})
	return ok && v.Status == "approved" && v.To == phone && v.SID == sid && t.consume(phone, sid)
}
