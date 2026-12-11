package email

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ses"
	"github.com/aws/aws-sdk-go-v2/service/ses/types"
	"visitor-demo-management-backend/config"
)

const maxSESMessageSize = 10 << 20

type emailAttachment struct {
	path     string
	filename string
}

const brochureHTML = `<!doctype html>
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
      <p style="font-size:15px;line-height:1.6">Please find our PTHREE brochure and product catalogue attached for your reference.</p>
      <p style="font-size:15px;line-height:1.6">If you would like a demonstration or have any questions, reply to this email or speak with our team at the registration desk. We look forward to connecting with you.</p>
      <p style="font-size:13px;line-height:1.6;color:#66788a">Attachments: PTHREE Brochure; PTHREE Product Catalogue</p>
      <p style="font-size:15px;line-height:1.6">Best regards,<br><strong>PTHREE Team | LamaCode Tech</strong><br>9187925205 | <a href="mailto:info@lamacodetech.in" style="color:#087eae">info@lamacodetech.in</a><br><a href="https://pthree.press" style="color:#087eae">pthree.press</a></p>
    </td></tr>
  </table>
</body>
</html>`

// SendBrochure sends the product brochure and catalogue using Amazon SES.
// The AWS SDK default credential chain supports local profiles and AWS IAM roles.
func SendBrochure(ctx context.Context, cfg *config.Config, to, name string) error {
	if cfg == nil {
		return fmt.Errorf("email configuration is unavailable")
	}
	if strings.TrimSpace(cfg.Email.Region) == "" || strings.TrimSpace(cfg.Email.FromEmail) == "" {
		return fmt.Errorf("SES is not configured; set AWS_REGION and SES_FROM_EMAIL")
	}
	if cfg.Email.Brochure == "" || cfg.Email.Catalogue == "" {
		return fmt.Errorf("brochure and catalogue paths are not configured")
	}

	toAddress, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("invalid recipient email address")
	}
	fromAddress, err := mail.ParseAddress(cfg.Email.FromEmail)
	if err != nil {
		return fmt.Errorf("SES_FROM_EMAIL must be a valid verified email address")
	}
	fromName := strings.TrimSpace(cfg.Email.FromName)
	if fromName == "" {
		fromName = "PTHREE Team | LamaCode Tech"
	}

	attachments := []emailAttachment{
		{path: cfg.Email.Brochure, filename: "PTHREE Brochure" + attachmentExtension(cfg.Email.Brochure)},
		{path: cfg.Email.Catalogue, filename: "PTHREE Product Catalogue" + attachmentExtension(cfg.Email.Catalogue)},
	}
	for _, attachment := range attachments {
		if _, err := os.Stat(attachment.path); err != nil {
			return fmt.Errorf("attachment unavailable: %s", filepath.Base(attachment.path))
		}
	}

	message, err := buildMessage(fromName, fromAddress.Address, toAddress.Address, name, attachments)
	if err != nil {
		return err
	}
	if len(message) > maxSESMessageSize {
		return fmt.Errorf("email with attachments exceeds the SES 10 MB message limit")
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.Email.Region))
	if err != nil {
		return fmt.Errorf("load AWS credentials: %w", err)
	}
	client := ses.NewFromConfig(awsCfg)
	_, err = client.SendRawEmail(ctx, &ses.SendRawEmailInput{
		Source:       aws.String(fromAddress.Address),
		Destinations: []string{toAddress.Address},
		RawMessage:   &types.RawMessage{Data: message},
	})
	if err != nil {
		return fmt.Errorf("send brochure email through SES: %w", err)
	}
	return nil
}

func buildMessage(fromName, from, to, recipientName string, attachments []emailAttachment) ([]byte, error) {
	var htmlBody bytes.Buffer
	bodyTemplate, err := template.New("brochure").Parse(brochureHTML)
	if err != nil {
		return nil, err
	}
	if err := bodyTemplate.Execute(&htmlBody, struct{ Name string }{Name: recipientName}); err != nil {
		return nil, err
	}
	plainBody := fmt.Sprintf("Dear %s,\n\nThank you for visiting us and showing interest in PTHREE – Print Automation Simplified, a product by LamaCode Tech.\n\nPTHREE helps printing and packaging businesses manage their operations in one place, from enquiries and job cards to production, inventory, dispatch, and accounts. We would be pleased to understand your current workflow and show you how PTHREE could fit your business.\n\nPlease find our PTHREE brochure and product catalogue attached for your reference.\n\nIf you would like a demonstration or have any questions, reply to this email or speak with our team at the registration desk. We look forward to connecting with you.\n\nAttachments: PTHREE Brochure; PTHREE Product Catalogue\n\nBest regards,\nPTHREE Team | LamaCode Tech\n9187925205 | info@lamacodetech.in\npthree.press\n", recipientName)

	var raw bytes.Buffer
	fromHeader := (&mail.Address{Name: fromName, Address: from}).String()
	toHeader := (&mail.Address{Address: to}).String()
	mixed := multipart.NewWriter(&raw)
	fmt.Fprintf(&raw, "From: %s\r\nTo: %s\r\nReply-To: %s\r\nSubject: %s\r\nDate: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=%q\r\n\r\n",
		fromHeader, toHeader, from, mime.QEncoding.Encode("UTF-8", "Thank you for your interest in PTHREE | Brochure and Product Catalogue"), time.Now().Format(time.RFC1123Z), mixed.Boundary())

	var alternative bytes.Buffer
	alt := multipart.NewWriter(&alternative)
	if err := writeTextPart(alt, "text/plain; charset=utf-8", plainBody); err != nil {
		return nil, err
	}
	if err := writeTextPart(alt, "text/html; charset=utf-8", htmlBody.String()); err != nil {
		return nil, err
	}
	if err := alt.Close(); err != nil {
		return nil, err
	}
	altHeader := make(textproto.MIMEHeader)
	altHeader.Set("Content-Type", fmt.Sprintf("multipart/alternative; boundary=%q", alt.Boundary()))
	altPart, err := mixed.CreatePart(altHeader)
	if err != nil {
		return nil, err
	}
	if _, err := altPart.Write(alternative.Bytes()); err != nil {
		return nil, err
	}

	for _, attachment := range attachments {
		data, err := os.ReadFile(attachment.path)
		if err != nil {
			return nil, fmt.Errorf("read attachment %s: %w", filepath.Base(attachment.path), err)
		}
		filename := attachment.filename
		contentType := mime.TypeByExtension(filepath.Ext(filename))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		header := make(textproto.MIMEHeader)
		header.Set("Content-Type", mime.FormatMediaType(contentType, map[string]string{"name": filename}))
		header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
		header.Set("Content-Transfer-Encoding", "base64")
		part, err := mixed.CreatePart(header)
		if err != nil {
			return nil, err
		}
		if err := writeBase64(part, data); err != nil {
			return nil, err
		}
	}
	if err := mixed.Close(); err != nil {
		return nil, err
	}
	return raw.Bytes(), nil
}

func attachmentExtension(path string) string {
	extension := filepath.Ext(path)
	if extension == "" {
		return ".pdf"
	}
	return extension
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

func writeBase64(writer io.Writer, data []byte) error {
	encoded := base64.StdEncoding.EncodeToString(data)
	for start := 0; start < len(encoded); start += 76 {
		end := start + 76
		if end > len(encoded) {
			end = len(encoded)
		}
		if _, err := io.WriteString(writer, encoded[start:end]+"\r\n"); err != nil {
			return err
		}
	}
	return nil
}
