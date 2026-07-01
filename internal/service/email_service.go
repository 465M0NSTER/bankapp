package service

import (
	"crypto/tls"
	"fmt"

	"github.com/sirupsen/logrus"
	gomail "gopkg.in/gomail.v2"
)

// EmailService sends transactional email notifications via SMTP.
type EmailService struct {
	host     string
	port     int
	user     string
	password string
	log      *logrus.Logger
}

func NewEmailService(host string, port int, user, password string, log *logrus.Logger) *EmailService {
	return &EmailService{host: host, port: port, user: user, password: password, log: log}
}

// SendPaymentNotification notifies a user that a credit payment was processed.
func (s *EmailService) SendPaymentNotification(to string, amount float64, creditID string) error {
	subject := "Платёж по кредиту проведён"
	body := fmt.Sprintf(`
<h2>Уведомление о платеже</h2>
<p>Списана сумма: <strong>%.2f RUB</strong></p>
<p>Кредит №: <code>%s</code></p>
<small>Это автоматическое уведомление банкового сервиса.</small>
`, amount, creditID)
	return s.send(to, subject, body)
}

// SendPenaltyNotification notifies a user that a penalty was applied.
func (s *EmailService) SendPenaltyNotification(to string, penalty float64, creditID string) error {
	subject := "Начислен штраф за просрочку платежа"
	body := fmt.Sprintf(`
<h2>Уведомление о штрафе</h2>
<p>На ваш кредит <code>%s</code> начислен штраф за просрочку: <strong>%.2f RUB</strong></p>
<p>Пожалуйста, пополните счёт для погашения задолженности.</p>
<small>Это автоматическое уведомление банкового сервиса.</small>
`, creditID, penalty)
	return s.send(to, subject, body)
}

// SendRegistrationWelcome sends a welcome email after successful registration.
func (s *EmailService) SendRegistrationWelcome(to, username string) error {
	subject := "Добро пожаловать в банковский сервис"
	body := fmt.Sprintf(`
<h2>Здравствуйте, %s!</h2>
<p>Ваш аккаунт успешно создан. Теперь вы можете открывать счета, выпускать карты и оформлять кредиты.</p>
<small>Это автоматическое уведомление банкового сервиса.</small>
`, username)
	return s.send(to, subject, body)
}

func (s *EmailService) send(to, subject, htmlBody string) error {
	m := gomail.NewMessage()
	m.SetHeader("From", s.user)
	m.SetHeader("To", to)
	m.SetHeader("Subject", subject)
	m.SetBody("text/html", htmlBody)

	d := gomail.NewDialer(s.host, s.port, s.user, s.password)
	d.TLSConfig = &tls.Config{
		ServerName:         s.host,
		InsecureSkipVerify: false,
	}

	if err := d.DialAndSend(m); err != nil {
		s.log.WithFields(logrus.Fields{"to": to, "error": err}).Warn("failed to send email")
		return fmt.Errorf("send email: %w", err)
	}
	s.log.WithField("to", to).Info("email sent")
	return nil
}
