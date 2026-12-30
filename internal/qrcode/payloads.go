package qrcode

import (
	"fmt"
	"net/url"
	"strings"
)

// WiFiPayload builds a standard ZXing/iOS/Android Wi-Fi QR string.
func WiFiPayload(ssid, password, security string, hidden bool) string {
	sec := strings.ToUpper(strings.TrimSpace(security))
	switch sec {
	case "WPA", "WPA2", "WPA3", "WPA/WPA2", "WPA/WPA2/WPA3", "":
		sec = "WPA"
	case "WEP":
		sec = "WEP"
	case "NONE", "OPEN", "NOPASS":
		sec = "nopass"
	}
	h := ""
	if hidden {
		h = "H:true;"
	}
	return fmt.Sprintf("WIFI:T:%s;S:%s;P:%s;%s;", sec, escapeWiFi(ssid), escapeWiFi(password), h)
}

func escapeWiFi(v string) string {
	r := strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`, `:`, `\:`, `"`, `\"`)
	return r.Replace(v)
}

// EmailPayload builds a mailto: URI with optional subject and body.
func EmailPayload(to, subject, body string) string {
	to = strings.TrimSpace(to)
	q := url.Values{}
	if strings.TrimSpace(subject) != "" {
		q.Set("subject", subject)
	}
	if strings.TrimSpace(body) != "" {
		q.Set("body", body)
	}
	if len(q) == 0 {
		return "mailto:" + to
	}
	return "mailto:" + to + "?" + q.Encode()
}

// PhonePayload builds a tel: or sms: URI.
func PhonePayload(number, smsBody string) string {
	num := strings.TrimSpace(number)
	if strings.TrimSpace(smsBody) != "" {
		return "SMSTO:" + num + ":" + smsBody
	}
	return "tel:" + num
}

// VCardPayload builds a compact vCard 3.0 contact payload.
func VCardPayload(name, phone, email, org, website string) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCARD\nVERSION:3.0\n")
	if n := cleanVCard(name); n != "" {
		fmt.Fprintf(&b, "FN:%s\nN:%s;;;;\n", n, n)
	}
	if o := cleanVCard(org); o != "" {
		fmt.Fprintf(&b, "ORG:%s\n", o)
	}
	if p := cleanVCard(phone); p != "" {
		fmt.Fprintf(&b, "TEL;TYPE=CELL:%s\n", p)
	}
	if e := cleanVCard(email); e != "" {
		fmt.Fprintf(&b, "EMAIL:%s\n", e)
	}
	if w := cleanVCard(website); w != "" {
		fmt.Fprintf(&b, "URL:%s\n", w)
	}
	b.WriteString("END:VCARD")
	return b.String()
}

func cleanVCard(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", "", "\n", " ").Replace(s))
}
