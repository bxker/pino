package push

import (
	"context"
	"crypto/ecdsa"
	"net/http"
	"time"
)

// What the tests need besides what the other packages use.

type Message = message

var (
	Mac        = mac
	OkEndpoint = okEndpoint
)

func (p *Service) Key() *ecdsa.PublicKey                  { return &p.key.PublicKey }
func (p *Service) SetTransport(t http.RoundTripper)       { p.client.Transport = t }
func (p *Service) SetGather(d time.Duration)              { p.gather = d }
func (p *Service) SetLater(d time.Duration)               { p.later = d }
func (p *Service) Tick(ctx context.Context, at time.Time) { p.tick(ctx, at) }
func (p *Service) State() (lastRun int64, sent int)       { return p.st.LastRun, len(p.st.Sent) }

// Forget loses when reminders last ran and, with sent, which ones went out.
func (p *Service) Forget(sent bool) {
	p.st.LastRun = 0
	if sent {
		p.st.Sent = map[string]int64{}
	}
}
