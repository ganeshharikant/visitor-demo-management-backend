package mailer

import (
	"fmt"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
)

type Sender struct{ host, port, username, password, from, brochure, catalogue string }

func New() Sender {
	return Sender{os.Getenv("SMTP_HOST"), env("SMTP_PORT", "587"), os.Getenv("SMTP_USERNAME"), os.Getenv("SMTP_PASSWORD"), os.Getenv("SMTP_FROM"), os.Getenv("BROCHURE_PATH"), os.Getenv("CATALOGUE_PATH")}
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func (s Sender) Send(to, name string) error {
	if s.host == "" || s.from == "" {
		return fmt.Errorf("SMTP is not configured; set SMTP_HOST and SMTP_FROM")
	}
	if s.brochure == "" || s.catalogue == "" {
		return fmt.Errorf("brochure and catalogue paths are not configured")
	}
	for _, p := range []string{s.brochure, s.catalogue} {
		if _, err := os.Stat(p); err != nil {
			return fmt.Errorf("attachment unavailable: %s", filepath.Base(p))
		}
	}
	boundary := "vdms-local-boundary"
	var msg strings.Builder
	msg.WriteString("From: " + s.from + "\r\nTo: " + to + "\r\nSubject: Product brochure and catalogue\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n\r\n--" + boundary + "\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nDear " + name + ",\r\n\r\nThank you for your interest in our products and solutions. Please find attached our product brochure and catalogue for your reference. Feel free to contact us if you require additional information or would like to schedule a product demonstration.\r\n\r\nBest Regards,\r\nTeam\r\n")
	for _, p := range []string{s.brochure, s.catalogue} {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		filename := filepath.Base(p)
		msg.WriteString("--" + boundary + "\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=\"" + filename + "\"\r\nContent-Transfer-Encoding: base64\r\n\r\n" + encode(data) + "\r\n")
	}
	msg.WriteString("--" + boundary + "--\r\n")
	var auth smtp.Auth
	if s.username != "" {
		auth = smtp.PlainAuth("", s.username, s.password, s.host)
	}
	return smtp.SendMail(s.host+":"+s.port, auth, s.from, []string{to}, []byte(msg.String()))
}
func encode(b []byte) string {
	const table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	out := make([]byte, ((len(b)+2)/3)*4)
	n := 0
	for i := 0; i < len(b); i += 3 {
		a := int(b[i])
		c, d := 0, 0
		rem := len(b) - i
		if rem > 1 {
			c = int(b[i+1])
		}
		if rem > 2 {
			d = int(b[i+2])
		}
		x := a<<16 | c<<8 | d
		out[n] = table[(x>>18)&63]
		out[n+1] = table[(x>>12)&63]
		if rem > 1 {
			out[n+2] = table[(x>>6)&63]
		} else {
			out[n+2] = '='
		}
		if rem > 2 {
			out[n+3] = table[x&63]
		} else {
			out[n+3] = '='
		}
		n += 4
	}
	return string(out)
}
