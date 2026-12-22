package workspace

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/mcpfixture"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
)

// TestBankInteraction drives real MCP requests and both Prompt builders with deterministic model replies.
//
// Verifies: J-16@2/AC-10, J-16@2/AC-11, J-16@2/AC-12, J-17@1/AC-14, J-17@1/AC-16, J-17@1/AC-21, INC-0002/AC-05, J-18@1/AC-14, J-18@1/AC-15, J-18@1/AC-16, J-19@1/AC-03, J-19@1/AC-11, J-19@1/AC-15.
func TestBankInteraction(t *testing.T) {
	t.Run("Model", func(t *testing.T) { checkBank(t, false, false) })
	t.Run("Agent", func(t *testing.T) { checkBank(t, true, false) })
}

// TestBankKiwi optionally searches a public example route through the real MCP client.
//
// Verifies: J-16@8/AC-33.
func TestBankKiwi(t *testing.T) {
	if os.Getenv("STAI_TEST_KIWI") != "1" {
		t.Skip("set STAI_TEST_KIWI=1 to contact Kiwi.com")
	}
	checkBank(t, true, true)
}

// checkBank exercises the documented choice of analyst after reopening the project.
//
// Verifies: J-16@2/AC-11, J-16@4/AC-16, J-16@4/AC-18, J-16@5/AC-23, J-16@7/AC-28, J-16@7/AC-29, J-16@8/AC-33, J-16@9/AC-36, J-16@10/AC-39, J-17@1/AC-10, J-17@1/AC-11, J-17@1/AC-12, J-17@1/AC-14, J-17@1/AC-16, J-17@1/AC-21, INC-0002/AC-05, J-18@1/AC-14, J-18@1/AC-15, J-18@1/AC-16, J-19@1/AC-15.
func checkBank(t *testing.T, useAgent, live bool) {
	if useAgent {
		configureACP(t)
	} else {
		t.Setenv("STAI_ACP_AGENTS", "")
	}
	var rows []map[string]string
	for _, line := range strings.Split(strings.TrimSuffix(mcpfixture.BankStatement(), "\n"), "\n") {
		if strings.HasPrefix(line, "            ") {
			rows[len(rows)-1]["text"] += " " + strings.TrimSpace(line)
			continue
		}
		if len(line) != 70 || !strings.Contains(line[54:], "$") {
			t.Fatal(line)
		}
		date, err := time.Parse("02.01.2006", line[:10])
		check(t, err)
		rows = append(rows, map[string]string{"date": date.Format(time.DateOnly), "text": strings.TrimSpace(line[12:52]), "amount": strings.NewReplacer(",", "", "$", "", "+", "").Replace(strings.TrimSpace(line[54:]))})
	}
	if !strings.Contains(mcpfixture.BankStatement(), "+$3,450.00") || !strings.Contains(mcpfixture.BankStatement(), "-$1,125.00") || len(rows) != 120 || !strings.Contains(rows[2]["text"], "Harbour Mutual") {
		t.Fatal(rows)
	}
	data, err := json.Marshal(map[string]any{"bookings": rows})
	check(t, err)
	calls := 0
	s := NewWithModelExecution(nil, "fixture", func(ctx context.Context, prompt string) (string, error) {
		calls++
		if strings.HasPrefix(prompt, "Task: Prepare Kiwi.com") {
			if !strings.Contains(prompt, "Bremen to Rome") || strings.Contains(prompt, "1860") || strings.Contains(prompt, "Salary") {
				t.Error("wrong direct model input")
			}
			return `{"departureDate":"04/05/2027","returnDate":"11/05/2027","flyFrom":"BRE","flyTo":"ROM"}`, nil
		}
		if strings.HasPrefix(prompt, "Task: Identify the reporting currency") {
			if strings.Contains(prompt, "Salary North Sea") {
				t.Error("currency selection received bookings")
			}
			switch {
			case strings.Contains(prompt, "Current question: show in GBP"):
				return " gbp ", nil
			case strings.Contains(prompt, "Current question: Salary in yen"):
				return "JPY", nil
			case strings.Contains(prompt, "Current question: Show in XYZ"):
				return "XYZ", nil
			default:
				return "USD", nil
			}
		}
		if !strings.Contains(prompt, "DemoBookingSchema@1") {
			t.Error("missing schema")
		}
		if strings.HasPrefix(prompt, "Task: Extract every booking") {
			if calls > 1 {
				return `{"bookings":[]}`, nil
			}
			if !strings.Contains(prompt, mcpfixture.BankStatement()) || !strings.Contains(prompt, "DemoStatementLayout@1") {
				t.Error("missing statement or layout")
			}
			return string(data), nil
		}
		if strings.Contains(prompt, "Current question: show in GBP") {
			if !strings.Contains(prompt, "Previous question: Sum of the latest five insurance bookings") || !strings.Contains(prompt, "2025-12-07|Car insurance Harbour Mutual policy C-214|-68.90|2025-12-07|0.74908|-51.61") {
				t.Error("missing previous filter or GBP conversion")
			}
			return "Insurance in GBP", nil
		}
		if strings.Contains(prompt, "Current question: Salary in yen") {
			if !strings.Contains(prompt, "3450.00|2025-12-01|155.67|537062") {
				t.Error("missing JPY conversion")
			}
			return "JPY 537062", nil
		}
		if !strings.Contains(prompt, "latest five insurance bookings") || !strings.Contains(prompt, string(data)) {
			t.Error("missing USD bookings")
		}
		return "# Statement\n## Report\n-$211.30", nil
	})
	defer s.Shutdown()
	path := filepath.Join(t.TempDir(), "bank.db")
	check(t, s.ConfigureProviders(filepath.Dir(path), ""))
	check(t, s.Open(path, true))
	check(t, s.StageBank(s.Snapshot().ID))
	if !useAgent {
		path = recreateDemo(t, s, path)
	}
	if useAgent {
		rev, ok, err := s.Revision("query", "DemoAnalyst", 1)
		check(t, err)
		if !ok {
			t.Fatal("missing DemoAnalyst")
		}
		rev.Version++
		rev.Text = strings.Replace(rev.Text, "Model complete: prompt", "Agent complete: prompt", 1)
		check(t, s.Stage(rev))
	}
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	tools, err := s.InspectMCP(t.Context(), s.Snapshot().ID, "DemoBank", true)
	check(t, err)
	if len(tools) != 3 || tools[0].Name != "statement" || tools[2].Name != "exchange_rates" {
		t.Fatal(tools)
	}
	run, err := s.StartEntry(agent.Reference{Identifier: "DemoApplication", Version: 1})
	check(t, err)
	record := waitModelRun(t, s, run, agent.Succeeded)
	v, err := s.OpenRunUI(record.ID)
	check(t, err)
	if !v.Application || len(v.Children) != 7 || !v.Children[4].Children[0].Children[0].Hidden || !v.Children[2].Hidden {
		t.Fatal("premature controls")
	}
	var progress []string
	v, err = s.DispatchUIProgress(t.Context(), v.ID, v.Children[0].ID, "", nil, func(view object.UIView) error {
		progress = append(progress, view.Children[1].Text)
		if view.Children[2].Hidden || view.Children[2].Progress != len(progress) {
			t.Fatal(view)
		}
		return nil
	})
	check(t, err)
	if len(progress) != 2 || progress[1] != "Bank statement loaded and will be processed" || v.Children[1].Text != "Done, 120 bookings processed" || !v.Children[2].Hidden || v.Children[4].Children[0].Children[0].Hidden {
		t.Fatal(progress, v)
	}
	table := v.Children[3]
	if table.Kind != "UITable" || !slices.Equal(table.Items, []string{"Date", "Booking", "USD"}) || len(table.Table) != len(rows) {
		t.Fatal("missing statement table", table.Items, len(table.Table))
	}
	for i, row := range rows {
		amount := "+$" + row["amount"]
		if strings.HasPrefix(row["amount"], "-") {
			amount = "-$" + row["amount"][1:]
		}
		if table.CellAlignments[i][2] != "right" || !slices.Equal(table.Table[i], []string{row["date"], row["text"], amount}) {
			t.Fatal(i, table.Table[i], row)
		}
	}
	if v.Children[5].Text != "Savings $1860.00" {
		t.Fatal(v.Children[5])
	}
	tabs := v.Children[4]
	if tabs.Value != "Questions" || !tabs.Children[1].Hidden {
		t.Fatal("wrong initial view")
	}
	questions, travel := tabs.Children[0].Children, tabs.Children[1].Children
	question, ask := questions[0].ID, questions[1].ID
	if travel[0].Text != "Flights via Kiwi.com" || travel[3].Text != "Search with Model" || travel[3].Hidden || len(travel) != 5 || travel[4].Hidden == useAgent {
		t.Fatal(travel)
	}
	itinerary, modelSearch := travel[1].ID, travel[3].ID
	answerText := func() string { return v.Children[4].Children[0].Children[2].Text }
	travelText := func() string { return v.Children[4].Children[1].Children[2].Text }
	selectTravel := func() {
		t.Helper()
		v, err = s.DispatchUI(t.Context(), v.ID, tabs.ID, "Travel", nil)
		check(t, err)
		if v.Children[4].Value != "Travel" || !v.Children[4].Children[0].Hidden {
			t.Fatal("tab switch failed")
		}
	}
	v, err = s.DispatchUI(t.Context(), v.ID, ask, "", map[object.ID]string{question: "Sum of the latest five insurance bookings"})
	check(t, err)
	wantCalls, wantAnswer := 3, "-$211.30"
	if useAgent {
		wantCalls, wantAnswer = 2, "turn 1"
	}
	if calls != wantCalls || answerText() != wantAnswer {
		t.Fatal(calls, v)
	}
	if !useAgent {
		for _, test := range []struct{ q, want string }{
			{"show in GBP", "Insurance in GBP"}, {"Salary in yen", "JPY 537062"}, {"Show in XYZ", "No historical rates available"},
		} {
			v, err = s.DispatchUI(t.Context(), v.ID, ask, "", map[object.ID]string{question: test.q})
			check(t, err)
			if !strings.Contains(answerText(), test.want) {
				t.Fatal(answerText())
			}
		}
		selectTravel()
		if _, err := s.DispatchUI(t.Context(), v.ID, travel[4].ID, "", nil); err == nil || !strings.Contains(err.Error(), "requires a configured ACP agent") {
			t.Fatal("unavailable action dispatched", err)
		}
		transport := http.DefaultTransport
		defer func() { http.DefaultTransport = transport }()
		http.DefaultTransport = fixtureTransport{handler: http.HandlerFunc(serveFlightFixture)}
		v, err = s.DispatchUI(t.Context(), v.ID, modelSearch, "", map[object.ID]string{itinerary: "Bremen to Rome on 2027-05-04 returning 2027-05-11"})
		check(t, err)
		if !strings.Contains(travelText(), "remaining $1736.55") {
			t.Fatal(travelText())
		}
		prior := v.Children[4].Children[1].Children
		before := calls
		access := SettingsAccess{ProjectID: s.Snapshot().ID, Owner: "travel", Panel: v.ID, Version: v.Version}
		reply, err := s.OpenSettings(access)
		check(t, err)
		access.Dialog, access.Sequence = reply.Dialog, reply.Sequence
		exe, err := os.Executable()
		check(t, err)
		reply, err = s.Settings(t.Context(), access, SettingsOperation{Operation: "add-agent", Adapter: acp.Adapter{Name: "TravelFixture", Command: exe}})
		check(t, err)
		access.Sequence = reply.Sequence
		v, err = s.CloseSettings(access)
		check(t, err)
		current := v.Children[4].Children[1].Children
		if current[4].Hidden || current[1].Value == "" || current[1].Value != prior[1].Value || current[2].Text != prior[2].Text || v.Children[4].Value != "Travel" || calls != before {
			t.Fatal("settings lost travel state or repeated an action")
		}
	}
	if useAgent {
		agentSearch := travel[4].ID
		selectTravel()
		transport := http.DefaultTransport
		defer func() { http.DefaultTransport = transport }()
		for _, challenge := range []bool{false, true} {
			http.DefaultTransport = fixtureTransport{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if challenge {
					w.Header().Set("cf-mitigated", "challenge")
				}
				http.Error(w, "private error body", http.StatusForbidden)
			})}
			v, err = s.DispatchUI(t.Context(), v.ID, agentSearch, "", map[object.ID]string{itinerary: "Bremen to Rome"})
			check(t, err)
			msg := travelText()
			if !strings.Contains(msg, "HTTP 403") || strings.Contains(msg, "Cloudflare") != challenge || strings.Contains(msg, "private error body") || v.Children[1].Text != "Done, 120 bookings processed" {
				t.Fatal(msg)
			}
		}
		if live {
			http.DefaultTransport = transport
		} else {
			searches := 0
			http.DefaultTransport = fixtureTransport{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					searches++
				}
				serveFlightFixture(w, r)
			})}
			before := calls
			v, err = s.DispatchUI(t.Context(), v.ID, agentSearch, "", map[object.ID]string{itinerary: "Simulate login failure"})
			check(t, err)
			msg := travelText()
			if !strings.Contains(msg, "Fixture requires authentication") || !strings.Contains(msg, "-32000") || strings.Contains(msg, "private diagnostic") || strings.Contains(msg, "secret details") || calls != before || searches != 3 {
				t.Fatal(msg, calls, searches)
			}
			v, err = s.DispatchUI(t.Context(), v.ID, modelSearch, "", map[object.ID]string{itinerary: "Bremen to Rome on 2027-05-04 returning 2027-05-11"})
			check(t, err)
			if calls != before+1 || !strings.Contains(travelText(), "remaining $1736.55") {
				t.Fatal(travelText())
			}
		}
		v, err = s.DispatchUI(t.Context(), v.ID, agentSearch, "", map[object.ID]string{itinerary: "Bremen to Rome on 2027-05-04 returning 2027-05-11"})
		check(t, err)
		answer := travelText()
		if live {
			if !strings.Contains(answer, "remaining $") || !strings.Contains(answer, "https://kiwi.com/") {
				t.Fatal("no affordable Kiwi itinerary with a booking link", strings.SplitN(answer, "\n", 2)[0])
			}
			return
		}
		if !strings.Contains(answer, "ROM → BRE 2027-05-11") || !strings.Contains(answer, "$123.45 · remaining $1736.55\nBudget") || !strings.Contains(answer, "$1860.00 · remaining $0.00\nExact") || strings.Contains(answer, "Excess") {
			t.Fatal(answer)
		}
	}

	questionBefore := answerText()
	v, err = s.DispatchUI(t.Context(), v.ID, tabs.ID, "Questions", nil)
	check(t, err)
	if answerText() != questionBefore || v.Children[4].Children[0].Children[0].Value == "" {
		t.Fatal("question lost on tab switch")
	}
	if _, err = s.DispatchUI(t.Context(), v.ID, v.Children[0].ID, "", nil); err == nil || !strings.Contains(err.Error(), "Expected 120 bookings") {
		t.Fatal("failed refresh not reported", err)
	}
	v = s.CurrentUI()
	if v.ID == 0 || len(v.Children[3].Table) != 120 || answerText() != questionBefore {
		t.Fatal("failed refresh lost completed work")
	}
	v, err = s.DispatchUI(t.Context(), v.ID, v.Children[6].ID, "", nil)
	check(t, err)
	if v.ID != 0 || !s.Snapshot().Dirty {
		t.Fatal("Done did not return to the Workbench with staged changes")
	}
	check(t, s.Save())
	check(t, s.Close(false))
	check(t, s.Open(path, false))
	check(t, s.ConfigureProviders(filepath.Dir(path), ""))
	s.SetDirect()
	priorCalls := calls
	v, err = s.LaunchUI(t.Context(), "DemoApplication new run", agent.Reference{Identifier: "DemoApplication", Version: 1})
	check(t, err)
	if calls != priorCalls || len(v.Children[3].Table) != 120 || v.Children[5].Text != "Savings $1860.00" || !slices.Equal(v.Children[3].Table[2], table.Table[2]) || v.Children[4].Children[0].Children[0].Value != "" {
		t.Fatal("reopen did not restore just the statement and savings")
	}
	v, err = s.DispatchUI(t.Context(), v.ID, v.Children[3].ID, v.Children[3].RowIDs[2], nil)
	check(t, err)
	if calls != priorCalls || !strings.Contains(v.Children[1].Text, rows[2]["text"]) || !slices.Equal(v.Children[3].Table[2], table.Table[2]) {
		t.Fatal("offline selection changed bookings or called a service")
	}
	if v.Children[4].Children[1].Children[4].Hidden {
		t.Fatal("missing agent after reopen")
	}
	if len(v.Children) != 8 || v.Children[7].Text != "Save" {
		t.Fatal("missing direct Save")
	}
	v, err = s.DispatchUI(t.Context(), v.ID, v.Children[7].ID, "", nil)
	check(t, err)
	if v.ID == 0 || s.Snapshot().Dirty {
		t.Fatal("Save must commit in place")
	}
	_, err = s.CloseUI(v.ID)
	check(t, err)
	check(t, s.Close(false))
}

