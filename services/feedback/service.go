package feedback

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"strings"

	"visitor-demo-management-backend/models"
	feedbackRepo "visitor-demo-management-backend/repositories/feedback"
	"visitor-demo-management-backend/utils/files"
	"visitor-demo-management-backend/utils/storage"
)

var (
	ErrInvalidFeedback    = errors.New("feedback must include a presenter, valid outcome, and all 10 answers")
	ErrInvalidDemoPhoto   = errors.New("attach a JPG, PNG, or WEBP demonstration photo no larger than 5 MB")
	ErrVisitorNotEligible = errors.New("select a visitor who requested a demo and does not already have a completed demo")
	ErrFeedbackNotFound   = errors.New("feedback record not found")
)

type Service struct {
	repository *feedbackRepo.Repository
	images     *storage.Images
}

func NewService(db *sql.DB, images *storage.Images) *Service {
	return &Service{repository: feedbackRepo.NewRepository(db), images: images}
}

func (service *Service) EligibleVisitors(ctx context.Context) ([]models.VisitorSummary, error) {
	return service.repository.ListEligibleVisitors(ctx)
}

func (service *Service) Create(ctx context.Context, in models.CreateFeedbackRequest, image io.Reader, header *multipart.FileHeader) (int64, error) {
	in.PresenterName = strings.TrimSpace(in.PresenterName)
	if err := validate(in, header); err != nil {
		return 0, err
	}

	customerName, companyName, err := service.repository.VisitorNames(ctx, in.VisitorID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrVisitorNotEligible
	}
	if err != nil {
		return 0, err
	}

	imagePath, err := service.images.Save(ctx, storage.FeedbackPicsPrefix, customerName, companyName, "demo", image, header)
	if err != nil {
		if errors.Is(err, files.ErrInvalidImage) {
			return 0, ErrInvalidDemoPhoto
		}
		return 0, fmt.Errorf("save demo photo: %w", err)
	}

	feedbackID, err := service.repository.Create(ctx, in, imagePath)
	if err != nil {
		_ = service.images.Remove(ctx, imagePath)
		if errors.Is(err, feedbackRepo.ErrVisitorNotEligible) || errors.Is(err, sql.ErrNoRows) {
			return 0, ErrVisitorNotEligible
		}
		return 0, err
	}
	return feedbackID, nil
}

func (service *Service) List(ctx context.Context, query, presenter string) ([]models.FeedbackListItem, error) {
	return service.repository.List(ctx, query, presenter)
}

func (service *Service) Get(ctx context.Context, id int) (models.FeedbackDetail, error) {
	item, err := service.repository.Get(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return models.FeedbackDetail{}, ErrFeedbackNotFound
	}
	if err != nil {
		return models.FeedbackDetail{}, err
	}
	for i := range item.Images {
		item.Images[i], err = service.images.URL(ctx, item.Images[i])
		if err != nil {
			return models.FeedbackDetail{}, err
		}
	}
	return item, nil
}

func validate(in models.CreateFeedbackRequest, header *multipart.FileHeader) error {
	in.PresenterName = strings.TrimSpace(in.PresenterName)
	if in.VisitorID < 1 || in.PresenterName == "" || header == nil ||
		(in.DemoStatus != "given" && in.DemoStatus != "not_given") || len(in.Answers) != 10 {
		return ErrInvalidFeedback
	}
	for i, answer := range in.Answers {
		if answer.ID != i+1 || strings.TrimSpace(answer.Prompt) == "" || strings.TrimSpace(answer.Answer) == "" {
			return ErrInvalidFeedback
		}
	}
	return nil
}
