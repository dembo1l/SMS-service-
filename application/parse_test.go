package application

import (
	"errors"
	"testing"

	"smsparser/domain"
)

type modelStub struct {
	matches domain.Matches
	err     error
}

func (s modelStub) Extract(string) (domain.Matches, error) {
	return s.matches, s.err
}

func TestParseSMS(t *testing.T) {
	for _, test := range []struct {
		name    string
		matches domain.Matches
		want    domain.Result
	}{
		{
			"одна карта",
			domain.Matches{Operation: domain.Block, CardCount: 1, CardLast4: "1234"},
			domain.Result{Operation: domain.Block, CardLast4: "1234", Status: domain.Parsed},
		},
		{
			"две карты",
			domain.Matches{Operation: domain.Block, CardCount: 2, CardLast4: "4321"},
			domain.Result{Operation: domain.Block, Status: domain.ManualReview},
		},
		{
			"два телефона",
			domain.Matches{Operation: domain.Block, CardCount: 1, CardLast4: "1234", PhoneCount: 2, PhoneLast4: "0007"},
			domain.Result{Operation: domain.Block, CardLast4: "1234", Status: domain.ManualReview},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			uc := ParseSMS{Model: modelStub{matches: test.matches}}
			got, err := uc.Execute("учебный запрос")
			if err != nil || got != test.want {
				t.Fatalf("получили %+v и %v, ожидали %+v", got, err, test.want)
			}
		})
	}
}

func TestParseSMSModelError(t *testing.T) {
	failure := errors.New("сбой адаптера")
	uc := ParseSMS{Model: modelStub{err: failure}}
	if _, err := uc.Execute("учебный запрос"); !errors.Is(err, failure) {
		t.Fatalf("потеряли ошибку адаптера: %v", err)
	}
}
