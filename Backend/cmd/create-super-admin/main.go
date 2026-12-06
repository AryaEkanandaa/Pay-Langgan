// create-super-admin creates a Super Admin and enrolls their authenticator
// app (TOTP), or with -enroll-totp enrolls a new authenticator for an
// existing Super Admin: the recovery path when a device is lost.
//
//	go run ./cmd/create-super-admin -name "Nama" -email admin@example.com -password '...'
//	go run ./cmd/create-super-admin -enroll-totp -email admin@example.com
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"pay-langgan/internal/config"
	"pay-langgan/internal/database"
	"pay-langgan/internal/models"
	identityrepo "pay-langgan/internal/repositories/identity"
	"pay-langgan/internal/services/identity"
	"pay-langgan/internal/totp"
	"pay-langgan/internal/utils"
)

func main() {
	name := flag.String("name", "", "nama Super Admin")
	email := flag.String("email", "", "email Super Admin")
	password := flag.String("password", "", "password Super Admin")
	enrollOnly := flag.Bool("enroll-totp", false, "daftarkan (atau ganti) aplikasi autentikator Super Admin yang sudah ada")
	flag.Parse()

	normalizedEmail := strings.ToLower(strings.TrimSpace(*email))
	if normalizedEmail == "" {
		log.Fatal("email is required")
	}
	cfg := config.Load()
	db, err := database.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	auth := identity.NewAuthService(identityrepo.NewAuthRepository(db), cfg)

	if !*enrollOnly {
		if strings.TrimSpace(*name) == "" || identity.ValidateNewPassword(*password) != nil {
			log.Fatal("name is required; password must be 8-72 characters")
		}
		repo := identityrepo.NewUserRepository(db)
		existing, err := repo.FindByEmail(normalizedEmail)
		if err != nil {
			log.Fatal(err)
		}
		if existing != nil {
			log.Fatalf("email already registered: %s (use -enroll-totp to set up its authenticator)", normalizedEmail)
		}
		hashedPassword, err := utils.HashPassword(*password)
		if err != nil {
			log.Fatal(err)
		}
		user := &models.User{Name: strings.TrimSpace(*name), Email: normalizedEmail, Password: hashedPassword, Role: string(models.RoleSuperAdmin)}
		if err := repo.Create(user); err != nil {
			log.Fatal(err)
		}
		log.Printf("super admin created: %s", user.Email)
	}

	if err := enroll(auth, normalizedEmail); err != nil {
		log.Fatalf("authenticator not enrolled: %v\nRun again later: go run ./cmd/create-super-admin -enroll-totp -email %s", err, normalizedEmail)
	}
}

func enroll(auth *identity.AuthService, email string) error {
	enrollment, err := auth.BeginSuperAdminTOTP(email)
	if err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("Tambahkan akun ini ke aplikasi autentikator (Google Authenticator, 1Password, dll.).")
	fmt.Println("Kunci rahasia (ketik manual):", totp.Encode(enrollment.Secret))
	fmt.Println("Atau buka/QR dari URI ini:", enrollment.URI())
	fmt.Println("Jangan simpan kunci ini di tempat lain; terminal ini sebaiknya dibersihkan setelahnya.")
	reader := bufio.NewReader(os.Stdin)
	for attempt := 0; attempt < 3; attempt++ {
		fmt.Print("Masukkan kode 6 digit dari aplikasi: ")
		code, err := reader.ReadString('\n')
		if err != nil && strings.TrimSpace(code) == "" {
			return fmt.Errorf("no code entered")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = auth.FinishSuperAdminTOTP(ctx, enrollment, strings.TrimSpace(code))
		cancel()
		if err == nil {
			fmt.Println("Autentikator aktif. Kode dari aplikasi ini sekarang wajib saat Super Admin masuk.")
			return nil
		}
		fmt.Println(err)
	}
	return fmt.Errorf("three wrong codes")
}
