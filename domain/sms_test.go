package domain_test

import (
	"testing"

	"smsparser/domain"
)

func TestFindMatches(t *testing.T) {
	tests := []struct {
		name string
		sms  string
		want domain.Matches
	}{
		{
			name: "четыре цифры карты из задания",
			sms:  "Заблокируйте карту 1234, потерял",
			want: domain.Matches{Operation: domain.Block, CardCount: 1, CardLast4: "1234"},
		},
		{
			name: "полный номер с пробелами и нулями в конце",
			sms:  "РАЗБЛОКИРУЙТЕ карту 0000 0000 0000 0007",
			want: domain.Matches{Operation: domain.Unblock, CardCount: 1, CardLast4: "0007"},
		},
		{
			name: "полный номер без разделителей и телефон",
			sms:  "Заблокируйте карту 0000000000005678, телефон 80000000007",
			want: domain.Matches{Operation: domain.Block, CardCount: 1, CardLast4: "5678", PhoneCount: 1, PhoneLast4: "0007"},
		},
		{
			name: "маскированное окончание карты",
			sms:  "Заблокируйте карту № ****7890",
			want: domain.Matches{Operation: domain.Block, CardCount: 1, CardLast4: "7890"},
		},
		{
			name: "четыре цифры без контекста карты",
			sms:  "Заблокируйте карту, код 1234",
			want: domain.Matches{Operation: domain.Block},
		},
		{
			name: "семнадцать цифр без частичных совпадений",
			sms:  "Заблокируйте карту 80000000000005678",
			want: domain.Matches{Operation: domain.Block},
		},
		{
			name: "телефон с неподдерживаемым префиксом",
			sms:  "Заблокируйте карту 1234, телефон +6 000 000 00 07",
			want: domain.Matches{Operation: domain.Block, CardCount: 1, CardLast4: "1234"},
		},
		{
			name: "команда с отрицанием",
			sms:  "Не заблокируйте карту 1234",
			want: domain.Matches{Operation: domain.Unknown, CardCount: 1, CardLast4: "1234"},
		},
		{
			name: "две разные команды",
			sms:  "Заблокируйте или разблокируйте карту 1234",
			want: domain.Matches{Operation: domain.Unknown, CardCount: 1, CardLast4: "1234"},
		},
		{
			name: "пустой текст",
			want: domain.Matches{Operation: domain.Unknown},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := domain.FindMatches(test.sms)
			if got != test.want {
				t.Fatalf("получили %+v, ожидали %+v", got, test.want)
			}
		})
	}
}
