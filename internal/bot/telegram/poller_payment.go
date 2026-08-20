package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

type preCheckoutQueryRaw struct {
	ID   string `json:"id"`
	From struct {
		ID int64 `json:"id"`
	} `json:"from"`
	Currency       string `json:"currency"`
	TotalAmount    int64  `json:"total_amount"`
	InvoicePayload string `json:"invoice_payload"`
}

func (p *Poller) dispatchPreCheckoutQuery(ctx context.Context, raw json.RawMessage) {
	var q preCheckoutQueryRaw
	if err := json.Unmarshal(raw, &q); err != nil {
		p.logger.Warn("poller: parse pre_checkout_query failed", "err", err)
		return
	}
	if q.ID == "" {
		p.logger.Warn("poller: pre_checkout_query missing id")
		return
	}
	if q.Currency != "XTR" {
		p.logger.Warn("poller: rejecting non-XTR pre_checkout_query",
			"id", q.ID, "currency", q.Currency, "payload", q.InvoicePayload)
		if err := p.answerPreCheckoutQuery(ctx, q.ID, false, "unsupported payment type"); err != nil {
			p.logger.Error("poller: answerPreCheckoutQuery (reject) failed", "err", err, "id", q.ID)
		}
		return
	}
	p.logger.Info("poller: pre_checkout_query received",
		"id", q.ID, "user", q.From.ID, "amount", q.TotalAmount, "payload", q.InvoicePayload)
	if err := p.answerPreCheckoutQuery(ctx, q.ID, true, ""); err != nil {
		p.logger.Error("poller: answerPreCheckoutQuery failed", "err", err, "id", q.ID)
	}
}

type successfulPaymentInfo struct {
	ChatID                int64
	UserID                int64
	Currency              string
	TotalAmount           int64
	InvoicePayload        string
	TelegramPaymentCharge string
}

func parseSuccessfulPayment(raw json.RawMessage) (successfulPaymentInfo, bool) {

	if !bytes.Contains(raw, []byte(`"successful_payment"`)) {
		return successfulPaymentInfo{}, false
	}
	var m struct {
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		From *struct {
			ID int64 `json:"id"`
		} `json:"from"`
		SuccessfulPayment *struct {
			Currency                string `json:"currency"`
			TotalAmount             int64  `json:"total_amount"`
			InvoicePayload          string `json:"invoice_payload"`
			TelegramPaymentChargeID string `json:"telegram_payment_charge_id"`
		} `json:"successful_payment"`
	}
	if err := json.Unmarshal(raw, &m); err != nil || m.SuccessfulPayment == nil {
		return successfulPaymentInfo{}, false
	}
	info := successfulPaymentInfo{
		ChatID:                m.Chat.ID,
		Currency:              m.SuccessfulPayment.Currency,
		TotalAmount:           m.SuccessfulPayment.TotalAmount,
		InvoicePayload:        m.SuccessfulPayment.InvoicePayload,
		TelegramPaymentCharge: m.SuccessfulPayment.TelegramPaymentChargeID,
	}
	if m.From != nil {
		info.UserID = m.From.ID
	}
	return info, true
}

func (p *Poller) handleSuccessfulPayment(_ context.Context, info successfulPaymentInfo) {
	p.logger.Info("poller: successful_payment received",
		"chat", info.ChatID,
		"user", info.UserID,
		"currency", info.Currency,
		"amount", info.TotalAmount,
		"payload", info.InvoicePayload,
		"charge_id", info.TelegramPaymentCharge)
}

func (p *Poller) answerPreCheckoutQuery(ctx context.Context, id string, ok bool, errMsg string) error {
	body := map[string]any{"pre_checkout_query_id": id, "ok": ok}
	if !ok && errMsg != "" {
		body["error_message"] = errMsg
	}
	buf, _ := json.Marshal(body)
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/answerPreCheckoutQuery",
		url.PathEscape(p.token))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		return sanitizeTransportErr("answerPreCheckoutQuery", err)
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("answerPreCheckoutQuery http %d: %s", resp.StatusCode, string(respBody))
	}
	var env struct {
		OK   bool   `json:"ok"`
		Desc string `json:"description"`
	}
	if err := json.Unmarshal(respBody, &env); err != nil {
		return fmt.Errorf("answerPreCheckoutQuery decode: %w", err)
	}
	if !env.OK {
		return fmt.Errorf("answerPreCheckoutQuery: %s", env.Desc)
	}
	return nil
}
