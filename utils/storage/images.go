package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"visitor-demo-management-backend/config"
	"visitor-demo-management-backend/utils/files"
)

const (
	VisitingCardsPrefix = "visiting_cards"
	FeedbackPicsPrefix  = "feedback_pics"
	maxImageBytes       = 5 << 20
)

type Images struct {
	driver    string
	uploadDir string
	bucket    string
	client    *s3.Client
	presigner *s3.PresignClient
}

func New(ctx context.Context, cfg config.StorageConfig, uploadDir string) (*Images, error) {
	driver := strings.ToLower(strings.TrimSpace(cfg.Driver))
	if driver == "" || driver == "local" {
		return &Images{driver: "local", uploadDir: uploadDir}, nil
	}
	if driver != "s3" {
		return nil, fmt.Errorf("unsupported STORAGE_DRIVER %q (use local or s3)", driver)
	}
	if strings.TrimSpace(cfg.Bucket) == "" || strings.TrimSpace(cfg.Region) == "" {
		return nil, errors.New("AWS_BUCKET (or AWS_S3_BUCKET) and AWS_REGION are required when STORAGE_DRIVER=s3")
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(cfg.Region))
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	client := s3.NewFromConfig(awsCfg)
	return &Images{driver: "s3", uploadDir: uploadDir, bucket: cfg.Bucket, client: client, presigner: s3.NewPresignClient(client)}, nil
}

func (images *Images) Save(ctx context.Context, prefix, customer, company, kind string, src io.Reader, header *multipart.FileHeader) (string, error) {
	if prefix != VisitingCardsPrefix && prefix != FeedbackPicsPrefix {
		return "", fmt.Errorf("invalid image object prefix %q", prefix)
	}
	if images.driver == "local" {
		return files.SaveImage(images.uploadDir, customer, company, kind, src, header)
	}

	data, ext, err := readImage(src, header)
	if err != nil {
		return "", err
	}
	name, err := objectName(customer, company, kind, ext)
	if err != nil {
		return "", err
	}
	key := prefix + "/" + name
	_, err = images.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      &images.bucket,
		Key:         &key,
		Body:        bytes.NewReader(data),
		ContentType: contentType(ext),
	})
	if err != nil {
		return "", fmt.Errorf("upload image to S3: %w", err)
	}
	return key, nil
}

func (images *Images) Remove(ctx context.Context, key string) error {
	if images.driver == "local" || strings.HasPrefix(key, "/uploads/") {
		return files.RemoveImage(images.uploadDir, key)
	}
	if !strings.HasPrefix(key, VisitingCardsPrefix+"/") && !strings.HasPrefix(key, FeedbackPicsPrefix+"/") {
		return fmt.Errorf("refusing to delete object outside VDMS image prefixes")
	}
	_, err := images.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &images.bucket, Key: &key})
	return err
}

// URL resolves an S3 object key to a short-lived GET URL. Local paths remain
// relative so the existing /uploads handler can serve local development files.
func (images *Images) URL(ctx context.Context, key string) (string, error) {
	if key == "" || strings.HasPrefix(key, "/uploads/") || images.driver == "local" {
		return key, nil
	}
	if !strings.HasPrefix(key, VisitingCardsPrefix+"/") && !strings.HasPrefix(key, FeedbackPicsPrefix+"/") {
		return key, nil // preserve paths created by older local versions
	}
	result, err := images.presigner.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &images.bucket, Key: &key}, func(options *s3.PresignOptions) {
		options.Expires = 2 * time.Hour
	})
	if err != nil {
		return "", fmt.Errorf("create S3 image URL: %w", err)
	}
	return result.URL, nil
}

func readImage(src io.Reader, header *multipart.FileHeader) ([]byte, string, error) {
	if header == nil {
		return nil, "", files.ErrInvalidImage
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
	default:
		return nil, "", files.ErrInvalidImage
	}
	data, err := io.ReadAll(io.LimitReader(src, maxImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) < 4 || len(data) > maxImageBytes {
		return nil, "", files.ErrInvalidImage
	}
	return data, ext, nil
}

func objectName(customer, company, kind, ext string) (string, error) {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	parts := []string{slug(customer), slug(company), slug(kind), fmt.Sprintf("%d-%s%s", time.Now().UnixNano(), hex.EncodeToString(random), ext)}
	return strings.Join(parts, "_"), nil
}

func slug(value string) string {
	var out strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			out.WriteRune(r)
		} else if out.Len() > 0 && !strings.HasSuffix(out.String(), "-") {
			out.WriteByte('-')
		}
	}
	return strings.Trim(out.String(), "-")
}

func contentType(ext string) *string {
	value := "image/jpeg"
	switch ext {
	case ".png":
		value = "image/png"
	case ".webp":
		value = "image/webp"
	}
	return &value
}
