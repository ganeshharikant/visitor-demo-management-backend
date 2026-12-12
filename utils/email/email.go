package email

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
	"visitor-demo-management-backend/config"
)

const registrationHTML = `<!doctype html>
<html lang="en">
<body style="margin:0;padding:24px;background:#f4f7fb;font-family:Arial,sans-serif;color:#172b4d">
  <table role="presentation" width="100%" cellspacing="0" cellpadding="0" style="max-width:620px;margin:0 auto;background:#fff;border:1px solid #e5eaf0;border-radius:12px">
    <tr><td style="padding:28px">
      <div style="font-size:20px;font-weight:700;color:#10243a">PTHREE</div>
      <div style="font-size:12px;color:#66788a">Print Automation Simplified</div>
      <h1 style="font-size:20px;margin:24px 0 12px">Thank you for your interest</h1>
      <p style="font-size:15px;line-height:1.6">Dear {{.Name}},</p>
      <p style="font-size:15px;line-height:1.6">Thank you for visiting us and showing interest in PTHREE – Print Automation Simplified, a product by LamaCode Tech.</p>
      <p style="font-size:15px;line-height:1.6">PTHREE helps printing and packaging businesses manage their operations in one place, from enquiries and job cards to production, inventory, dispatch, and accounts. We would be pleased to understand your current workflow and show you how PTHREE could fit your business.</p>
      <p style="font-size:15px;line-height:1.6">If you would like a demonstration or have any questions, reply to this email or speak with our team at the registration desk. We look forward to connecting with you.</p>
      <p style="font-size:15px;line-height:1.6">Best regards,<br><strong>PTHREE Team | LamaCode Tech</strong><br>9187925205 | <a href="mailto:info@lamacodetech.in" style="color:#087eae">info@lamacodetech.in</a><br><a href="https://pthree.press" style="color:#087eae">pthree.press</a></p>
    </td></tr>
  </table>
</body>
</html>`

// SendThankYou sends the visitor registration thank-you email using Amazon SES.
func SendThankYou(ctx context.Context, cfg *config.Config, visitorID int, to, name string) error {
	if cfg == nil {
		return fmt.Errorf("email configuration is unavailable")
	}
	if strings.TrimSpace(cfg.Email.Region) == "" || strings.TrimSpace(cfg.Email.FromEmail) == "" {
		return fmt.Errorf("SES is not configured; set AWS_REGION")
	}
	if strings.TrimSpace(cfg.AWS.AccessKeyID) == "" || strings.TrimSpace(cfg.AWS.SecretAccessKeyID) == "" {
		return fmt.Errorf("SES credentials are missing; set AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY_ID")
	}
	toAddress, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("invalid recipient email address")
	}
	fromAddress, err := mail.ParseAddress(cfg.Email.FromEmail)
	if err != nil {
		return fmt.Errorf("configured SES sender address is invalid")
	}
	fromName := strings.TrimSpace(cfg.Email.FromName)
	if fromName == "" {
		fromName = "PTHREE Team | LamaCode Tech"
	}

	message, err := buildMessage(fromName, fromAddress.Address, toAddress.Address, name)
	if err != nil {
		return err
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(
		ctx,
		awsconfig.WithRegion(cfg.Email.Region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			cfg.AWS.AccessKeyID,
			cfg.AWS.SecretAccessKeyID,
			"",
		)),
	)
	if err != nil {
		return fmt.Errorf("load AWS credentials: %w", err)
	}
	client := ses.NewFromConfig(awsCfg)
	log.Printf("SES send starting: visitor_id=%d region=%s", visitorID, cfg.Email.Region)
	result, err := client.SendRawEmail(ctx, &ses.SendRawEmailInput{
		Source:       aws.String(fromAddress.Address),
		Destinations: []string{toAddress.Address},
		RawMessage:   &types.RawMessage{Data: message},
	})
	if err != nil {
		log.Printf("SES send failed: visitor_id=%d region=%s error=%v", visitorID, cfg.Email.Region, err)
		return fmt.Errorf("send thank-you email through SES: %w", err)
	}
	log.Printf("SES accepted email: visitor_id=%d region=%s message_id=%s", visitorID, cfg.Email.Region, aws.ToString(result.MessageId))
	return nil
}

func buildMessage(fromName, from, to, recipientName string) ([]byte, error) {
	var htmlBody bytes.Buffer
	bodyTemplate, err := template.New("registration").Parse(registrationHTML)
	if err != nil {
		return nil, err
	}
	if err := bodyTemplate.Execute(&htmlBody, struct{ Name string }{Name: recipientName}); err != nil {
		return nil, err
	}
	plainBody := fmt.Sprintf("Dear %s,\n\nThank you for visiting us and showing interest in PTHREE – Print Automation Simplified, a product by LamaCode Tech.\n\nPTHREE helps printing and packaging businesses manage their operations in one place, from enquiries and job cards to production, inventory, dispatch, and accounts. We would be pleased to understand your current workflow and show you how PTHREE could fit your business.\n\nIf you would like a demonstration or have any questions, reply to this email or speak with our team at the registration desk. We look forward to connecting with you.\n\nBest regards,\nPTHREE Team | LamaCode Tech\n9187925205 | info@lamacodetech.in\npthree.press\n", recipientName)

	var raw bytes.Buffer
	fromHeader := (&mail.Address{Name: fromName, Address: from}).String()
	toHeader := (&mail.Address{Address: to}).String()
	alternative := multipart.NewWriter(&raw)
	fmt.Fprintf(&raw, "From: %s\r\nTo: %s\r\nReply-To: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%q\r\n\r\n",
		fromHeader, toHeader, from, mime.QEncoding.Encode("UTF-8", "Thank you for your interest in PTHREE"), time.Now().Format(time.RFC1123Z), alternative.Boundary())
	if err := writeTextPart(alternative, "text/plain; charset=utf-8", plainBody); err != nil {
		return nil, err
	}
	if err := writeTextPart(alternative, "text/html; charset=utf-8", htmlBody.String()); err != nil {
		return nil, err
	}
	if err := alternative.Close(); err != nil {
		return nil, err
	}
	return raw.Bytes(), nil
}

func writeTextPart(writer *multipart.Writer, contentType, body string) error {
	header := make(textproto.MIMEHeader)
	header.Set("Content-Type", contentType)
	header.Set("Content-Transfer-Encoding", "quoted-printable")
	part, err := writer.CreatePart(header)
	if err != nil {
		return err
	}
	quoted := quotedprintable.NewWriter(part)
	if _, err := io.WriteString(quoted, body); err != nil {
		return err
	}
	return quoted.Close()
}
