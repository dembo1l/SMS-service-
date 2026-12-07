package domain

import (
	"regexp"
	"strings"
)

const (
	Block        = "block"
	Unblock      = "unblock"
	Unknown      = "unknown"
	Parsed       = "parsed"
	ManualReview = "manual_review"

	lastDigits = 4
)

type Matches struct {
	Operation  string
	CardCount  int
	PhoneCount int
	CardLast4  string
	PhoneLast4 string
}

type Result struct {
	Operation  string
	CardLast4  string
	PhoneLast4 string
	Status     string
}

type ModelPort interface {
	Extract(text string) (Matches, error)
}

type LogEvent struct {
	RequestID  uint64 `json:"request_id"`
	HTTPCode   int    `json:"http_code"`
	Outcome    string `json:"outcome"`
	DurationMS int64  `json:"duration_ms"`
}

type LogPort interface {
	Write(event LogEvent) error
}

type MetricsSnapshot struct {
	RequestsTotal     uint64
	ManualReviewTotal uint64
	ErrorsTotal       uint64
}

type MetricsPort interface {
	Observe(code int, outcome string)
	Snapshot() MetricsSnapshot
}

var (
	words          = regexp.MustCompile(`\p{L}+`)
	numberSequence = regexp.MustCompile(`\+?[0-9]+(?:[ -][0-9]+)*`)
	fullCard       = regexp.MustCompile(`^(?:[0-9]{16}|[0-9]{4}(?:[ -][0-9]{4}){3})$`)
	shortCard      = regexp.MustCompile(`(?:^|[^\p{L}\p{N}])карт(?:а|у|ы|е|ой)?[ \t]*(?:№[ \t]*)?(?:\*+[ \t]*)?$`)
	phone          = regexp.MustCompile(`^(?:\+?7|8)(?:[0-9]{10}|[ -][0-9]{3}[ -][0-9]{3}[ -][0-9]{2}[ -][0-9]{2})$`)
	removeSpaces   = strings.NewReplacer(" ", "", "-", "")
)

func FindMatches(text string) Matches {
	lower := strings.ToLower(text)
	matches := Matches{Operation: findOperation(lower)}
	for _, span := range numberSequence.FindAllStringIndex(lower, -1) {
		number := lower[span[0]:span[1]]
		digits := removeSpaces.Replace(number)
		switch {
		case fullCard.MatchString(number), len(number) == lastDigits && shortCard.MatchString(lower[:span[0]]):
			matches.CardCount++
			matches.CardLast4 = digits[len(digits)-lastDigits:]
		case phone.MatchString(number):
			matches.PhoneCount++
			matches.PhoneLast4 = digits[len(digits)-lastDigits:]
		}
	}
	return matches
}

func findOperation(text string) string {
	var block, unblock, negation bool
	for _, word := range words.FindAllString(text, -1) {
		switch word {
		case "заблокируйте", "заблокируй", "заблокировать":
			block = true
		case "разблокируйте", "разблокируй", "разблокировать":
			unblock = true
		case "не":
			negation = true
		}
	}
	if negation || block == unblock {
		return Unknown
	}
	if block {
		return Block
	}
	return Unblock
}
