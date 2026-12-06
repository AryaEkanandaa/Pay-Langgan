package config

import (
	"fmt"
	"os"
	"time"
)

// WorkerJob tunes one job of cmd/worker.
type WorkerJob struct {
	// Interval is the wait after a run before the next one starts.
	Interval time.Duration
	// Timeout bounds one run.
	Timeout time.Duration
	// Limit is the most items one run handles (for email: per queue).
	Limit int
}

// Worker holds the settings of cmd/worker, read from WORKER_<JOB>_INTERVAL,
// WORKER_<JOB>_TIMEOUT and WORKER_<JOB>_LIMIT (JOB = RENEWAL, EMAIL,
// PAYMENTS, PLATFORM, RETENTION) and WORKER_DB_MAX_OPEN_CONNS. Invalid values are kept
// as invalidSetting so ValidateWorker can report them; use Effective.
type Worker struct {
	MaxOpenConns int
	Renewal      WorkerJob
	Email        WorkerJob
	Payments     WorkerJob
	Platform     WorkerJob
	// Retention deletes old data once a day; Limit is the batch size.
	Retention WorkerJob
	// legacyBilling lists the BILLING_* variables that were used because the
	// matching WORKER_RENEWAL_* variable is unset.
	legacyBilling []string
}

// DefaultWorker are used for unset or (outside production) invalid values.
var DefaultWorker = Worker{
	MaxOpenConns: 10,
	Renewal:      WorkerJob{Interval: time.Minute, Timeout: 30 * time.Second, Limit: 100},
	Email:        WorkerJob{Interval: 5 * time.Second, Timeout: 4 * time.Minute, Limit: 20},
	Payments:     WorkerJob{Interval: time.Minute, Timeout: 2 * time.Minute, Limit: 50},
	Platform:     WorkerJob{Interval: time.Minute, Timeout: 2 * time.Minute, Limit: 50},
	Retention:    WorkerJob{Interval: 24 * time.Hour, Timeout: 30 * time.Minute, Limit: 500},
}

// workerJobBounds are the accepted ranges of each job's settings.
var workerJobBounds = []struct {
	env      string
	get      func(*Worker) *WorkerJob
	maxLimit int
	// minInterval guards against a job hammering the database or a provider.
	minInterval time.Duration
}{
	{"RENEWAL", func(w *Worker) *WorkerJob { return &w.Renewal }, 10000, time.Second},
	{"EMAIL", func(w *Worker) *WorkerJob { return &w.Email }, 100, time.Second},
	{"PAYMENTS", func(w *Worker) *WorkerJob { return &w.Payments }, 1000, 5 * time.Second},
	{"PLATFORM", func(w *Worker) *WorkerJob { return &w.Platform }, 1000, 5 * time.Second},
	{"RETENTION", func(w *Worker) *WorkerJob { return &w.Retention }, 10000, time.Minute},
}

// maxWorkerTimeout keeps a hung run from blocking a job for hours.
const maxWorkerTimeout = time.Hour

func loadWorker() Worker {
	w := Worker{MaxOpenConns: strictInt("WORKER_DB_MAX_OPEN_CONNS", DefaultWorker.MaxOpenConns)}
	d := DefaultWorker
	for _, b := range workerJobBounds {
		def := *b.get(&d)
		*b.get(&w) = WorkerJob{
			Interval: strictDuration("WORKER_"+b.env+"_INTERVAL", def.Interval),
			Timeout:  strictDuration("WORKER_"+b.env+"_TIMEOUT", def.Timeout),
			Limit:    strictInt("WORKER_"+b.env+"_LIMIT", def.Limit),
		}
	}
	// BILLING_* configured the renewal worker before WORKER_RENEWAL_*; they
	// still apply for one release when the new variable is unset.
	for _, legacy := range []struct {
		old, current string
		apply        func()
	}{
		{"BILLING_INTERVAL", "WORKER_RENEWAL_INTERVAL", func() { w.Renewal.Interval = strictDuration("BILLING_INTERVAL", d.Renewal.Interval) }},
		{"BILLING_BATCH_TIMEOUT", "WORKER_RENEWAL_TIMEOUT", func() { w.Renewal.Timeout = strictDuration("BILLING_BATCH_TIMEOUT", d.Renewal.Timeout) }},
		{"BILLING_BATCH_LIMIT", "WORKER_RENEWAL_LIMIT", func() { w.Renewal.Limit = strictInt("BILLING_BATCH_LIMIT", d.Renewal.Limit) }},
	} {
		if os.Getenv(legacy.current) == "" && os.Getenv(legacy.old) != "" {
			legacy.apply()
			w.legacyBilling = append(w.legacyBilling, legacy.old)
		}
	}
	return w
}

// problems lists every setting that is out of range.
func (w Worker) problems() []string {
	var list []string
	if w.MaxOpenConns < 2 || w.MaxOpenConns > 100 {
		list = append(list, "WORKER_DB_MAX_OPEN_CONNS must be a whole number from 2 to 100")
	}
	for _, b := range workerJobBounds {
		job := *b.get(&w)
		if job.Interval < b.minInterval {
			list = append(list, fmt.Sprintf("WORKER_%s_INTERVAL must be a duration of at least %s", b.env, b.minInterval))
		}
		if job.Timeout <= 0 || job.Timeout > maxWorkerTimeout {
			list = append(list, fmt.Sprintf("WORKER_%s_TIMEOUT must be a positive duration of at most %s", b.env, maxWorkerTimeout))
		}
		if job.Limit < 1 || job.Limit > b.maxLimit {
			list = append(list, fmt.Sprintf("WORKER_%s_LIMIT must be a whole number from 1 to %d", b.env, b.maxLimit))
		}
	}
	return list
}

// warnings lists settings that work but should be changed.
func (w Worker) warnings() []string {
	var list []string
	for _, old := range w.legacyBilling {
		list = append(list, old+" is deprecated; use WORKER_RENEWAL_"+map[string]string{
			"BILLING_INTERVAL": "INTERVAL", "BILLING_BATCH_TIMEOUT": "TIMEOUT", "BILLING_BATCH_LIMIT": "LIMIT"}[old])
	}
	return list
}

// Effective returns the settings with every invalid value replaced by its
// default. Production refuses to start with invalid values (ValidateWorker);
// elsewhere they are only warned about.
func (w Worker) Effective() Worker {
	d := DefaultWorker
	if w.MaxOpenConns < 2 || w.MaxOpenConns > 100 {
		w.MaxOpenConns = d.MaxOpenConns
	}
	for _, b := range workerJobBounds {
		job, def := b.get(&w), *b.get(&d)
		if job.Interval < b.minInterval {
			job.Interval = def.Interval
		}
		if job.Timeout <= 0 || job.Timeout > maxWorkerTimeout {
			job.Timeout = def.Timeout
		}
		if job.Limit < 1 || job.Limit > b.maxLimit {
			job.Limit = def.Limit
		}
	}
	return w
}

// EmailBatchLimit is how many messages each email queue sends per pass.
func (c *Config) EmailBatchLimit() int {
	if c == nil {
		return DefaultWorker.Email.Limit
	}
	return c.Worker.Effective().Email.Limit
}
