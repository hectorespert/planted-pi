package daemon

import (
	"log"
	"strings"
	"time"

	sd "github.com/coreos/go-systemd/v22/daemon"

	"github.com/reef-pi/reef-pi/controller/liveness"
)

// notifyFunc sends a state to systemd. It reports false, without an error,
// when reef-pi does not run under systemd's notify protocol.
type notifyFunc func(state string) (bool, error)

func sdNotify(state string) (bool, error) { return sd.SdNotify(false, state) }

// systemdWatchdog pings systemd's service watchdog while no control loop has
// stalled. When a loop stalls the pings stop, and systemd restarts reef-pi
// once WatchdogSec passes without one.
type systemdWatchdog struct {
	notify   notifyFunc
	interval time.Duration
	stalled  func() []string
	quit     chan struct{}
	done     chan struct{}
	reported string
}

func newSystemdWatchdog(notify notifyFunc, timeout time.Duration, stalled func() []string) *systemdWatchdog {
	return &systemdWatchdog{
		notify: notify,
		// systemd recommends pinging at half the timeout.
		interval: timeout / 2,
		stalled:  stalled,
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
	}
}

func (w *systemdWatchdog) run() {
	defer close(w.done)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	w.ping()
	for {
		select {
		case <-ticker.C:
			w.ping()
		case <-w.quit:
			return
		}
	}
}

func (w *systemdWatchdog) ping() {
	if stalled := w.stalled(); len(stalled) > 0 {
		msg := strings.Join(stalled, ", ")
		// Log each new set of stalled loops once, not on every tick.
		if msg != w.reported {
			log.Println("ERROR: watchdog: control loops stalled, withholding systemd watchdog ping:", msg)
			w.reported = msg
		}
		return
	}
	if w.reported != "" {
		log.Println("watchdog: control loops recovered:", w.reported)
		w.reported = ""
	}
	if _, err := w.notify(sd.SdNotifyWatchdog); err != nil {
		log.Println("ERROR: watchdog: failed to ping systemd:", err)
	}
}

func (w *systemdWatchdog) stop() {
	close(w.quit)
	<-w.done
}

// NotifyReady tells systemd that reef-pi has started. If the unit sets
// WatchdogSec, it also starts pinging the watchdog. Outside systemd both are
// no-ops.
func (r *ReefPi) NotifyReady() {
	if r.notify == nil {
		return
	}
	if _, err := r.notify(sd.SdNotifyReady); err != nil {
		log.Println("ERROR: failed to notify systemd of readiness:", err)
	}
	timeout, err := r.watchdogTimeout()
	if err != nil {
		log.Println("ERROR: watchdog: invalid systemd watchdog settings:", err)
		return
	}
	if timeout <= 0 {
		return
	}
	r.watchdog = newSystemdWatchdog(r.notify, timeout, liveness.Default.Stalled)
	log.Println("watchdog: pinging systemd every", r.watchdog.interval)
	go r.watchdog.run()
}

// notifyStopping tells systemd that reef-pi is shutting down and stops the
// watchdog pings.
func (r *ReefPi) notifyStopping() {
	if r.notify == nil {
		return
	}
	if _, err := r.notify(sd.SdNotifyStopping); err != nil {
		log.Println("ERROR: failed to notify systemd of shutdown:", err)
	}
	if r.watchdog != nil {
		r.watchdog.stop()
		r.watchdog = nil
	}
}
