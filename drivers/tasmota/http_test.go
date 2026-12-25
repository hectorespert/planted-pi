package tasmota

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/reef-pi/reef-pi/hal"
)

func TestHttpDriver_AsDigitalOut(t *testing.T) {

	address := os.Getenv("TASMOTA_TEST_ADDRESS")

	if len(address) == 0 {
		address = "192.168.1.46"
	}

	f := HttpDriverFactory()

	params := map[string]interface{}{
		"Address": address,
		"Output":  "2",
	}

	d, err := f.NewDriver(params, nil)
	if err != nil {
		t.Fatal(err)
	}

	meta := d.Metadata()
	if len(meta.Capabilities) != 2 {
		t.Error("Expected 1 capabilities, found:", len(meta.Capabilities))
	}

	o, ok := d.(hal.DigitalOutputDriver)
	if !ok {
		t.Error("Failed to type driver to Digital output driver")
	}

	if len(o.DigitalOutputPins()) != 1 {
		t.Error("Expected a single digital output pwm pin, found:", len(o.DigitalOutputPins()))
	}

	p, err := o.DigitalOutputPin(0)
	if err != nil || p == nil {
		t.Error("Expected a digital output pin")
	}

	if p.Name() != "Tasmota" {
		t.Error("Expected Tasmota name, found: ", p.Name())
	}

	if p.Number() != 0 {
		t.Error("Expected number 0, found: ", p.Number())
	}

	testRealDevice := os.Getenv("TASMOTA_TEST_REAL_DEVICE")

	if testRealDevice == "True" {

		err = p.Write(true)
		if err != nil {
			t.Error("Expected write true inn the digital output, error: ", err.Error())
		}

		if !p.LastState() {
			t.Error("Expected last state is true")
		}

		err = p.Write(false)
		if err != nil {
			t.Error("Expected write false inn the digital output, error: ", err.Error())
		}

		if p.LastState() {
			t.Error("Expected last state is false")
		}
	}

}

func TestHttpDriver_AsPWMDriver(t *testing.T) {

	address := os.Getenv("TASMOTA_TEST_ADDRESS")

	if len(address) == 0 {
		address = "192.168.1.46"
	}

	f := HttpDriverFactory()

	params := map[string]interface{}{
		"Address": address,
		"Output":  "0",
	}

	d, err := f.NewDriver(params, nil)
	if err != nil {
		t.Fatal(err)
	}

	meta := d.Metadata()
	if len(meta.Capabilities) != 2 {
		t.Error("Expected 1 capabilities, found:", len(meta.Capabilities))
	}

	pwm, ok := d.(hal.PWMDriver)
	if !ok {
		t.Error("Failed to type driver to PWM driver")
	}

	if len(pwm.PWMChannels()) != 1 {
		t.Error("Expected a single pwm channel, found:", len(pwm.PWMChannels()))
	}

	p, err := pwm.PWMChannel(0)
	if err != nil {
		t.Error("Expected a pwm pin")
	}

	if p.Name() != "Tasmota" {
		t.Error("Expected Tasmota name, found: ", p.Name())
	}

	if p.Number() != 0 {
		t.Error("Expected number 0, found: ", p.Number())
	}

	testRealDevice := os.Getenv("TASMOTA_TEST_REAL_DEVICE")

	if testRealDevice == "True" {

		err = p.Set(100)
		if err != nil {
			t.Error("Expected to set 100 in the pwm output, error: ", err.Error())
		}

		if !p.LastState() {
			t.Error("Expected last state is true")
		}

		err = p.Set(0)
		if err != nil {
			t.Error("Expected to set 0 in the pwm output, error: ", err.Error())
		}

		if p.LastState() {
			t.Error("Expected last state is false")
		}
	}

}

func TestHttpDriver_FactoryValidateParameters(t *testing.T) {

	f := HttpDriverFactory()

	params := map[string]interface{}{
		"Address": "192.168.1.46",
	}

	_, err := f.NewDriver(params, nil)
	if err != nil {
		t.Fatal(err)
	}

	params = map[string]interface{}{
		"Address": "",
	}

	_, err = f.NewDriver(params, nil)
	if err == nil {
		t.Fatal("Expected error")
	}

	params = map[string]interface{}{
		"Address": 1,
	}

	_, err = f.NewDriver(params, nil)
	if err == nil {
		t.Fatal("Expected error")
	}

	params = map[string]interface{}{
		"Address": nil,
	}

	_, err = f.NewDriver(params, nil)
	if err == nil {
		t.Fatal("Expected error")
	}

}

