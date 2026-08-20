package telegram

import (
	"encoding/json"
	"testing"
)

func TestParseSuccessfulPayment_Present(t *testing.T) {
	raw := json.RawMessage(`{
		"message_id": 7,
		"chat": {"id": 123},
		"from": {"id": 456},
		"successful_payment": {
			"currency": "XTR",
			"total_amount": 50,
			"invoice_payload": "mda-star:123:50",
			"telegram_payment_charge_id": "ch_abc"
		}
	}`)
	info, ok := parseSuccessfulPayment(raw)
	if !ok {
		t.Fatal("expected a successful_payment to be detected")
	}
	if info.ChatID != 123 || info.UserID != 456 {
		t.Errorf("chat/user mismatch: %+v", info)
	}
	if info.Currency != "XTR" || info.TotalAmount != 50 {
		t.Errorf("currency/amount mismatch: %+v", info)
	}
	if info.TelegramPaymentCharge != "ch_abc" {
		t.Errorf("charge id mismatch: %+v", info)
	}
}

func TestParseSuccessfulPayment_AbsentOrBad(t *testing.T) {

	if _, ok := parseSuccessfulPayment(msgJSON(1, 2, 3, "hello")); ok {
		t.Error("plain message must not be treated as a payment")
	}

	if _, ok := parseSuccessfulPayment(json.RawMessage(`not-json`)); ok {
		t.Error("bad json must not be treated as a payment")
	}
}

func TestPreCheckoutQueryRaw_Parses(t *testing.T) {
	raw := json.RawMessage(`{
		"id": "q1",
		"from": {"id": 9},
		"currency": "XTR",
		"total_amount": 25,
		"invoice_payload": "mda-star:9:25"
	}`)
	var q preCheckoutQueryRaw
	if err := json.Unmarshal(raw, &q); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if q.ID != "q1" || q.From.ID != 9 || q.TotalAmount != 25 || q.InvoicePayload != "mda-star:9:25" {
		t.Errorf("parsed fields mismatch: %+v", q)
	}
	if q.Currency != "XTR" {
		t.Errorf("currency mismatch: %q", q.Currency)
	}
}
