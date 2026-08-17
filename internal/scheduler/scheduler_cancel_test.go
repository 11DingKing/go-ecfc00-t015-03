package scheduler_test

import (
	"context"
	"testing"
	"time"

	"forestpatrol/internal/app"
	"forestpatrol/internal/domain"
	"forestpatrol/internal/scheduler"
)

// TestBackgroundLoopStopsWhenContextCancelled starts the background loop, then
// cancels its context the way a shutdown signal does, and finally files a fresh
// damage report. A stopped loop must leave that report untouched.
func TestBackgroundLoopStopsWhenContextCancelled(t *testing.T) {
	svc, _, _ := newService(t)
	sched := scheduler.New(svc, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(sched.Stop)

	sched.Start(ctx)
	time.Sleep(60 * time.Millisecond) // let the loop run a few passes
	cancel()
	time.Sleep(60 * time.Millisecond) // give it time to notice

	// File a damage report after the loop should have stopped.
	bg := context.Background()
	r := dispatchInTransit(svc, bg, "team-1", domain.UrgencyRoutine)
	if _, err := svc.MarkDelivered(bg, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AcceptReturn(bg, r.ID, app.AcceptReturnInput{
		Damaged: true, DamagePhotos: []string{"p"}, DamageNote: "cracked",
	}); err != nil {
		t.Fatal(err)
	}
	reqs, err := svc.ListRepairRequests(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 1 || reqs[0].Status != string(domain.RepairStatusReported) {
		t.Fatalf("repair requests right after filing = %+v, want one reported", reqs)
	}

	time.Sleep(250 * time.Millisecond) // many loop periods

	reqs, err = svc.ListRepairRequests(bg)
	if err != nil {
		t.Fatal(err)
	}
	if len(reqs) != 1 {
		t.Fatalf("repair requests = %d, want 1", len(reqs))
	}
	if reqs[0].Status != string(domain.RepairStatusReported) {
		t.Fatalf("repair request status = %s, want it untouched (reported) after the loop was cancelled", reqs[0].Status)
	}

	// An explicit pass still works on demand.
	sum, err := sched.Tick(bg)
	if err != nil {
		t.Fatal(err)
	}
	if sum.RepairOrdersCreated != 1 {
		t.Fatalf("manual tick created %d repair orders, want 1", sum.RepairOrdersCreated)
	}
}
