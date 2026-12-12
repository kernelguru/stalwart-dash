package events

import "strings"

// Auth-Challenges: Viele Clients (CalDAV/CardDAV unter iOS, ActiveSync,
// Autodiscover, Webmail) schicken die erste Anfrage absichtlich ohne
// Zugangsdaten, bekommen ein 401 und melden sich dann mit Login erneut an.
// Stalwart protokolliert diesen ersten Versuch als auth.failed mit
// "Missing Authorization header". Das ist kein Fehl-Login und wird deshalb
// als eigener, neutraler Typ geführt.
const (
	EvAuthChallenge = "auth.challenge"
	FOrigEvent      = "origEvent" // ursprünglicher Typ vor der Umbenennung
	FViaProxy       = "via_proxy" // Name des Proxys, wenn client_ip dessen IP ist
)

const challengeDetail = "Missing Authorization header"

// challengeFilter erkennt in VictoriaLogs Einträge von vor der Umstellung,
// die noch als auth.failed gespeichert sind.
var challengeFilter = `(event:="auth.failed" details:"` + challengeDetail + `")`

// notChallenge schließt Challenges aus, alte wie neue.
var notChallenge = `NOT event:="` + EvAuthChallenge + `" NOT ` + challengeFilter

// IsAuthChallenge prüft, ob ein auth.failed nur die Aufforderung zur Anmeldung war.
func IsAuthChallenge(ev Event) bool {
	if ev[FEvent] != "auth.failed" {
		return false
	}
	return strings.Contains(strings.ToLower(ev["details"]), strings.ToLower(challengeDetail))
}

// Classifier ordnet Ereignisse beim Speichern und beim Lesen einheitlich ein.
type Classifier struct {
	proxies   map[string]bool
	proxyName string
}

func NewClassifier(proxyIPs []string, proxyName string) *Classifier {
	c := &Classifier{proxies: map[string]bool{}, proxyName: proxyName}
	for _, ip := range proxyIPs {
		if ip = strings.TrimSpace(ip); ip != "" {
			c.proxies[ip] = true
		}
	}
	if c.proxyName == "" {
		c.proxyName = "Proxy"
	}
	return c
}

// IsProxy meldet, ob die IP zum eingetragenen Reverse-Proxy gehört.
func (c *Classifier) IsProxy(ip string) bool { return c != nil && c.proxies[ip] }

// ProxyName ist der Anzeigename des Proxys, z. B. "Caddy".
func (c *Classifier) ProxyName() string {
	if c == nil {
		return "Proxy"
	}
	return c.proxyName
}

// Apply ändert das Ereignis an Ort und Stelle. Es ist idempotent.
func (c *Classifier) Apply(ev Event) {
	if IsAuthChallenge(ev) {
		ev[FOrigEvent] = ev[FEvent]
		ev[FEvent] = EvAuthChallenge
	}
	if ip := ev[FClientIP]; ip != "" && c.IsProxy(ip) {
		ev[FViaProxy] = c.ProxyName()
	}
}