// fakeTasmota is an httptest server that records the Tasmota commands it
// receives and answers with a canned status code and body.
type fakeTasmota struct {
	srv *httptest.Server

	mu       sync.Mutex
	commands []string
	status   int
	body     string
}

func newFakeTasmota(t *testing.T) *fakeTasmota {
	t.Helper()
	f := &fakeTasmota{status: http.StatusOK, body: "{}"}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/cm" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		f.mu.Lock()
		f.commands = append(f.commands, r.URL.Query().Get("cmnd"))
		status, body := f.status, f.body
		f.mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTasmota) address() string {
	return strings.TrimPrefix(f.srv.URL, "http://")
}

func (f *fakeTasmota) respond(status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.body = status, body
}

func (f *fakeTasmota) lastCommand(t *testing.T) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.commands) == 0 {
		t.Fatal("no command received")
	}
	return f.commands[len(f.commands)-1]
}

func newTestDriver(t *testing.T, address string, output interface{}) *httpDriver {
	t.Helper()
	d, err := HttpDriverFactory().NewDriver(map[string]interface{}{
		"Address": address,
		"Output":  output,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return d.(*httpDriver)
}

func TestHttpDriver_WriteSendsPowerCommand(t *testing.T) {
	fake := newFakeTasmota(t)
	d := newTestDriver(t, fake.address(), 2)

	cases := []struct {
		value bool
		want  string
	}{
		{true, "Power2 true"},
		{false, "Power2 false"},
	}
	for _, c := range cases {
		if err := d.Write(c.value); err != nil {
			t.Fatalf("Write(%t): %v", c.value, err)
		}
		if got := fake.lastCommand(t); got != c.want {
			t.Errorf("Write(%t) sent %q, want %q", c.value, got, c.want)
		}
	}
}

func TestHttpDriver_WriteReportsHTTPError(t *testing.T) {
	fake := newFakeTasmota(t)
	fake.respond(http.StatusInternalServerError, "boom")
	d := newTestDriver(t, fake.address(), 1)

	err := d.Write(true)
	if err == nil {
		t.Fatal("expected an error for HTTP 500")
	}
	if !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("error should carry status and body, got: %v", err)
	}
}

func TestHttpDriver_SetSendsDimmerCommand(t *testing.T) {
	fake := newFakeTasmota(t)
	d := newTestDriver(t, fake.address(), 0)

	cases := []struct {
		value float64
		want  string
	}{
		{0, "Dimmer 0"},
		{42.4, "Dimmer 42"},
		{100, "Dimmer 100"},
	}
	for _, c := range cases {
		if err := d.Set(c.value); err != nil {
			t.Fatalf("Set(%v): %v", c.value, err)
		}
		if got := fake.lastCommand(t); got != c.want {
			t.Errorf("Set(%v) sent %q, want %q", c.value, got, c.want)
		}
	}
}

func TestHttpDriver_SetReportsHTTPError(t *testing.T) {
	fake := newFakeTasmota(t)
	fake.respond(http.StatusUnauthorized, "denied")
	d := newTestDriver(t, fake.address(), 0)

	err := d.Set(50)
	if err == nil {
		t.Fatal("expected an error for HTTP 401")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "denied") {
		t.Errorf("error should carry status and body, got: %v", err)
	}
}

func TestHttpDriver_LastState(t *testing.T) {
	cases := []struct {
		name   string
		output int
		status int
		body   string
		want   bool
	}{
		{"indexed on", 2, http.StatusOK, `{"POWER2":"ON"}`, true},
		{"indexed off", 2, http.StatusOK, `{"POWER2":"OFF"}`, false},
		{"single relay on", 1, http.StatusOK, `{"POWER":"ON"}`, true},
		{"single relay off", 1, http.StatusOK, `{"POWER":"OFF"}`, false},
		{"other relay on", 2, http.StatusOK, `{"POWER1":"ON"}`, false},
		{"http error", 1, http.StatusInternalServerError, `{"POWER":"ON"}`, false},
		{"invalid json", 1, http.StatusOK, `not json`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := newFakeTasmota(t)
			fake.respond(c.status, c.body)
			d := newTestDriver(t, fake.address(), c.output)

			if got := d.LastState(); got != c.want {
				t.Errorf("LastState() = %t, want %t", got, c.want)
			}
			wantCmd := fmt.Sprintf("Power%d", c.output)
			if got := fake.lastCommand(t); got != wantCmd {
				t.Errorf("LastState sent %q, want %q", got, wantCmd)
			}
		})
	}
}

