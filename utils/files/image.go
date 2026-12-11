package files

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrInvalidImage = errors.New("image must be JPG, PNG or WEBP and 5 MB or smaller")

func sanitizeSlug(s, fallback string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return fallback
	}
	return out
}

// SaveImage validates and stores an uploaded image in uploadDir named with customer and company.
func SaveImage(uploadDir, customerName, companyName, kind string, src io.Reader, header *multipart.FileHeader) (string, error) {
	ext := strings.ToLower(filepath.Ext(header.Filename))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
	default:
		return "", fmt.Errorf("%w", ErrInvalidImage)
	}

	data, err := io.ReadAll(io.LimitReader(src, 5<<20+1))
	if err != nil {
		return "", err
	}
	if len(data) > 5<<20 {
		return "", fmt.Errorf("%w", ErrInvalidImage)
	}
	if len(data) < 4 {
		return "", fmt.Errorf("%w", ErrInvalidImage)
	}

	custSlug := sanitizeSlug(customerName, "visitor")
	compSlug := sanitizeSlug(companyName, "company")
	kindSlug := sanitizeSlug(kind, "image")
	name := fmt.Sprintf("%s_%s_%s_%d%s", custSlug, compSlug, kindSlug, time.Now().UnixNano(), ext)

	if err = os.WriteFile(filepath.Join(uploadDir, name), data, 0644); err != nil {
		return "", err
	}
	return "/uploads/" + name, nil
}

// RemoveImage removes a previously saved image from the configured upload directory.
func RemoveImage(uploadDir, imagePath string) error {
	name := strings.TrimPrefix(imagePath, "/uploads/")
	if name == imagePath || name == "" || filepath.Base(name) != name {
		return fmt.Errorf("invalid uploaded image path")
	}
	err := os.Remove(filepath.Join(uploadDir, name))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
