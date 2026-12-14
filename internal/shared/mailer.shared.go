package shared

import (
	"context"
	"crypto/tls"
	"fmt"
	"html"
	"time"

	"be-terramesh-auth-service/internal/config"

	"gopkg.in/gomail.v2"
)

type Mailer interface {
	SendActivationEmail(ctx context.Context, toEmail, username, activationURL string, ttl time.Duration) error
}

type gomailMailer struct {
	cfg *config.MailerConfig
}

func NewGomailMailer(cfg *config.MailerConfig) Mailer {
	return &gomailMailer{cfg: cfg}
}

func (m *gomailMailer) SendActivationEmail(ctx context.Context, toEmail, username, activationURL string, ttl time.Duration) error {
	if m.cfg == nil || m.cfg.User == "" || m.cfg.Pass == "" {
		return fmt.Errorf("konfigurasi SMTP_USER atau SMTP_PASS belum diatur")
	}

	minutes := int(ttl.Minutes())
	if minutes <= 0 {
		minutes = 5
	}

	safeUsername := html.EscapeString(username)
	safeURL := html.EscapeString(activationURL)

	body := fmt.Sprintf(`<!DOCTYPE html>
<html lang="id">
<head>
  <meta charset="UTF-8" />
  <title>Aktivasi Akun TerraMesh</title>
</head>
<body style="font-family: Arial, sans-serif; background-color: #f4f7f9; padding: 24px; color: #1f2937;">
  <div style="max-width: 560px; margin: 0 auto; background: #ffffff; border-radius: 8px; padding: 32px; border: 1px solid #e5e7eb;">
    <h2 style="margin-top: 0; color: #0f766e;">Selamat Datang di TerraMesh!</h2>
    <p>Halo <strong>%s</strong>,</p>
    <p>Terima kasih telah mendaftar di <strong>TerraMesh</strong>. Silakan klik tombol di bawah ini untuk mengaktifkan akun Anda:</p>
    <p style="text-align: center; margin: 28px 0;">
      <a href="%s" style="background-color: #0f766e; color: #ffffff; text-decoration: none; padding: 12px 24px; border-radius: 6px; font-weight: bold; display: inline-block;">
        Aktivasi Akun Sekarang
      </a>
    </p>
    <p style="font-size: 13px; color: #4b5563;">
      Penting: Tautan aktivasi ini hanya berlaku selama <strong>%d menit</strong> dan hanya dapat digunakan satu kali.
    </p>
    <p style="font-size: 12px; color: #6b7280; word-break: break-all;">
      Jika tombol di atas tidak berfungsi, salin dan buka tautan berikut di browser Anda:<br/>
      <a href="%s" style="color: #0f766e;">%s</a>
    </p>
    <hr style="border: none; border-top: 1px solid #e5e7eb; margin: 24px 0;" />
    <p style="font-size: 12px; color: #9ca3af; margin-bottom: 0;">
      Jika Anda tidak merasa mendaftar di TerraMesh, abaikan email ini.
    </p>
  </div>
</body>
</html>`, safeUsername, safeURL, minutes, safeURL, safeURL)

	msg := gomail.NewMessage()
	msg.SetHeader("From", msg.FormatAddress(m.cfg.User, "TerraMesh Auth"))
	msg.SetHeader("To", toEmail)
	msg.SetHeader("Subject", "[TerraMesh] Aktivasi Akun Anda (Berlaku 5 Menit)")
	msg.SetBody("text/html", body)

	dialer := gomail.NewDialer(m.cfg.Host, m.cfg.Port, m.cfg.User, m.cfg.Pass)
	dialer.SSL = m.cfg.Secure || m.cfg.Port == 465
	dialer.TLSConfig = &tls.Config{
		ServerName: m.cfg.Host,
		MinVersion: tls.VersionTLS12,
	}

	timeout := m.cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	sendCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- dialer.DialAndSend(msg)
	}()

	select {
	case <-sendCtx.Done():
		return fmt.Errorf("batas waktu pengiriman email SMTP habis (%s): %w", timeout, sendCtx.Err())
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("SMTP gagal mengirim email: %w", err)
		}
		return nil
	}
}