func TestHttpDriver_UnreachableDevice(t *testing.T) {
	fake := newFakeTasmota(t)
	address := fake.address()
	fake.srv.Close()
	d := newTestDriver(t, address, 1)

	if err := d.Write(true); err == nil {
		t.Error("Write: expected an error for an unreachable device")
	}
	if err := d.Set(10); err == nil {
		t.Error("Set: expected an error for an unreachable device")
	}
	if d.LastState() {
		t.Error("LastState: expected false for an unreachable device")
	}
}

func TestHttpDriver_PinsExposeSameDriver(t *testing.T) {
	d := newTestDriver(t, "127.0.0.1:1", 1)

	for _, capability := range []hal.Capability{hal.DigitalOutput, hal.PWM} {
		pins, err := d.Pins(capability)
		if err != nil {
			t.Fatalf("Pins(%s): %v", capability, err)
		}
		if len(pins) != 1 {
			t.Fatalf("Pins(%s) returned %d pins, want 1", capability, len(pins))
		}
	}
	if _, err := d.Pins(hal.AnalogInput); err == nil {
		t.Error("Pins(AnalogInput): expected an unsupported capability error")
	}
}

// trackedBody records whether the driver closed a response body.
type trackedBody struct {
	io.ReadCloser
	mu     *sync.Mutex
	closed bool
}

func (b *trackedBody) Close() error {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	return b.ReadCloser.Close()
}

// bodyTracker wraps every response body so a test can check that each one
// was closed.
type bodyTracker struct {
	next   http.RoundTripper
	mu     sync.Mutex
	bodies []*trackedBody
}

func (bt *bodyTracker) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := bt.next.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	body := &trackedBody{ReadCloser: resp.Body, mu: &bt.mu}
	bt.mu.Lock()
	bt.bodies = append(bt.bodies, body)
	bt.mu.Unlock()
	resp.Body = body
	return resp, nil
}

func (bt *bodyTracker) unclosed() (total, open int) {
	bt.mu.Lock()
	defer bt.mu.Unlock()
	for _, b := range bt.bodies {
		if !b.closed {
			open++
		}
	}
	return len(bt.bodies), open
}

// trackBodies installs a bodyTracker as http.DefaultTransport, which the
// driver's http.Client uses, for the rest of the test.
func trackBodies(t *testing.T) *bodyTracker {
	t.Helper()
	orig := http.DefaultTransport
	bt := &bodyTracker{next: orig}
	http.DefaultTransport = bt
	t.Cleanup(func() { http.DefaultTransport = orig })
	return bt
}

func TestHttpDriver_ClosesResponseBodies(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		call   func(d *httpDriver)
	}{
		{"Write ok", http.StatusOK, `{"POWER1":"ON"}`, func(d *httpDriver) { _ = d.Write(true) }},
		{"Write http error", http.StatusInternalServerError, "boom", func(d *httpDriver) { _ = d.Write(true) }},
		{"Set ok", http.StatusOK, `{"Dimmer":50}`, func(d *httpDriver) { _ = d.Set(50) }},
		{"Set http error", http.StatusInternalServerError, "boom", func(d *httpDriver) { _ = d.Set(50) }},
		{"LastState ok", http.StatusOK, `{"POWER1":"ON"}`, func(d *httpDriver) { d.LastState() }},
		{"LastState http error", http.StatusInternalServerError, "boom", func(d *httpDriver) { d.LastState() }},
		{"LastState invalid json", http.StatusOK, "not json", func(d *httpDriver) { d.LastState() }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := newFakeTasmota(t)
			fake.respond(c.status, c.body)
			d := newTestDriver(t, fake.address(), 1)
			bt := trackBodies(t)

			c.call(d)

			total, open := bt.unclosed()
			if total != 1 {
				t.Fatalf("expected 1 response, got %d", total)
			}
			if open != 0 {
				t.Errorf("response body was not closed")
			}
		})
	}
}
