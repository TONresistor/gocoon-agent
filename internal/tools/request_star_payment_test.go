package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRequestStarPayment_BuildsXTRInvoice(t *testing.T) {
	caller := &fakeAPICaller{result: []byte(`{"message_id":99}`)}
	tool := NewRequestStarPayment(caller)

	out, err := tool.Execute(context.Background(), json.RawMessage(`{
		"chat_id": "123",
		"amount": 50,
		"description": "Coffee for the example"
	}`))
	require.NoError(t, err)
	require.Equal(t, "sendInvoice", caller.gotMethod)

	require.Equal(t, "XTR", caller.gotParams["currency"])
	require.Equal(t, "", caller.gotParams["provider_token"])
	require.EqualValues(t, 123, caller.gotParams["chat_id"])

	prices, ok := caller.gotParams["prices"].([]map[string]any)
	require.True(t, ok, "prices must be a single-item slice")
	require.Len(t, prices, 1, "Stars invoices must carry exactly one LabeledPrice")
	require.EqualValues(t, 50, prices[0]["amount"])

	payload, _ := caller.gotParams["payload"].(string)
	require.Contains(t, payload, StarInvoicePayloadPrefix)
	require.Contains(t, payload, "123:50")

	require.Contains(t, out, `"sent":true`)
	require.Contains(t, out, `"message_id":99`)
}

func TestRequestStarPayment_DefaultsTitle(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewRequestStarPayment(caller)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"chat_id": "5", "amount": 1, "description": "x"
	}`))
	require.NoError(t, err)
	require.Equal(t, "Payment", caller.gotParams["title"])
}

func TestRequestStarPayment_RejectsBadAmount(t *testing.T) {
	for _, amt := range []string{"0", "-3", "1000000"} {
		caller := &fakeAPICaller{}
		tool := NewRequestStarPayment(caller)
		_, err := tool.Execute(context.Background(), json.RawMessage(`{
			"chat_id": "1", "amount": `+amt+`, "description": "x"
		}`))
		require.Error(t, err, "amount=%s should be rejected", amt)
		require.Contains(t, err.Error(), "amount must be between")
		require.Empty(t, caller.gotMethod, "no API call for an invalid amount")
	}
}

func TestRequestStarPayment_RejectsBadChatID(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewRequestStarPayment(caller)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"chat_id": "not-a-number", "amount": 10, "description": "x"
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid chat_id")
	require.Empty(t, caller.gotMethod)
}

func TestRequestStarPayment_RequiresDescription(t *testing.T) {
	caller := &fakeAPICaller{}
	tool := NewRequestStarPayment(caller)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"chat_id": "1", "amount": 10, "description": "   "
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "description is required")
	require.Empty(t, caller.gotMethod)
}

func TestRequestStarPayment_PropagatesCallerError(t *testing.T) {
	caller := &fakeAPICaller{err: errors.New("HTTP 400 CHAT_NOT_FOUND")}
	tool := NewRequestStarPayment(caller)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{
		"chat_id": "1", "amount": 10, "description": "x"
	}`))
	require.Error(t, err)
	require.Contains(t, err.Error(), "CHAT_NOT_FOUND")
}
