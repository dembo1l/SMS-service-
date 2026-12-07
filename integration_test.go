package main

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"smsparser/domain"
)

func TestServiceRequestsMetricsAndLog(t *testing.T) {
	cfg, _, err := loadConfig("config.json")
	if err != nil {
		t.Fatal(err)
	}
	example, err := os.ReadFile("example.json")
	if err != nil {
		t.Fatal(err)
	}
	var journal bytes.Buffer
	handler := newServiceHandler(cfg, &journal)

	const firstCard = "0000000000005678"
	const secondCard = "0000000000004321"
	const ambiguousSMS = "Заблокируйте карту " + firstCard + " и карту " + secondCard
	for _, test := range []struct {
		name string
		body string
		code int
		want map[string]string
	}{
		{
			name: "пример из задания",
			body: string(example),
			code: http.StatusOK,
			want: map[string]string{"operation": "block", "card_last4": "1234", "status": "parsed"},
		},
		{
			name: "две карты",
			body: `{"text":"` + ambiguousSMS + `"}`,
			code: http.StatusOK,
			want: map[string]string{"operation": "block", "status": "manual_review"},
		},
		{
			name: "некорректный JSON",
			body: "{",
			code: http.StatusBadRequest,
			want: map[string]string{"error": "invalid_request"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			reply := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/parse", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(reply, request)
			checkJSONResponse(t, reply, test.code, test.want)
		})
	}

	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	var counts map[string]int
	wantCounts := map[string]int{"requests_total": 3, "manual_review_total": 1, "errors_total": 1}
	if err := json.Unmarshal(reply.Body.Bytes(), &counts); err != nil || reply.Code != 200 || !maps.Equal(counts, wantCounts) {
		t.Fatalf("неверные метрики: HTTP %d и %s", reply.Code, reply.Body.String())
	}

	logText := journal.String()
	if strings.Contains(logText, firstCard) || strings.Contains(logText, secondCard) || strings.Contains(logText, "потерял") {
		t.Fatalf("в журнал попали данные SMS: %s", logText)
	}
	lines := strings.Split(strings.TrimSpace(logText), "\n")
	if len(lines) != 3 {
		t.Fatalf("ожидали три записи журнала, получили %d", len(lines))
	}
	wantCodes := []int{200, 200, 400}
	wantOutcomes := []string{domain.Parsed, domain.ManualReview, "invalid_request"}
	for i, line := range lines {
		var event domain.LogEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil ||
			event.HTTPCode != wantCodes[i] || event.Outcome != wantOutcomes[i] || event.RequestID != uint64(i+1) {
			t.Fatalf("неверная запись журнала запроса %d: %s", i+1, line)
		}
	}
}

func TestServiceUsesLimitsFromConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	const contents = `{"address":"127.0.0.1:8080","max_text_chars":4,"max_body_bytes":64,"http_timeout":"5s"}`
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		body string
		code int
		want map[string]string
	}{
		{
			name: "пять символов превышают лимит",
			body: `{"text":"карта"}`,
			code: http.StatusBadRequest,
			want: map[string]string{"error": "invalid_text"},
		},
		{
			name: "ровно четыре символа",
			body: `{"text":"тест"}`,
			code: http.StatusOK,
			want: map[string]string{"operation": "unknown", "status": "manual_review"},
		},
		{
			name: "превышение лимита тела",
			body: `{"text":"тест"}` + strings.Repeat(" ", 64),
			code: http.StatusRequestEntityTooLarge,
			want: map[string]string{"error": "body_too_large"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := newServiceHandler(cfg, io.Discard)
			reply := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/parse", strings.NewReader(test.body))
			request.Header.Set("Content-Type", "application/json")
			handler.ServeHTTP(reply, request)
			checkJSONResponse(t, reply, test.code, test.want)
		})
	}
}

func checkJSONResponse(t *testing.T, reply *httptest.ResponseRecorder, code int, want map[string]string) {
	t.Helper()
	var got map[string]string
	if err := json.Unmarshal(reply.Body.Bytes(), &got); err != nil || reply.Code != code || !maps.Equal(got, want) {
		t.Fatalf("получили HTTP %d и %s, ожидали HTTP %d и %v", reply.Code, reply.Body.String(), code, want)
	}
	if reply.Header().Get("Content-Type") != "application/json" {
		t.Fatal("ожидали JSON в ответе")
	}
}