// serveFlightFixture advertises a test schema and rejects unrelated travel arguments.
//
// Verifies: J-16@5/AC-22, J-16@5/AC-23, J-16@8/AC-33.
func serveFlightFixture(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     json.RawMessage
		Method string
		Params struct {
			Name      string
			Arguments json.RawMessage
		}
	}
	if r.URL.String() != "https://mcp.kiwi.com" || json.NewDecoder(r.Body).Decode(&req) != nil {
		w.WriteHeader(400)
		return
	}
	var result json.RawMessage
	switch req.Method {
	case "initialize":
		result = json.RawMessage(`{"protocolVersion":"2025-11-25","capabilities":{"tools":{}}}`)
	case "notifications/initialized":
		w.WriteHeader(202)
		return
	case "tools/list":
		result = json.RawMessage(`{"tools":[{"name":"search-flight","inputSchema":{"type":"object","required":["flyFrom"]}}]}`)
	case "tools/call":
		if req.Params.Name != "search-flight" || string(req.Params.Arguments) != `{"currency":"USD","departureDate":"04/05/2027","flyFrom":"BRE","flyTo":"ROM","returnDate":"11/05/2027"}` {
			w.WriteHeader(400)
			return
		}
		var offers []map[string]any
		for i, price := range []float64{123.45, 1860, 1860.01} {
			offers = append(offers, map[string]any{"price": price, "tripType": "return", "inbound": map[string]any{"from": "ROM", "to": "BRE", "departureTime": "2027-05-11", "stops": 1}, "outbound": map[string]any{"from": "BRE", "to": "ROM", "departureTime": "2027-05-04", "stops": 0}, "bookingUrl": []string{"Budget", "Exact", "Excess"}[i]})
		}
		result, _ = json.Marshal(map[string]any{"structuredContent": map[string]any{"currency": "USD", "itineraries": offers}})
	default:
		w.WriteHeader(400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
}

// TestBankStaging checks repeated staging and refuses to overwrite a local revision.
//
// Verifies: J-16@13/AC-46.
func TestBankStaging(t *testing.T) {
	for _, edited := range []bool{false, true} {
		s := NewWithSourceExecution(nil)
		defer s.Shutdown()
		check(t, s.Open(filepath.Join(t.TempDir(), "stage.db"), true))
		rev := project.Revision{Kind: "brief", Identifier: "DemoStatementLayout", Version: 1, Text: bankLayout}
		if edited {
			rev.Text = "Local changes"
		}
		check(t, s.Stage(rev))
		id := s.Snapshot().ID
		err := s.StageBank(id)
		if edited {
			if err == nil || len(s.project.MCPConnections()) != 0 {
				t.Fatal("staged DemoBank despite a conflicting Brief")
			}
		} else {
			check(t, err)
			check(t, s.StageBank(id))
		}
		original, ok, err := s.Revision("brief", rev.Identifier, rev.Version)
		check(t, err)
		if !ok || original != rev {
			t.Fatal("earlier revision changed")
		}
	}
}
