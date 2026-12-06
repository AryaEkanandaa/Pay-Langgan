package payment_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	paymentrepo "pay-langgan/internal/repositories/payment"
	paymentservice "pay-langgan/internal/services/payment"
	"pay-langgan/internal/utils"
	provider "pay-langgan/pkg/payment"
)

func TestWebhookUnreadPostgres(t *testing.T) {
	db := paymentTestDB(t)
	xendit, err := provider.NewXenditProvider("", "unused", "https://api.xendit.co", true)
	if err != nil {
		t.Fatal(err)
	}
	service, err := paymentservice.NewCheckoutService(db, paymentrepo.NewCheckoutRepository(db), xendit, "http://localhost:5173", "https://paylanggan.example", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	service.SetPublicLinkSecret("test-only-public-link-secret")
	exec := func(query string, args ...interface{}) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO businesses(id,name) VALUES('262acc66-6817-5440-bee6-6a5fbe4a2aba','Other');
 INSERT INTO users(id,business_id,name,email,password) VALUES('00000000-0000-4000-8000-000000000001','b4e3c702-c7fa-595f-a950-3a764254372b','Admin A','a@example.invalid','unused'),('00000000-0000-4000-8000-000000000002','b4e3c702-c7fa-595f-a950-3a764254372b','Admin B','b@example.invalid','unused'),('00000000-0000-4000-8000-000000000003','262acc66-6817-5440-bee6-6a5fbe4a2aba','Admin C','c@example.invalid','unused');
 UPDATE users SET webhook_logs_last_seen_at=NOW()-INTERVAL '1 hour';
 INSERT INTO business_webhook_logs(business_id,provider,status,http_status,received_at) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','midtrans','accepted',200,NOW()-INTERVAL '2 hours'),('b4e3c702-c7fa-595f-a950-3a764254372b','xendit','failed',401,NOW()-INTERVAL '1 minute'),('262acc66-6817-5440-bee6-6a5fbe4a2aba','midtrans','accepted',200,NOW()-INTERVAL '1 minute')`)
	ctx := context.Background()
	initial, err := service.NewWebhookCount(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000001")
	if err != nil || initial.Count != 1 {
		t.Fatalf("tenant count: %+v %v", initial, err)
	}
	if _, err = service.NewWebhookCount(ctx, "262acc66-6817-5440-bee6-6a5fbe4a2aba", "00000000-0000-4000-8000-000000000001"); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatal("cross-tenant user accepted", err)
	}
	exec(`INSERT INTO business_webhook_logs(business_id,provider,status,http_status,received_at) VALUES('b4e3c702-c7fa-595f-a950-3a764254372b','midtrans','duplicate',200,$1)`, initial.CheckedAt.Add(time.Microsecond))
	seen, err := service.MarkWebhookLogsSeen(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000001", initial.CheckedAt)
	if err != nil || seen.Count != 1 {
		t.Fatalf("arrival during list load was lost: %+v %v", seen, err)
	}
	otherAdmin, err := service.NewWebhookCount(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000002")
	if err != nil || otherAdmin.Count != 2 {
		t.Fatalf("other admin changed: %+v %v", otherAdmin, err)
	}
	seen, err = service.MarkWebhookLogsSeen(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000001", seen.CheckedAt)
	if err != nil || seen.Count != 0 {
		t.Fatalf("read count: %+v %v", seen, err)
	}
	last := seen.LastSeenAt
	seen, err = service.MarkWebhookLogsSeen(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000001", initial.LastSeenAt)
	if err != nil || !seen.LastSeenAt.Equal(last) {
		t.Fatal("older device moved cursor backwards", err)
	}
	seen, err = service.MarkWebhookLogsSeen(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000001", time.Now().Add(24*time.Hour))
	if err != nil || seen.LastSeenAt.After(seen.CheckedAt) {
		t.Fatal("future cursor accepted", err)
	}
	if _, err = service.MarkWebhookLogsSeen(ctx, "262acc66-6817-5440-bee6-6a5fbe4a2aba", "00000000-0000-4000-8000-000000000001", initial.CheckedAt); !errors.Is(err, utils.ErrUnauthorized) {
		t.Fatal("cross-tenant update accepted", err)
	}
	if _, err = service.MarkWebhookLogsSeen(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000001", time.Time{}); !errors.Is(err, utils.ErrBadRequest) {
		t.Fatal("empty cursor accepted", err)
	}

	// Reapply only this migration in the disposable schema with existing users/logs.
	exec(`ALTER TABLE users DROP COLUMN webhook_logs_last_seen_at`)
	migration, err := os.ReadFile("../../../../Migrations/2026-10-07-39_webhook_logs_last_seen.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(strings.Split(string(migration), "-- +goose Down")[0])
	migrated, err := service.NewWebhookCount(ctx, "b4e3c702-c7fa-595f-a950-3a764254372b", "00000000-0000-4000-8000-000000000002")
	if err != nil || migrated.Count != 0 {
		t.Fatalf("old history marked new after migration: %+v %v", migrated, err)
	}
}
