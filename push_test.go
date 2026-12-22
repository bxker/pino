package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// phone is the browser's side of RFC 8291.
type phone struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newPhone(t *testing.T) phone {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	return phone{k, auth}
}

func (ph phone) p256dh() string { return b64(ph.key.PublicKey().Bytes()) }

func (ph phone) open(t *testing.T, b []byte) string {
	t.Helper()
	salt, server, sealed := b[:16], b[21:21+int(b[20])], b[21+int(b[20]):]
	pub, err := ecdh.P256().NewPublicKey(server)
	if err != nil {
		t.Fatal(err)
	}
	shared, _ := ph.key.ECDH(pub)
	prk := mac(salt, mac(mac(ph.auth, shared), []byte("WebPush: info\x00"), ph.key.PublicKey().Bytes(), server, []byte{1}))
	block, _ := aes.NewCipher(mac(prk, []byte("Content-Encoding: aes128gcm\x00\x01"))[:16])
	gcm, _ := cipher.NewGCM(block)
	out, err := gcm.Open(nil, mac(prk, []byte("Content-Encoding: nonce\x00\x01"))[:12], sealed, nil)
	if err != nil {
		t.Fatal(err)
	}
	if out[len(out)-1] != 2 {
		t.Error("no last-record marker")
	}
	return string(out[:len(out)-1])
}

// The example in RFC 8291, appendix A, pins the key derivation to the standard rather
// than to this file's own idea of it.
func TestDecryptsTheStandardsExample(t *testing.T) {
	k, err := ecdh.P256().NewPrivateKey(unb64("q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"))
	if err != nil {
		t.Fatal(err)
	}
	ph := phone{k, unb64("BTBZMqHH6r4Tts7J_aSIgg")}
	got := ph.open(t, unb64("DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"))
	if got != "When I grow up, I want to be a watermelon" {
		t.Errorf("%q", got)
	}
}

func TestEndpoints(t *testing.T) {
	for _, s := range []string{"https://web.push.apple.com/QGx1", "https://fcm.googleapis.com/fcm/send/abc", "https://updates.push.services.mozilla.com/wpush/v2/x", "https://wns2-par02p.notify.windows.com/w/?token=x"} {
		if !okEndpoint(s) {
			t.Error("refused", s)
		}
	}
	for _, s := range []string{"http://web.push.apple.com/x", "https://evil.example/x", "https://push.apple.com.evil.example/x", "https://evilpush.apple.com/x", "https://web.push.apple.com:8443/x", "https://web.push.apple.com@evil.example/x", "https://192.168.1.1/x", "nonsense", ""} {
		if okEndpoint(s) {
			t.Error("accepted", s)
		}
	}
}

// outbox stands in for the push services.
type outbox struct {
	mu     sync.Mutex
	status int
	sent   []sentPush
}

type sentPush struct {
	req  *http.Request
	body []byte
}

func (o *outbox) RoundTrip(r *http.Request) (*http.Response, error) {
	b, _ := io.ReadAll(r.Body)
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sent = append(o.sent, sentPush{r, b})
	return &http.Response{StatusCode: o.status, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
}

// take returns what was sent since the last call, as "device: title / body".
func (o *outbox) take(t *testing.T, phones map[string]phone) []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []string
	for _, s := range o.sent {
		name := strings.TrimPrefix(s.req.URL.Path, "/")
		var m message
		if err := json.Unmarshal([]byte(phones[name].open(t, s.body)), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, name+": "+m.Title+" / "+m.Body)
	}
	o.sent = nil
	return out
}

func pushSetup(t *testing.T) (*fixture, *outbox, map[string]phone) {
	f := setup(t)
	o := &outbox{status: 201}
	f.push.client.Transport = o
	phones := map[string]phone{}
	f.want(200, f.do("POST", f.api("claim"), appJSON, `{"person":"ana"}`))
	cookies := map[string]string{"ana": f.cookie, "ben": f.join("ben@example.com", "ben")}
	for _, name := range []string{"ana", "ben"} {
		ph := newPhone(t)
		phones[name] = ph
		s := subscription{Endpoint: "https://web.push.apple.com/" + name}
		s.Keys.P256dh, s.Keys.Auth = ph.p256dh(), b64(ph.auth)
		by, _ := f.accounts.who(strings.TrimPrefix(cookies[name], "__Host-pino="))
		if !f.push.subscribe(s, by, prefs{true, true}) {
			t.Fatal("not subscribed")
		}
	}
	return f, o, phones
}

