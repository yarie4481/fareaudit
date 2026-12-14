package notify

import (
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"time"

	"github.com/yarie4481/fareaudit/internal/config"
	"github.com/yarie4481/fareaudit/internal/models"
	"gorm.io/gorm"
)

type EmailSender struct {
	Cfg *config.Config
	DB  *gorm.DB
}

func (e *EmailSender) Send(caseID *uint, to, subject, body string) error {
	n := models.Notification{
		CaseID:  caseID,
		Channel: "email",
		ToAddr:  to,
		Subject: subject,
		Body:    body,
		Status:  "pending",
	}
	_ = e.DB.Create(&n)

	if e.Cfg.SMTPUser == "" || e.Cfg.SMTPPass == "" || to == "" {
		n.Status = "skipped"
		e.DB.Save(&n)
		return fmt.Errorf("smtp not configured or empty recipient")
	}

	addr := e.Cfg.SMTPHost + ":" + strconv.Itoa(e.Cfg.SMTPPort)
	auth := smtp.PlainAuth("", e.Cfg.SMTPUser, e.Cfg.SMTPPass, e.Cfg.SMTPHost)
	from := e.Cfg.SMTPFrom
	if from == "" {
		from = e.Cfg.SMTPUser
	}
	msg := []byte("From: " + from + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + body + "\r\n")

	dialer := net.Dialer{Timeout: 8 * time.Second}
	conn, err := dialer.Dial("tcp", addr)
	if err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))

	client, err := smtp.NewClient(conn, e.Cfg.SMTPHost)
	if err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	defer client.Close()
	if err = client.Auth(auth); err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	if err = client.Mail(from); err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	if err = client.Rcpt(to); err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	w, err := client.Data()
	if err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	if _, err = w.Write(msg); err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	if err = w.Close(); err != nil {
		n.Status = "failed"
		e.DB.Save(&n)
		return err
	}
	_ = client.Quit()
	n.Status = "sent"
	e.DB.Save(&n)
	return nil
}
