package adapters

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"smsparser/application"
	"smsparser/domain"
)

type controller struct {
	parser       application.ParseSMS
	logger       domain.LogPort
	metrics      domain.MetricsPort
	maxTextChars int
	maxBodyBytes int64
	requestID    atomic.Uint64
}

type parseRequest struct {
	Text string `json:"text"`
}

type parseResponse struct {
	Operation  string `json:"operation"`
	CardLast4  string `json:"card_last4,omitempty"`
	PhoneLast4 string `json:"phone_last4,omitempty"`
	Status     string `json:"status"`
}

type metricsResponse struct {
	RequestsTotal     uint64 `json:"requests_total"`
	ManualReviewTotal uint64 `json:"manual_review_total"`
	ErrorsTotal       uint64 `json:"errors_total"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type response struct {
	code    int
	outcome string
	data    any
}

func NewHTTPHandler(parser application.ParseSMS, logger domain.LogPort, metrics domain.MetricsPort,
	maxTextChars int, maxBodyBytes int64,
) http.Handler {
	c := &controller{
		parser: parser, logger: logger, metrics: metrics,
		maxTextChars: maxTextChars, maxBodyBytes: maxBodyBytes,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/parse", c.handleParse)
	mux.HandleFunc("/metrics", c.handleMetrics)
	return mux
}

func (c *controller) handleParse(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	id := c.requestID.Add(1)
	reply := c.parse(w, r)
	c.metrics.Observe(reply.code, reply.outcome)
	event := domain.LogEvent{
		RequestID: id, HTTPCode: reply.code, Outcome: reply.outcome,
		DurationMS: time.Since(started).Milliseconds(),
	}
	if err := c.logger.Write(event); err != nil {
		log.Printf("request_id=%d: не удалось записать технический журнал", id)
	}
	writeJSON(w, reply.code, reply.data)
}

func (c *controller) parse(w http.ResponseWriter, r *http.Request) response {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		return errorReply(http.StatusMethodNotAllowed, "method_not_allowed")
	}
	text, rejected := c.readText(w, r)
	if rejected.code != 0 {
		return rejected
	}
	result, err := c.parser.Execute(text)
	if err != nil {
		return errorReply(http.StatusInternalServerError, "internal_error")
	}
	return response{
		code:    http.StatusOK,
		outcome: result.Status,
		data: parseResponse{
			Operation: result.Operation, CardLast4: result.CardLast4,
			PhoneLast4: result.PhoneLast4, Status: result.Status,
		},
	}
}

func (c *controller) readText(w http.ResponseWriter, r *http.Request) (string, response) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, c.maxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return "", errorReply(http.StatusRequestEntityTooLarge, "body_too_large")
		}
		return "", errorReply(http.StatusBadRequest, "invalid_request")
	}
	var input parseRequest
	if !utf8.Valid(body) || json.Unmarshal(body, &input) != nil {
		return "", errorReply(http.StatusBadRequest, "invalid_request")
	}
	text := strings.TrimSpace(input.Text)
	if text == "" || utf8.RuneCountInString(text) > c.maxTextChars {
		return "", errorReply(http.StatusBadRequest, "invalid_text")
	}
	return text, response{}
}

func (c *controller) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, errorResponse{Error: "method_not_allowed"})
		return
	}
	counts := c.metrics.Snapshot()
	writeJSON(w, http.StatusOK, metricsResponse{
		RequestsTotal:     counts.RequestsTotal,
		ManualReviewTotal: counts.ManualReviewTotal,
		ErrorsTotal:       counts.ErrorsTotal,
	})
}

func errorReply(code int, reason string) response {
	return response{code: code, outcome: reason, data: errorResponse{Error: reason}}
}

func writeJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Print("не удалось отправить JSON-ответ")
	}
}
