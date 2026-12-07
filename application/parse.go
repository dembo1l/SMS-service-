package application

import (
	"fmt"

	"smsparser/domain"
)

type ParseSMS struct {
	Model domain.ModelPort
}

func (uc ParseSMS) Execute(text string) (domain.Result, error) {
	matches, err := uc.Model.Extract(text)
	if err != nil {
		return domain.Result{}, fmt.Errorf("извлечь данные SMS: %w", err)
	}
	result := domain.Result{Operation: matches.Operation, Status: domain.ManualReview}
	if matches.CardCount == 1 {
		result.CardLast4 = matches.CardLast4
	}
	if matches.PhoneCount == 1 {
		result.PhoneLast4 = matches.PhoneLast4
	}
	if matches.Operation != domain.Unknown && matches.CardCount == 1 && matches.PhoneCount <= 1 {
		result.Status = domain.Parsed
	}
	return result, nil
}
