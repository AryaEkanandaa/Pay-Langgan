package emailqueue

import (
	"testing"
	"time"
)

func TestJobIntervalAndTimeoutOverrides(t *testing.T) {
	job := Queues{}.Job()
	if job.Name != "email" || job.Interval != pollInterval || job.Timeout != runTimeout {
		t.Fatalf("defaults: %+v", job)
	}
	job = Queues{Interval: 10 * time.Second, Timeout: time.Minute}.Job()
	if job.Interval != 10*time.Second || job.Timeout != time.Minute {
		t.Fatalf("overrides: interval %v timeout %v", job.Interval, job.Timeout)
	}
}
