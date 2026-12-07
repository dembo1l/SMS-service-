package adapters

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"smsparser/application"
	"smsparser/domain"
)

func send(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

func TestParseHTTP(t *testing.T) {
	handler := NewHTTPHandler(application.ParseSMS{Model: RuleBasedModel{}}, NewTechnicalLogger(io.Discard), &Metrics{}, 480, 4096)
	maxText := `{"text":"` + strings.Repeat("а", 480) + `"}`
	maxBody := maxText + strings.Repeat(" ", 4096-len(maxText))
	for _, test := range []struct {
		name, method, body string
		code               int
		want               string
	}{
		{"пример из задания", "POST", `{"text":"Заблокируйте карту 1234, потерял"}`, 200, `{"operation":"block","card_last4":"1234","status":"parsed"}`},
		{"полный номер и телефон", "POST", `{"text":"РАЗБЛОКИРУЙТЕ карту 0000-0000-0000-5678, тел. +7 000 000 00 07"}`, 200, `{"operation":"unblock","card_last4":"5678","phone_last4":"0007","status":"parsed"}`},
		{"посторонний код", "POST", `{"text":"Заблокируйте карту, код 1234"}`, 200, `{"operation":"block","status":"manual_review"}`},
		{"две карты", "POST", `{"text":"Заблокируйте карту 1234 и карту 4321"}`, 200, `{"operation":"block","status":"manual_review"}`},
		{"отрицание", "POST", `{"text":"Не заблокируйте карту 1234"}`, 200, `{"operation":"unknown","card_last4":"1234","status":"manual_review"}`},
		{"две команды", "POST", `{"text":"Заблокируйте или разблокируйте карту 1234"}`, 200, `{"operation":"unknown","card_last4":"1234","status":"manual_review"}`},
		{"допустимая верхняя граница", "POST", maxBody, 200, `{"operation":"unknown","status":"manual_review"}`},
		{"длинный текст", "POST", `{"text":"` + strings.Repeat("а", 481) + `"}`, 400, `{"error":"invalid_text"}`},
		{"большое тело", "POST", maxBody + " ", 413, `{"error":"body_too_large"}`},
		{"неверный JSON", "POST", "{", 400, `{"error":"invalid_request"}`},
		{"неверный UTF-8", "POST", "{\"text\":\"\xff\"}", 400, `{"error":"invalid_request"}`},
		{"число вместо текста", "POST", `{"text":1234}`, 400, `{"error":"invalid_request"}`},
		{"пустой текст", "POST", `{"text":" "}`, 400, `{"error":"invalid_text"}`},
		{"неверный метод", "GET", "", 405, `{"error":"method_not_allowed"}`},
		{"успех после ошибок", "POST", `{"text":"Заблокируйте карту 1234"}`, 200, `{"operation":"block","card_last4":"1234","status":"parsed"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			reply := send(handler, test.method, "/parse", test.body)
			if reply.Code != test.code || strings.TrimSpace(reply.Body.String()) != test.want {
				t.Fatalf("получили HTTP %d и %s, ожидали HTTP %d и %s", reply.Code, reply.Body.String(), test.code, test.want)
			}
			if reply.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("ответ с результатом разбора не должен кэшироваться")
			}
			if test.code == http.StatusMethodNotAllowed && reply.Header().Get("Allow") != http.MethodPost {
				t.Fatal("ожидали Allow: POST")
			}
		})
	}
}

type failingModel struct{}

func (failingModel) Extract(string) (domain.Matches, error) {
	return domain.Matches{}, errors.New("техническая причина сбоя")
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("журнал недоступен")
}

func TestAdapterErrors(t *testing.T) {
	const body = `{"text":"Заблокируйте карту 1234"}`
	failedModel := NewHTTPHandler(application.ParseSMS{Model: failingModel{}}, NewTechnicalLogger(io.Discard), &Metrics{}, 480, 4096)
	reply := send(failedModel, "POST", "/parse", body)
	if reply.Code != 500 || strings.TrimSpace(reply.Body.String()) != `{"error":"internal_error"}` {
		t.Fatalf("ожидали общую ошибку 500, получили %d и %s", reply.Code, reply.Body.String())
	}

	failedLog := NewHTTPHandler(application.ParseSMS{Model: RuleBasedModel{}}, NewTechnicalLogger(failingWriter{}), &Metrics{}, 480, 4096)
	reply = send(failedLog, "POST", "/parse", body)
	if reply.Code != 200 || !strings.Contains(reply.Body.String(), `"status":"parsed"`) {
		t.Fatalf("сбой журнала помешал обработке: %d и %s", reply.Code, reply.Body.String())
	}
}

func TestParallelRequestsAndLogs(t *testing.T) {
	var journal bytes.Buffer
	handler := NewHTTPHandler(application.ParseSMS{Model: RuleBasedModel{}}, NewTechnicalLogger(&journal), &Metrics{}, 480, 4096)
	const requestCount = 12
	const text = "Заблокируйте карту 0000-0000-0000-5678, потерял"
	var work sync.WaitGroup
	for range requestCount {
		work.Add(1)
		go func() {
			defer work.Done()
			reply := send(handler, "POST", "/parse", `{"text":"`+text+`"}`)
			if reply.Code != 200 || !strings.Contains(reply.Body.String(), `"card_last4":"5678"`) {
				t.Errorf("ответ на параллельный запрос: %d и %s", reply.Code, reply.Body.String())
			}
		}()
	}
	work.Wait()
	send(handler, "POST", "/parse", `{"text":"Заблокируйте, потерял"}`)
	send(handler, "POST", "/parse", "{")
	reply := send(handler, "GET", "/metrics", "")
	var got metricsResponse
	want := metricsResponse{RequestsTotal: requestCount + 2, ManualReviewTotal: 1, ErrorsTotal: 1}
	if err := json.Unmarshal(reply.Body.Bytes(), &got); err != nil || reply.Code != 200 || got != want {
		t.Fatalf("неверные метрики: %d и %s", reply.Code, reply.Body.String())
	}
	lines := strings.Split(strings.TrimSpace(journal.String()), "\n")
	if len(lines) != requestCount+2 {
		t.Fatalf("неверное число строк журнала: %d", len(lines))
	}
	ids := make(map[uint64]bool)
	for _, line := range lines {
		var event domain.LogEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil || event.RequestID == 0 || ids[event.RequestID] {
			t.Fatalf("ошибка или повтор идентификатора в журнале: %s", line)
		}
		ids[event.RequestID] = true
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &fields); err != nil || len(fields) != 4 ||
			fields["request_id"] == nil || fields["http_code"] == nil ||
			fields["outcome"] == nil || fields["duration_ms"] == nil {
			t.Fatalf("ожидали только четыре технических поля: %s", line)
		}
		if event.Outcome != domain.Parsed && event.Outcome != domain.ManualReview && event.Outcome != "invalid_request" {
			t.Fatalf("в журнале неожиданный итог: %s", line)
		}
	}
}
