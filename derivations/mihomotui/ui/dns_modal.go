package ui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"mihomotui/api"
	"mihomotui/internal/termtext"
)

type dnsQueryMsg struct {
	RequestID requestID
	Domain    string
	QType     string
	Resp      *api.DNSQueryResp
	Err       error
}

type dnsQueryState struct {
	requests requestTracker
	open     bool
	editing  bool
	input    string
	qtype    string
	loading  bool
	lastHost string
	lastType string
	resp     *api.DNSQueryResp
	errText  string
}

func newDNSQueryState() dnsQueryState {
	return dnsQueryState{qtype: "A"}
}

func nextDNSQType(qtype string) string {
	switch strings.ToUpper(qtype) {
	case "A":
		return "AAAA"
	case "AAAA":
		return "HTTPS"
	case "HTTPS":
		return "TXT"
	default:
		return "A"
	}
}

func (d *dnsQueryState) startOpen() {
	d.open = true
	d.editing = true
	d.errText = ""
}

func (d *dnsQueryState) close() {
	d.open = false
	d.editing = false
	d.loading = false
}

func (d *dnsQueryState) handleResult(msg dnsQueryMsg) (string, bool) {
	if !d.requests.IsCurrent(msg.RequestID, "dns") {
		return "", false
	}
	d.loading = false
	d.lastHost = msg.Domain
	d.lastType = msg.QType
	if msg.Err != nil {
		d.resp = nil
		d.errText = termtext.SingleLine(msg.Err.Error())
		return "dns query failed: " + d.errText, true
	}
	d.errText = ""
	d.resp = msg.Resp
	return fmt.Sprintf("dns %s (%s): %d answers", termtext.SingleLine(msg.Domain), msg.QType, len(msg.Resp.Answer)), false
}

func (d *dnsQueryState) handlePaste(p tea.PasteMsg) {
	if d.open && d.editing {
		d.input += p.Content
	}
}

func (d *dnsQueryState) handleKey(ctx context.Context, cli *api.Client, k tea.KeyPressMsg) (tea.Cmd, string, bool) {
	if d.editing {
		switch k.Code {
		case tea.KeyEsc:
			d.close()
			return nil, "", false
		case tea.KeyTab:
			d.qtype = nextDNSQType(d.qtype)
			return nil, "dns type=" + d.qtype, false
		case tea.KeyEnter:
			raw := strings.TrimSpace(d.input)
			if raw == "" {
				return nil, "enter a domain to query", true
			}
			fields := strings.Fields(raw)
			domain := fields[0]
			qtype := d.qtype
			if len(fields) >= 2 {
				qtype = strings.ToUpper(fields[1])
				d.qtype = qtype
			}
			d.editing = false
			d.loading = true
			d.errText = ""
			id := d.requests.Begin("dns")
			return func() tea.Msg {
				reqCtx, cancel := context.WithTimeout(ctx, 2*reqTimeout)
				defer cancel()
				resp, err := cli.DNSQuery(reqCtx, domain, qtype)
				return dnsQueryMsg{RequestID: id, Domain: domain, QType: qtype, Resp: resp, Err: err}
			}, "querying DNS " + termtext.SingleLine(domain) + " (" + qtype + ")", false
		case tea.KeyBackspace:
			d.input = removeLastRune(d.input)
		default:
			d.input = appendKeyRunes(d.input, k)
		}
		return nil, "", false
	}

	switch k.String() {
	case "esc", "D":
		d.close()
	case "enter", "/":
		d.editing = true
	case "tab", "t":
		d.qtype = nextDNSQType(d.qtype)
		return nil, "dns type=" + d.qtype, false
	}
	return nil, "", false
}

func (d *dnsQueryState) render(width int) string {
	var b strings.Builder
	b.WriteString(renderTextLine(width,
		segment(stTitle, "DNS Query"),
		segment(stCyan, "  ["+d.qtype+"]"),
		segment(stMuted, "  (tab switch type, enter query, esc close)"),
	) + "\n\n")
	cursor := ""
	if d.editing {
		cursor = "█"
	}
	b.WriteString(renderTextLine(width,
		segment(stMuted, "Domain: "),
		segment(stBase, termtext.Truncate(d.input, width)),
		segment(stMark, cursor),
	) + "\n\n")
	if d.loading {
		b.WriteString(renderTextLine(width, segment(stMuted, "querying...")))
		return b.String()
	}
	if d.errText != "" {
		b.WriteString(renderTextLine(width, segment(stErr, "error: "+d.errText)))
		return b.String()
	}
	if d.resp == nil {
		b.WriteString(renderTextLine(width, segment(stMuted, "example: github.com  or  github.com AAAA")))
		return b.String()
	}
	b.WriteString(renderTextLine(width,
		segment(stMuted, "result: "),
		segment(stOK, termtext.SingleLine(d.lastHost)),
		segment(stMuted, " ("+d.lastType+")  status="+formatInt(d.resp.Status)),
	) + "\n")
	if len(d.resp.Answer) == 0 {
		b.WriteString(renderTextLine(width, segment(stWarn, "no records returned")))
		return b.String()
	}
	for _, ans := range d.resp.Answer {
		b.WriteString(renderTextLine(width,
			segment(stCyan, termtext.PadRight(dnsTypeName(ans.Type), 7)),
			segment(stBase, termtext.PadRight(termtext.SingleLine(ans.Data), 40)),
			segment(stMuted, fmt.Sprintf("ttl=%ds  %s", ans.TTL, termtext.SingleLine(ans.Name))),
		) + "\n")
	}
	return b.String()
}

func dnsTypeName(t int) string {
	switch t {
	case 1:
		return "A"
	case 2:
		return "NS"
	case 5:
		return "CNAME"
	case 16:
		return "TXT"
	case 28:
		return "AAAA"
	case 65:
		return "HTTPS"
	default:
		return formatInt(t)
	}
}
