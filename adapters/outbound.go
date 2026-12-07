package adapters

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync"

	"smsparser/domain"
)

type RuleBasedModel struct{}

func (RuleBasedModel) Extract(text string) (domain.Matches, error) {
	return domain.FindMatches(text), nil
}

type TechnicalLogger struct {
	output *log.Logger
}

func NewTechnicalLogger(output io.Writer) *TechnicalLogger {
	return &TechnicalLogger{output: log.New(output, "", 0)}
}

func (l *TechnicalLogger) Write(event domain.LogEvent) error {
	line, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return l.output.Output(1, string(line))
}

type Metrics struct {
	mu       sync.Mutex
	counters domain.MetricsSnapshot
}

func (m *Metrics) Observe(code int, outcome string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counters.RequestsTotal++
	if outcome == domain.ManualReview {
		m.counters.ManualReviewTotal++
	}
	// HTTP-коды 4xx и 5xx обозначают ошибку.
	if code >= http.StatusBadRequest {
		m.counters.ErrorsTotal++
	}
}

func (m *Metrics) Snapshot() domain.MetricsSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.counters
}
