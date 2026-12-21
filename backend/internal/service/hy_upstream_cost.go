package service

import (
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Only a hostname is stored. Compare origins before applying a probe to
// another protocol so a different upstream cannot inherit its pricing.
var costHostname = regexp.MustCompile(`^[a-z0-9-]+(?:[.][a-z0-9-]+)*$`)

func costOrigin(raw string) (string, string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if !costHostname.MatchString(host) {
		return "", ""
	}
	port := u.Port()
	if (u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443") {
		port = ""
	}
	return host, u.Scheme + "://" + host + ":" + port
}

// CostRoute returns only the reportable domain and whether the billing
// declaration for the account covers this protocol.
func (a *Account) CostRoute(protocol string) (string, bool) {
	if a == nil {
		return "", false
	}
	base := a.GetCredential("base_url")
	if strings.TrimSpace(a.GetCredential("api_protocol")) != APIProtocolAdaptive {
		host, _ := costOrigin(base)
		return host, host != ""
	}
	if protocol == "" || !a.RoutesProtocolByInbound() {
		return "", false
	}
	host, origin := costOrigin(a.GetCNProtocolBaseURL(protocol))
	_, probe := costOrigin(a.GetCNProtocolBaseURL(APIProtocolChatCompletions))
	return host, host != "" && origin == probe
}

// CostDeclaration contains the effective rates on each side of the peak window.
type CostDeclaration struct {
	location *time.Location
	Base     float64 `json:"base_rate"`
	Peak     float64 `json:"peak_rate"`
	Zone     string  `json:"zone"`
	Start    int     `json:"start_min"`
	End      int     `json:"end_min"`
}

func costRate(rate float64) float64 {
	if !(rate > 0 && rate <= upstreamBillingRateSyncMaxMultiplier) {
		return 0
	}
	return math.Round(rate*1e9) / 1e9
}

// CostDeclarationAt validates freshness at capture time (or report time for
// legacy data). Never accept the last known value of a failed probe.
func (a *Account) CostDeclarationAt(at time.Time) CostDeclaration {
	if !isUpstreamBillingProbeAccount(a) {
		return CostDeclaration{}
	}
	s := decodeUpstreamBillingProbeSnapshot(a.Extra)
	if s == nil || s.Status != UpstreamBillingProbeStatusOK || s.ReceivedAt == nil || s.ReceivedAt.IsZero() ||
		s.FreshUntil == nil || at.Before(*s.ReceivedAt) || !at.Before(*s.FreshUntil) ||
		s.Data["billing_scope"] != "token" {
		return CostDeclaration{}
	}
	base, ok := s.Data["resolved_rate_multiplier"].(float64)
	enabled, valid := s.Data["peak_rate_enabled"].(bool)
	if !ok || !valid || costRate(base) == 0 {
		return CostDeclaration{}
	}
	d := CostDeclaration{Base: costRate(base)}
	if enabled {
		start, _ := s.Data["peak_start"].(string)
		end, _ := s.Data["peak_end"].(string)
		d.Zone, _ = s.Data["timezone"].(string)
		multiplier, _ := s.Data["peak_rate_multiplier"].(float64)
		d.Peak = costRate(base * multiplier)
		var startOK, endOK bool
		d.Start, startOK = parseMinutes(start)
		d.End, endOK = parseMinutes(end)
		if !startOK || !endOK || d.Start >= d.End || d.Zone == "" || d.Zone == "Local" || d.Peak == 0 {
			return CostDeclaration{}
		}
		loc, err := time.LoadLocation(d.Zone)
		if err != nil {
			return CostDeclaration{}
		}
		d.location = loc
	}
	return d
}

func captureUpstreamCost(log *UsageLog, a *Account, at time.Time) {
	protocol := ""
	if log.UpstreamEndpoint != nil {
		switch *log.UpstreamEndpoint {
		case "/v1/messages", "/messages":
			protocol = APIProtocolAnthropic
		case "/v1/responses", "/responses", "/v1/responses/compact", "/responses/compact":
			protocol = APIProtocolResponses
		case "/v1/chat/completions", "/chat/completions":
			protocol = APIProtocolChatCompletions
		}
	}
	host, covered := a.CostRoute(protocol)
	log.HyUpstreamHost, log.HyDeclaredRate = host, 0
	if !covered || log.BillingMode == nil || *log.BillingMode != string(BillingModeToken) {
		return
	}
	d := a.CostDeclarationAt(at)
	if d.location != nil {
		local := at.In(d.location)
		minute := local.Hour()*60 + local.Minute()
		if minute >= d.Start && minute < d.End {
			log.HyDeclaredRate = d.Peak
			return
		}
	}
	log.HyDeclaredRate = d.Base
}
