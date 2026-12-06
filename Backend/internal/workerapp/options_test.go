package workerapp

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"pay-langgan/internal/config"
)

func testDefaults() Defaults {
	return Defaults{MaxOpenConns: 10, Settings: map[string]Settings{
		JobRenewal:   {Interval: time.Minute, Timeout: 30 * time.Second, Limit: 100},
		JobEmail:     {Interval: 5 * time.Second, Timeout: 4 * time.Minute, Limit: 20},
		JobPayments:  {Interval: time.Minute, Timeout: 2 * time.Minute, Limit: 50},
		JobPlatform:  {Interval: time.Minute, Timeout: 2 * time.Minute, Limit: 50},
		JobRetention: {Interval: 24 * time.Hour, Timeout: 30 * time.Minute, Limit: 500},
	}}
}

func TestParseJobs(t *testing.T) {
	cases := []struct {
		in   string
		want []string
		err  string
	}{
		{in: "", want: AllJobs},
		{in: "all", want: AllJobs},
		{in: "platform, email", want: []string{JobEmail, JobPlatform}},
		{in: "renewal", want: []string{JobRenewal}},
		{in: "payments,renewal,platform,email", want: []string{JobRenewal, JobEmail, JobPayments, JobPlatform}},
		{in: "retention", want: []string{JobRetention}},
		{in: "retention,payments,renewal,platform,email", want: AllJobs},
		{in: "emails", err: "unknown job"},
		{in: "email,", err: "unknown job"},
		{in: "email,email", err: "listed twice"},
	}
	for _, c := range cases {
		got, err := ParseJobs(c.in)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("ParseJobs(%q) error = %v, want %q", c.in, err, c.err)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("ParseJobs(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	// The default list must not be shared with callers.
	got, _ := ParseJobs("")
	got[0] = "changed"
	if AllJobs[0] != JobRenewal {
		t.Fatal("ParseJobs returned the package-level slice")
	}
}

func TestParseDefaultsRunEveryJobInLoop(t *testing.T) {
	opts, recovery, err := Parse(nil, Preset{}, testDefaults(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opts.Jobs, AllJobs) || opts.Once || recovery != nil || opts.MaxOpenConns != 10 {
		t.Fatalf("unexpected options %+v recovery=%v", opts, recovery)
	}
	if opts.Settings[JobPayments].Limit != 50 || opts.Settings[JobRenewal].Limit != 100 {
		t.Fatalf("defaults not applied: %+v", opts.Settings)
	}
}

func TestParseSingleJobOverrides(t *testing.T) {
	opts, _, err := Parse([]string{"-jobs=platform", "-interval=30s", "-timeout=1m", "-limit=7", "-once"}, Preset{}, testDefaults(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	got := opts.Settings[JobPlatform]
	if got != (Settings{Interval: 30 * time.Second, Timeout: time.Minute, Limit: 7}) || !opts.Once {
		t.Fatalf("overrides not applied: %+v once=%v", got, opts.Once)
	}
	if _, ok := opts.Settings[JobPayments]; ok {
		t.Fatal("settings of unselected jobs must not be kept")
	}
}

func TestParseRejectsInvalidCombinations(t *testing.T) {
	cases := map[string][]string{
		"override with several jobs":   {"-jobs=email,payments", "-limit=5"},
		"at with another job":          {"-jobs=renewal,email", "-at=2026-01-01T00:00:00Z"},
		"at with default jobs":         {"-at=2026-01-01T00:00:00Z"},
		"bad at":                       {"-jobs=renewal", "-at=yesterday"},
		"limit too large on email":     {"-jobs=email", "-limit=101"},
		"limit too large":              {"-jobs=payments", "-limit=1001"},
		"negative interval":            {"-jobs=payments", "-interval=-1s"},
		"pool too small for all jobs":  {"-max-conns=9"},
		"pool too large":               {"-max-conns=101"},
		"unknown job":                  {"-jobs=billing"},
		"positional argument":          {"-jobs=email", "extra"},
		"recovery flags not on worker": {"-retry-event=x"},
	}
	for name, args := range cases {
		if _, _, err := Parse(args, Preset{}, testDefaults(), io.Discard); err == nil {
			t.Errorf("%s: expected an error for %v", name, args)
		}
	}
}

func TestParseAtImpliesOnceForRenewal(t *testing.T) {
	opts, _, err := Parse([]string{"-jobs=renewal", "-at=2026-03-01T07:00:00+07:00"}, Preset{}, testDefaults(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !opts.Once || !opts.At.Equal(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)) || opts.At.Location() != time.UTC {
		t.Fatalf("-at not applied: %+v", opts)
	}
}

func TestParseSmallPoolIsEnoughForOneOffRuns(t *testing.T) {
	if _, _, err := Parse([]string{"-once", "-max-conns=2"}, Preset{}, testDefaults(), io.Discard); err != nil {
		t.Fatalf("one-off runs go one job at a time: %v", err)
	}
	if _, _, err := Parse([]string{"-jobs=email,payments", "-max-conns=4"}, Preset{}, testDefaults(), io.Discard); err != nil {
		t.Fatalf("two jobs need four connections: %v", err)
	}
}

func TestLegacyPresets(t *testing.T) {
	// cmd/billing: renewal only, always once, still accepts -at and -limit.
	opts, _, err := Parse([]string{"-at=2026-01-01T00:00:00Z", "-limit=10"}, Preset{Jobs: JobRenewal, Once: true}, testDefaults(), io.Discard)
	if err != nil || !opts.Once || opts.Settings[JobRenewal].Limit != 10 || !reflect.DeepEqual(opts.Jobs, []string{JobRenewal}) {
		t.Fatalf("billing preset: %+v %v", opts, err)
	}
	if _, _, err := Parse([]string{"-once"}, Preset{Jobs: JobRenewal, Once: true}, testDefaults(), io.Discard); err == nil {
		t.Fatal("billing preset has no -once flag (it is always once)")
	}
	// cmd/email-worker: -jobs is fixed.
	if _, _, err := Parse([]string{"-jobs=payments"}, Preset{Jobs: JobEmail}, testDefaults(), io.Discard); err == nil {
		t.Fatal("a preset job list must not be overridable")
	}
	// cmd/platform-worker keeps its flags.
	opts, _, err = Parse([]string{"-once", "-limit=20", "-interval=2m"}, Preset{Jobs: JobPlatform}, testDefaults(), io.Discard)
	if err != nil || !opts.Once || opts.Settings[JobPlatform] != (Settings{Interval: 2 * time.Minute, Timeout: 2 * time.Minute, Limit: 20}) {
		t.Fatalf("platform preset: %+v %v", opts, err)
	}
}

func TestPaymentsPresetAcceptsRecoveryFlags(t *testing.T) {
	preset := Preset{Jobs: JobPayments, Recovery: true}
	id := "0f8fad5b-d9cb-469f-a165-70867728950e"
	_, recovery, err := Parse([]string{"-retry-event=" + id, "-timeout=30s"}, preset, testDefaults(), io.Discard)
	if err != nil || !recovery.active() || recovery.RetryEvent != id || recovery.Timeout != 30*time.Second {
		t.Fatalf("recovery: %+v %v", recovery, err)
	}
	_, recovery, err = Parse([]string{"-once"}, preset, testDefaults(), io.Discard)
	if err != nil || recovery.active() {
		t.Fatalf("plain run must not be a recovery: %+v %v", recovery, err)
	}
	for _, args := range [][]string{
		{"-retry-event=not-an-id"},
		{"-retry-event=" + id, "-recover-checkout=" + id},
		{"-session-id=s1"},
		{"-request-id=r1"},
		{"-recover-autopay=" + id},
	} {
		if _, _, err := Parse(args, preset, testDefaults(), io.Discard); err == nil {
			t.Errorf("expected invalid recovery arguments for %v", args)
		}
	}
}

func TestDefaultsFromConfig(t *testing.T) {
	w := config.DefaultWorker
	w.MaxOpenConns = 12
	w.Payments.Limit = 0 // invalid: falls back to the default
	w.Email.Limit = 30
	d := DefaultsFrom(w)
	if d.MaxOpenConns != 12 || d.Settings[JobPayments].Limit != 50 || d.Settings[JobEmail].Limit != 30 ||
		d.Settings[JobRenewal] != (Settings{Interval: time.Minute, Timeout: 30 * time.Second, Limit: 100}) {
		t.Fatalf("defaults = %+v", d)
	}
	opts, _, err := Parse([]string{"-jobs=email", "-limit=40"}, Preset{}, d, io.Discard)
	if err != nil || opts.Settings[JobEmail].Limit != 40 {
		t.Fatalf("flag must override the environment: %+v %v", opts.Settings, err)
	}
}
