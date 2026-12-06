// Package workerapp is the single background worker process. One binary runs
// any subset of the jobs (renewal, email, payments, platform) on one database
// pool; the older per-job commands call it with a fixed job for one release.
package workerapp

import (
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
)

// Job names accepted by -jobs.
const (
	JobRenewal  = "renewal"
	JobEmail    = "email"
	JobPayments = "payments"
	JobPlatform = "platform"
	// JobRetention deletes old email bodies, deliveries and webhook rows.
	JobRetention = "retention"
)

// AllJobs lists every job in the order a one-off run executes them: invoices
// are created before emails are sent.
var AllJobs = []string{JobRenewal, JobEmail, JobPayments, JobPlatform, JobRetention}

// maxLimit is the largest batch limit each job accepts (as in config.Worker;
// for email it is per queue and pass).
var maxLimit = map[string]int{JobRenewal: 10000, JobEmail: 100, JobPayments: 1000, JobPlatform: 1000, JobRetention: 10000}

// ParseJobs turns a comma-separated -jobs value into job names in canonical
// order. An empty value or "all" selects every job; unknown or repeated names
// are errors so a typo never silently disables a job.
func ParseJobs(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" || value == "all" {
		return append([]string(nil), AllJobs...), nil
	}
	chosen := map[string]bool{}
	for _, part := range strings.Split(value, ",") {
		name := strings.TrimSpace(part)
		if _, known := maxLimit[name]; !known {
			return nil, fmt.Errorf("unknown job %q (choose from %s)", name, strings.Join(AllJobs, ","))
		}
		if chosen[name] {
			return nil, fmt.Errorf("job %q listed twice", name)
		}
		chosen[name] = true
	}
	var jobs []string
	for _, name := range AllJobs {
		if chosen[name] {
			jobs = append(jobs, name)
		}
	}
	return jobs, nil
}

// Settings tunes one job.
type Settings struct {
	Interval time.Duration
	Timeout  time.Duration
	Limit    int
}

// Defaults are the settings used when no flag overrides them (loaded from the
// environment by LoadDefaults).
type Defaults struct {
	Settings     map[string]Settings
	MaxOpenConns int
}

// Options is a parsed command line.
type Options struct {
	Jobs []string
	// Once runs each selected job a single time, one after another, and exits
	// with an error if any of them failed or reported failures.
	Once bool
	// At fixes the renewal cutoff (one-off renewal only); zero means now.
	At           time.Time
	MaxOpenConns int
	Settings     map[string]Settings
}

// Preset fixes parts of the command line for the legacy commands.
type Preset struct {
	Program string
	// Jobs, when set, is the only job list and -jobs is not accepted.
	Jobs string
	// Once makes every invocation a one-off run (cmd/billing).
	Once bool
	// Recovery also accepts the payment recovery flags (cmd/payments).
	Recovery bool
}

// minConnsPerJob is the smallest pool share of a running job: a lock-holding
// job keeps one connection for its advisory lock and needs another to work.
const minConnsPerJob = 2

// Parse reads args for preset. The returned recovery is non-nil only when the
// preset accepts recovery flags; check recovery.active() before running jobs.
func Parse(args []string, preset Preset, defaults Defaults, output io.Writer) (Options, *Recovery, error) {
	program := preset.Program
	if program == "" {
		program = "worker"
	}
	fs := flag.NewFlagSet(program, flag.ContinueOnError)
	fs.SetOutput(output)
	jobsFlag := preset.Jobs
	if preset.Jobs == "" {
		fs.StringVar(&jobsFlag, "jobs", "all", "comma-separated jobs to run: "+strings.Join(AllJobs, ",")+" or all")
	}
	once := preset.Once
	if !preset.Once {
		fs.BoolVar(&once, "once", false, "run each selected job once, then exit")
	}
	at := fs.String("at", "", "renewal cutoff in RFC3339 for a one-off renewal run (-jobs=renewal); writes invoices, not a dry run")
	maxConns := fs.Int("max-conns", defaults.MaxOpenConns, "maximum open database connections of the worker pool")
	interval := fs.Duration("interval", 0, "delay between runs (only with a single job)")
	timeout := fs.Duration("timeout", 0, "maximum duration of one run (only with a single job)")
	limit := fs.Int("limit", 0, "maximum items per run (only with a single job)")
	var recovery *Recovery
	if preset.Recovery {
		recovery = registerRecovery(fs)
	}
	if err := fs.Parse(args); err != nil {
		return Options{}, nil, err
	}
	if fs.NArg() > 0 {
		return Options{}, nil, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	jobs, err := ParseJobs(jobsFlag)
	if err != nil {
		return Options{}, nil, err
	}
	opts := Options{Jobs: jobs, Once: once, MaxOpenConns: *maxConns, Settings: map[string]Settings{}}
	for _, name := range jobs {
		opts.Settings[name] = defaults.Settings[name]
	}
	if *interval != 0 || *timeout != 0 || *limit != 0 {
		if len(jobs) != 1 {
			return Options{}, nil, fmt.Errorf("-interval, -timeout and -limit need exactly one job in -jobs")
		}
		s := opts.Settings[jobs[0]]
		if *interval != 0 {
			s.Interval = *interval
		}
		if *timeout != 0 {
			s.Timeout = *timeout
		}
		if *limit != 0 {
			s.Limit = *limit
		}
		opts.Settings[jobs[0]] = s
	}
	if *at != "" {
		if len(jobs) != 1 || jobs[0] != JobRenewal {
			return Options{}, nil, fmt.Errorf("-at is only for -jobs=renewal")
		}
		parsed, err := time.Parse(time.RFC3339Nano, *at)
		if err != nil {
			return Options{}, nil, fmt.Errorf("invalid -at: %w", err)
		}
		opts.At, opts.Once = parsed.UTC(), true
	}
	if recovery != nil {
		if *timeout != 0 {
			recovery.Timeout = *timeout
		}
		if err := recovery.validate(); err != nil {
			return Options{}, nil, err
		}
	}
	return opts, recovery, opts.Validate()
}

// Validate checks the settings of every selected job and the pool size.
func (o Options) Validate() error {
	if len(o.Jobs) == 0 {
		return fmt.Errorf("no job selected")
	}
	for _, name := range o.Jobs {
		s := o.Settings[name]
		if s.Interval <= 0 || s.Timeout <= 0 {
			return fmt.Errorf("job %s: interval and timeout must be positive", name)
		}
		if max := maxLimit[name]; s.Limit < 1 || s.Limit > max {
			return fmt.Errorf("job %s: limit must be 1..%d", name, max)
		}
	}
	need := minConnsPerJob * len(o.Jobs)
	if o.Once {
		need = minConnsPerJob
	}
	if o.MaxOpenConns < need || o.MaxOpenConns > 100 {
		return fmt.Errorf("max open connections must be %d..100 for %d job(s)", need, len(o.Jobs))
	}
	return nil
}
