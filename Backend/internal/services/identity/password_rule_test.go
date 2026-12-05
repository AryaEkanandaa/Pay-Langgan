package identity

import (
	"errors"
	"strings"
	"testing"

	"github.com/lib/pq"
	"pay-langgan/internal/models"
	identityrepo "pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/utils"
)

func TestValidateNewPassword(t *testing.T) {
	for _, tc := range []struct {
		password string
		ok       bool
	}{
		{"1234567", false},
		{"12345678", true},
		{"pässwörd", true}, // 8 characters, 10 bytes
		{"ääää", false},    // 8 bytes, 4 characters
		{strings.Repeat("a", 72), true},
		{strings.Repeat("a", 73), false},
		{strings.Repeat("ä", 37), false}, // 37 characters, 74 bytes
	} {
		err := ValidateNewPassword(tc.password)
		if (err == nil) != tc.ok {
			t.Fatalf("%q: %v", tc.password, err)
		}
		if err != nil && (!errors.Is(err, ErrPasswordLength) || !errors.Is(err, utils.ErrBadRequest)) {
			t.Fatalf("%q: wrong error %v", tc.password, err)
		}
	}
}

func TestStaffPasswordRule(t *testing.T) {
	_, err := NewUserService(nil).CreateStaff("biz", modelsStaff("123456"))
	if !errors.Is(err, ErrPasswordLength) {
		t.Fatalf("six characters accepted for staff: %v", err)
	}
}

func TestIsDuplicateEmail(t *testing.T) {
	if !identityrepo.IsDuplicateEmail(&pq.Error{Code: "23505", Table: "users"}) {
		t.Fatal("unique violation on users not recognised")
	}
	if identityrepo.IsDuplicateEmail(&pq.Error{Code: "23505", Table: "businesses"}) || identityrepo.IsDuplicateEmail(errors.New("other")) {
		t.Fatal("unrelated error treated as duplicate e-mail")
	}
}

func TestLoginUnknownAddressSpendsBcrypt(t *testing.T) {
	checkDummyPassword("anything")
	if dummyHash == "" || utils.CheckPassword("anything", dummyHash) {
		t.Fatal("dummy hash missing or matches user input")
	}
}

func modelsStaff(password string) models.CreateStaffRequest {
	return models.CreateStaffRequest{Name: "Staf", Email: "staf@example.invalid", Password: password, Role: "sales"}
}