func equal(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n--\n") != strings.Join(want, "\n--\n") {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestRemindersReachTheRightDevicesOnce(t *testing.T) {
	inZone(t, "America/New_York")
	f, o, phones := pushSetup(t)
	f.do("PUT", f.api("doc?path=items/e"), appJSON, `{"type":"event","title":"Dentist","date":"2027-01-04","start":"15:00","alert":"30","where":"Main St","who":["ana"]}`)
	f.do("PUT", f.api("doc?path=items/t"), appJSON, `{"type":"task","title":"Call plumber","due":"2027-01-04","who":["ben"]}`)
	f.do("PUT", f.api("doc?path=items/u"), appJSON, `{"type":"task","title":"Bins","due":"2027-01-04","who":[]}`)
	tick := func(clock string) []string {
		f.push.tick(context.Background(), moment(t, "2027-01-04", clock))
		return o.take(t, phones)
	}
	equal(t, tick("07:59"))
	equal(t, tick("08:00"), "ana: Today / Bins", "ben: Today: 2 things / Call plumber\nBins")
	equal(t, tick("08:00"))
	equal(t, tick("14:29"))
	equal(t, tick("14:30"), "ana: Dentist / At 3pm · Main St")
	f.push.st.LastRun = 0 // as if the state were lost: what was sent is still known
	equal(t, tick("14:31"))
}

func TestRequestToThePushService(t *testing.T) {
	f, o, phones := pushSetup(t)
	f.want(200, f.do("POST", "/api/push/test", appJSON, `{"endpoint":"https://web.push.apple.com/ana"}`))
	h := o.sent[0].req.Header
	if h.Get("Urgency") != "high" || h.Get("TTL") != "86400" || h.Get("Content-Encoding") != "aes128gcm" || h.Get("Topic") != "test" {
		t.Error(h)
	}
	v, ok := strings.CutPrefix(h.Get("Authorization"), "vapid t=")
	jwt, key, ok2 := strings.Cut(v, ", k=")
	if !ok || !ok2 || key != f.push.publicKey {
		t.Fatal("authorization:", h.Get("Authorization"))
	}
	parts := strings.Split(jwt, ".")
	sig, sum := unb64(parts[2]), sha256.Sum256([]byte(parts[0]+"."+parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(&f.push.key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("token signature doesn't verify")
	}
	if !bytes.Contains(unb64(parts[1]), []byte(`"aud":"https://web.push.apple.com"`)) {
		t.Error("audience:", string(unb64(parts[1])))
	}
	equal(t, o.take(t, phones), "ana: Pino / Notifications are on for this device.")

	o.status = 410
	f.want(502, f.do("POST", "/api/push/test", appJSON, `{"endpoint":"https://web.push.apple.com/ana"}`))
	if _, still := f.push.find("https://web.push.apple.com/ana"); still {
		t.Error("a gone subscription is still kept")
	}
}

func TestChangesByOthers(t *testing.T) {
	f, o, phones := pushSetup(t)
	f.push.gather = 50 * time.Millisecond
	f.do("PUT", f.api("doc?path=home/settings"), appJSON, `{"people":[{"id":"ana","name":"Ana"},{"id":"ben","name":"Ben"}]}`)
	log := f.api("doc?path=log/2027-01-04_ana")
	first := `{"t":1,"a":"added","k":"item","id":"x","title":"Milk"}`
	f.do("PUT", log, appJSON, `{"who":"ana","entries":[`+first+`]}`)
	f.do("PUT", log, appJSON, `{"who":"ana","entries":[`+first+`,{"t":2,"a":"edited","k":"item","id":"x","title":"Milk"},{"t":3,"a":"paid","k":"bill","id":"b","title":"Water","d":"$42.50"},{"t":4,"a":"completed","k":"task","id":"t","title":"Mow"}]}`)
	time.Sleep(400 * time.Millisecond)
	equal(t, o.take(t, phones), "ben: Ana / Added Milk\nPaid Water · $42.50\nFinished Mow")
}
