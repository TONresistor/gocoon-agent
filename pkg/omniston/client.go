package omniston

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/coder/websocket"
)

const MainnetWSURL = "wss://omni-ws.ston.fi"

const (
	methodQuote      = "stonfi.omni.v1beta8.QuoteRpc.Quote"
	methodQuoteUnsub = "stonfi.omni.v1beta8.QuoteRpc.Quote.unsubscribe"
	methodBuildSwap  = "stonfi.omni.v1beta8.TonRpc.BuildSwap"
	methodTrackSwap  = "stonfi.omni.v1beta8.SwapRpc.Track"
	methodTrackUnsub = "stonfi.omni.v1beta8.SwapRpc.Track.unsubscribe"
)

var ErrNoQuote = errors.New("omniston: no quote available for this pair/amount")

type Client struct{ url string }

func New(url string) *Client {
	if url == "" {
		url = MainnetWSURL
	}
	return &Client{url: url}
}

type Conn struct {
	ws *websocket.Conn
	id uint64
}

func (c *Client) Dial(ctx context.Context) (*Conn, error) {
	ws, _, err := websocket.Dial(ctx, c.url, nil)
	if err != nil {
		return nil, fmt.Errorf("omniston: dial %s: %w", c.url, err)
	}
	ws.SetReadLimit(1 << 20)
	return &Conn{ws: ws}, nil
}

func (cn *Conn) Close() error { return cn.ws.Close(websocket.StatusNormalClosure, "") }

func (cn *Conn) nextID() uint64 { cn.id++; return cn.id }

type rpcOut struct {
	JSONRPC string `json:"jsonrpc"`
	ID      uint64 `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type rpcIn struct {
	ID     *uint64         `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *rpcErr         `json:"error"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcErr) Error() string { return fmt.Sprintf("omniston rpc error %d: %s", e.Code, e.Message) }

type streamNote struct {
	Subscription json.Number     `json:"subscription"`
	Result       json.RawMessage `json:"result"`
	Error        *rpcErr         `json:"error"`
}

func (cn *Conn) write(ctx context.Context, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return cn.ws.Write(ctx, websocket.MessageText, b)
}

func (cn *Conn) read(ctx context.Context) (*rpcIn, error) {
	_, b, err := cn.ws.Read(ctx)
	if err != nil {
		return nil, err
	}
	var m rpcIn
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("omniston: decode frame: %w", err)
	}
	return &m, nil
}

func (cn *Conn) Quote(ctx context.Context, req *QuoteRequest) (*Quote, error) {
	if err := cn.write(ctx, rpcOut{JSONRPC: "2.0", ID: cn.nextID(), Method: methodQuote, Params: req}); err != nil {
		return nil, fmt.Errorf("omniston: quote subscribe: %w", err)
	}

	for {
		m, err := cn.read(ctx)
		if err != nil {
			return nil, err
		}
		if m.Error != nil {
			return nil, m.Error
		}
		if m.Method == methodQuote+".closed" {
			return nil, fmt.Errorf("omniston: quote stream closed by server")
		}
		if m.Method != methodQuote || len(m.Params) == 0 {
			continue
		}
		var note streamNote
		if err := json.Unmarshal(m.Params, &note); err != nil {
			continue
		}
		if note.Error != nil {
			return nil, note.Error
		}
		if len(note.Result) == 0 {
			continue
		}
		var ev QuoteEvent
		if err := json.Unmarshal(note.Result, &ev); err != nil {
			continue
		}
		switch {
		case ev.QuoteUpdated != nil:
			_ = cn.unsubscribe(ctx, methodQuoteUnsub, note.Subscription)
			return ev.QuoteUpdated, nil
		case ev.NoQuote != nil:
			_ = cn.unsubscribe(ctx, methodQuoteUnsub, note.Subscription)
			return nil, ErrNoQuote
		}
	}
}

func (cn *Conn) unsubscribe(ctx context.Context, method string, sub json.Number) error {
	return cn.write(ctx, rpcOut{
		JSONRPC: "2.0", ID: cn.nextID(), Method: method,
		Params: []json.Number{sub},
	})
}

func (cn *Conn) BuildSwap(ctx context.Context, req *BuildSwapRequest) (*TonTransaction, error) {
	id := cn.nextID()
	if err := cn.write(ctx, rpcOut{JSONRPC: "2.0", ID: id, Method: methodBuildSwap, Params: req}); err != nil {
		return nil, fmt.Errorf("omniston: build_swap: %w", err)
	}
	for {
		m, err := cn.read(ctx)
		if err != nil {
			return nil, err
		}
		if m.Error != nil {
			return nil, m.Error
		}
		if m.ID != nil && *m.ID == id {
			var tx TonTransaction
			if err := json.Unmarshal(m.Result, &tx); err != nil {
				return nil, fmt.Errorf("omniston: build_swap decode: %w", err)
			}
			return &tx, nil
		}
	}
}

func (cn *Conn) TrackSwap(ctx context.Context, req *TrackSwapRequest) (*SwapProgress, error) {
	if req == nil || req.QuoteId == "" || req.TraderAddress.Ton == "" || req.OutgoingTxQuery == "" {
		return nil, fmt.Errorf("omniston: track_swap: quote_id, trader_address and outgoing_tx_query are required")
	}
	if err := cn.write(ctx, rpcOut{JSONRPC: "2.0", ID: cn.nextID(), Method: methodTrackSwap, Params: req}); err != nil {
		return nil, fmt.Errorf("omniston: track_swap subscribe: %w", err)
	}

	for {
		m, err := cn.read(ctx)
		if err != nil {
			return nil, err
		}
		if m.Error != nil {
			return nil, m.Error
		}
		if m.Method == methodTrackSwap+".closed" {
			return nil, fmt.Errorf("omniston: track_swap stream closed by server")
		}
		if m.Method != methodTrackSwap || len(m.Params) == 0 {
			continue
		}
		var note streamNote
		if err := json.Unmarshal(m.Params, &note); err != nil {
			continue
		}
		if note.Error != nil {
			return nil, note.Error
		}
		if len(note.Result) == 0 {
			continue
		}
		var ev SwapProgressEvent
		if err := json.Unmarshal(note.Result, &ev); err != nil || ev.Progress == nil {
			continue
		}
		if ev.Progress.Status.Terminal() {
			_ = cn.unsubscribe(ctx, methodTrackUnsub, note.Subscription)
			return ev.Progress, nil
		}
	}
}
