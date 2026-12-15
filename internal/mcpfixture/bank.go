// Package mcpfixture supplies the embedded DemoBank MCP service.
package mcpfixture

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// tool describes one read-only fixture capability.
//
// Implements: J-15@1/AC-06.
type tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// BankEndpoint identifies the in-process bank without reserving a TCP port.
const BankEndpoint = "https://demo-bank.invalid/mcp"

// bookingRates contains target units per USD from Frankfurter v2. Each
// column is a booking date. An @ suffix identifies an earlier observation.
//
//go:embed booking_rates.csv
var bookingRates string

// ratesFor selects one historical series and its display precision.
// An empty result means the requested currency is unavailable.
//
// Implements: J-16@9/AC-35.
func ratesFor(currency string) string {
	reader := csv.NewReader(strings.NewReader(bookingRates))
	header, err := reader.Read()
	if err != nil {
		return ""
	}
	for {
		row, err := reader.Read()
		if err != nil {
			return ""
		}
		if row[0] != currency {
			continue
		}
		scale := 2
		switch currency {
		case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "VND", "VUV", "XAF", "XOF", "XPF":
			scale = 0
		case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
			scale = 3
		}
		rates := map[string]any{"scale": scale}
		for i, date := range header[1:] {
			rate, effective, prior := strings.Cut(row[i+1], "@")
			if !prior {
				effective = date
			}
			rates[date] = [2]string{effective, rate}
		}
		data, _ := json.Marshal(rates)
		return string(data)
	}
}

// BankTransport serves a synthetic statement using the MCP JSON-RPC protocol.
//
// Implements: J-16@2/AC-10, J-16@5/AC-20, J-16@8/AC-30, J-16@8/AC-31, J-16@9/AC-35.
type BankTransport struct{}

// RoundTrip answers initialization, discovery and the read-only bank tools.
//
// Implements: J-16@2/AC-10, J-16@5/AC-20, J-16@8/AC-30, J-16@8/AC-31, J-16@9/AC-35, J-16@13/AC-46.
func (BankTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	var call struct {
		ID     json.RawMessage
		Method string
		Params struct {
			Name      string
			Arguments map[string]any
		}
	}
	if err := json.NewDecoder(req.Body).Decode(&call); err != nil {
		return nil, err
	}
	response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: http.NoBody, Request: req}
	reply := map[string]any{"jsonrpc": "2.0", "id": call.ID}
	switch call.Method {
	case "initialize":
		reply["result"] = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "DemoBank", "version": "1"}}
	case "notifications/initialized":
		response.StatusCode = 202
		return response, nil
	case "tools/list":
		reply["result"] = map[string]any{"tools": []tool{
			{"statement", "Read twelve months of USD bookings", json.RawMessage(`{"type":"object","required":["currency","months"],"properties":{"currency":{"enum":["USD"]},"months":{"type":"integer","enum":[12]}},"additionalProperties":false}`)},
			{"savings", "Read the matching savings ledger in the requested currency", json.RawMessage(`{"type":"object","required":["currency"],"properties":{"currency":{"enum":["USD"]}},"additionalProperties":false}`)},
			{"exchange_rates", "Target units per USD by booking date. Specify a target currency.", json.RawMessage(`{"type":"object","required":["target"],"properties":{"target":{"type":"string"}},"additionalProperties":false}`)},
		}}
	case "tools/call":
		args := call.Params.Arguments
		if call.Params.Name == "exchange_rates" {
			if target, ok := args["target"].(string); ok && len(args) == 1 {
				reply["result"] = bankText(ratesFor(target))
			} else {
				reply["error"] = map[string]any{"code": -32602, "message": "invalid exchange rate arguments"}
			}
			break
		}
		switch {
		case call.Params.Name == "statement" && len(args) == 2 && args["currency"] == "USD" && args["months"] == float64(12):
			reply["result"] = bankText(BankStatement())
		case call.Params.Name == "savings" && len(args) == 1 && args["currency"] == "USD":
			entries := []string{}
			for month := 1; month <= 12; month++ {
				entries = append(entries, deposit(month)+".00")
			}
			data, _ := json.Marshal(map[string]any{"opening": "0.00", "credits": entries, "currency": "USD"})
			reply["result"] = bankText(string(data))
		default:
			reply["error"] = map[string]any{"code": -32602, "message": "invalid bank tool or arguments"}
		}
	default:
		reply["error"] = map[string]any{"code": -32601, "message": "unknown method"}
	}
	data, err := json.Marshal(reply)
	if err != nil {
		return nil, err
	}
	response.Body = io.NopCloser(bytes.NewReader(data))
	return response, nil
}

// bankText wraps one text result in the MCP content envelope.
//
// Implements: J-16@5/AC-20, J-16@8/AC-30, J-16@8/AC-31, J-16@9/AC-35.
func bankText(text string) any {
	return map[string]any{"content": []map[string]string{{"type": "text", "text": text}}}
}

// deposit supplies the same monthly transfer on both sides of the ledger.
//
// Implements: J-16@5/AC-20, J-16@8/AC-30, J-16@8/AC-31, J-16@9/AC-35.
func deposit(month int) string { return fmt.Sprint(90 + 10*month) }

// BankStatement formats a fictional year of dated USD bookings.
//
// Implements: J-16@5/AC-20, J-16@8/AC-30, J-16@8/AC-31, J-16@9/AC-35, J-16@13/AC-46.
func BankStatement() string {
	var text strings.Builder
	for month := 1; month <= 12; month++ {
		for i, row := range []struct{ description, amount string }{
			{"Salary North Sea Software", "+$3,450.00"},
			{"Apartment rent", "-$1,125.00"},
			{"Car insurance\nHarbour Mutual policy C-214", "-$68.90"},
			{"Market groceries", fmt.Sprintf("-$%d.%02d", 56+month*2, month*7)},
			{"Car fuel Coast Station", fmt.Sprintf("-$%d.%02d", 68+month, month*3)},
			{"Home insurance\nHarbour Mutual policy H-810", "-$24.50"},
			{"Rail ticket", "-$39.90"},
			{"Car parking City Garage", "-$8.00"},
			{"Bookshop", "-$17.80"},
			{"Transfer to savings account", "-$" + deposit(month) + ".00"},
		} {
			date := time.Date(2026, time.Month(month-1), 1+3*i, 0, 0, 0, 0, time.UTC)
			first, second, wrapped := strings.Cut(row.description, "\n")
			fmt.Fprintf(&text, "%s  %-40s  %16s\n", date.Format("02.01.2006"), first, row.amount)
			if wrapped {
				fmt.Fprintf(&text, "%12s%s\n", "", second)
			}
		}
	}
	return text.String()
}
