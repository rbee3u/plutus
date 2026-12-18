package bybit

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/platform/fixture"
	"github.com/rbee3u/plutus/internal/testsupport/offline"
)

var testCreds = adapter.Credentials{APIKey: "fixture-key", APISecret: "fixture-secret"}

var testNow = time.Date(2026, 9, 25, 19, 55, 34, 0, time.UTC)

func allTypes() []adapter.AccountType {
	return adapter.AccountTypeIDs(adapter.StructureBybitUTA2)
}

// replay serves explicitly selected flat interface samples and verifies native authentication.
type replay struct {
	t        *testing.T
	adapter  *Adapter
	files    map[string]fixture.File // answers by request
	failures map[string]fixture.File // synthetic refusals by scenario
	answers  map[string]string       // invented answers by path, or by path and query
	// serverMillis is Bybit's synthetic clock. The frozen test clock corrected by it matches it.
	serverMillis int64

	mu      sync.Mutex
	seen    []string
	fixed   map[string]fixture.File   // answers to every call, by path
	queue   map[string][]fixture.File // answers to the next calls, by path
	lenient bool
}

// newReplay starts a replay server. selection chooses the explicitly listed flat files; answers maps a path, or a path with
// its query, to an invented answer that takes precedence over both.
func newReplay(t *testing.T, scenario string, answers map[string]string) *replay {
	t.Helper()
	selected, err := fixture.Load("testdata", sampleNames(scenario)...)
	if err != nil {
		t.Fatal(err)
	}
	files, failures := map[string]fixture.File{}, map[string]fixture.File{}
	for _, f := range selected {
		files[f.Request.Target()] = f
	}
	for _, variant := range []string{scenarioInvalidKey, scenarioBadSignature, scenarioStaleTimestamp} {
		f, err := fixture.ReadSynthetic("testdata/v5_account_info." + variant + ".json")
		if err != nil {
			t.Fatal(err)
		}
		failures[variant] = f
	}
	var clock struct {
		Time int64 `json:"time"`
	}
	if err := json.Unmarshal(files[epTime.request(nil)].Body, &clock); err != nil || clock.Time <= 0 {
		t.Fatalf("the synthetic server time has no clock: %v", err)
	}
	r := &replay{
		t: t, files: files, failures: failures, answers: answers, serverMillis: clock.Time,
		fixed: map[string]fixture.File{}, queue: map[string][]fixture.File{},
	}
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	t.Cleanup(func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		for request, steps := range r.queue {
			if len(steps) != 0 {
				t.Errorf("%s: %d expected response steps not consumed", request, len(steps))
			}
		}
	})
	r.adapter = New(&Options{Host: server.URL, HTTP: offline.Client(t, server), Now: func() time.Time { return testNow }})
	return r
}

func (r *replay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	path := req.URL.Path
	r.mu.Lock()
	r.seen = append(r.seen, path)
	lenient := r.lenient
	var override *fixture.File
	if queued := r.queue[path]; len(queued) > 0 {
		override, r.queue[path] = &queued[0], queued[1:]
	} else if f, ok := r.fixed[path]; ok {
		override = &f
	}
	r.mu.Unlock()
	if req.Method != http.MethodGet {
		r.t.Errorf("%s %s: the adapter may only read", req.Method, path)
	}
	if !strings.HasPrefix(path, "/v5/market/") && path != epEarnProduct.path && path != epCollateral.path {
		if scenario, msg := r.checkSigned(req); msg != "" {
			if !lenient {
				r.t.Errorf("%s: %s", path, msg)
			}
			serve(w, r.failures[scenario])
			return
		}
	}
	if override != nil {
		serve(w, *override)
		return
	}
	for _, key := range []string{req.URL.RequestURI(), path} {
		if body, ok := r.answers[key]; ok {
			serve(w, fixture.File{Status: http.StatusOK, Body: json.RawMessage(body)})
			return
		}
	}
	if f, ok := r.files[req.URL.RequestURI()]; ok {
		serve(w, f)
		return
	}
	r.t.Errorf("no fixture for %s", req.URL.RequestURI())
	w.WriteHeader(http.StatusInternalServerError)
}

// checkSigned returns the refusal a signed request earns and why, or empty strings. Bybit accepts
// a timestamp from the receive window before its clock to one second after it.
func (r *replay) checkSigned(req *http.Request) (scenario, msg string) {
	key, timestamp, window := req.Header.Get("X-Bapi-Api-Key"), req.Header.Get("X-Bapi-Timestamp"), req.Header.Get("X-Bapi-Recv-Window")
	if key != testCreds.APIKey {
		return scenarioInvalidKey, "missing or wrong API key header"
	}
	mac := hmac.New(sha256.New, []byte(testCreds.APISecret))
	_, _ = mac.Write([]byte(timestamp + key + window + req.URL.RawQuery))
	if window != recvWindowMillis || req.Header.Get("X-Bapi-Sign") != hex.EncodeToString(mac.Sum(nil)) {
		return scenarioBadSignature, "signature does not match"
	}
	millis, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || millis < r.serverMillis-5000 || millis >= r.serverMillis+1000 {
		return scenarioStaleTimestamp, "timestamp is not aligned with the synthetic server time"
	}
	return "", ""
}

func serve(w http.ResponseWriter, f fixture.File) {
	body := f.Body
	if f.BodyFormat == "text" {
		var text string
		if err := json.Unmarshal(body, &text); err != nil {
			panic(err) // All file-backed inputs were validated before starting the replay server.
		}
		body = []byte(text)
		w.Header().Set("Content-Type", "text/plain")
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(f.Status)
	_, _ = w.Write(body)
}

// failure is the synthetic refusal of a scenario.
func (r *replay) failure(scenario string) fixture.File {
	r.t.Helper()
	f, ok := r.failures[scenario]
	if !ok {
		r.t.Fatalf("no %s refusal", scenario)
	}
	return f
}

// always answers every call to path with f.
func (r *replay) always(path string, f fixture.File) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fixed[path] = f
}

// once answers the next call to path with f, before any other answer.
func (r *replay) once(path string, f fixture.File) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue[path] = append(r.queue[path], f)
}

func (r *replay) paths() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.seen...)
}

// count returns how often path was requested.
func (r *replay) count(path string) int {
	n := 0
	for _, seen := range r.paths() {
		if seen == path {
			n++
		}
	}
	return n
}

// retMsg reads the platform message from a synthetic response.
func retMsg(f fixture.File) string {
	var env struct {
		Msg string `json:"retMsg"`
	}
	_ = json.Unmarshal(f.Body, &env)
	return env.Msg
}

// sampleBody decodes the result of one synthetic fixture, so tests compare mappings with the
// synthetic values instead of copies of them.
func sampleBody(t *testing.T, name string, out any) {
	t.Helper()
	f, err := fixture.ReadSynthetic(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(f.Body, &env); err != nil || json.Unmarshal(env.Result, out) != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func reportOf(t *testing.T, batch *adapter.Batch, accountType adapter.AccountType) adapter.AccountReport {
	t.Helper()
	for _, report := range batch.Reports {
		if report.AccountType == accountType {
			return report
		}
	}
	t.Fatalf("no %s report", accountType)
	return adapter.AccountReport{}
}

func text(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}

func TestDocumentedPortfolioMarginAccount(t *testing.T) {
	r := newReplay(t, "", map[string]string{epWallet.path: `{"retCode":0,"result":{"list":[{
        "accountType":"UNIFIED","totalEquity":"10000","totalAvailableBalance":"8000","totalInitialMargin":"0","accountIMRate":"0.1","accountMMRate":"0.01",
        "coin":[
            {"coin":"BTC","equity":"1.00","unrealisedPnl":"-0.25","borrowAmount":"0.2","accruedInterest":"0.01"},
            {"coin":"USDT","equity":"0","borrowAmount":"5"},
            {"coin":"ETH","equity":"0","accruedInterest":"0.02"},
            {"coin":"ZERO","equity":"0","borrowAmount":"0","accruedInterest":"0","unrealisedPnl":"0"}
        ]
    }]}}`})
	ctx := context.Background()
	result, err := r.adapter.Validate(ctx, testCreds, adapter.StructureBybitUTA2)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExternalRef != "100001" || result.MarginMode != adapter.MarginBybitPM {
		t.Fatalf("validation = %+v", result)
	}
	batch, err := r.adapter.Collect(ctx, testCreds, adapter.StructureBybitUTA2, allTypes())
	if err != nil {
		t.Fatal(err)
	}
	if batch.MarginMode != adapter.MarginBybitPM || len(batch.Reports) != len(allTypes()) {
		t.Fatalf("batch margin mode %q with %d reports", batch.MarginMode, len(batch.Reports))
	}
	for _, report := range batch.Reports {
		if report.Status != adapter.StatusSucceeded {
			t.Fatalf("%s: %s %s", report.AccountType, report.ErrorClass, report.ErrorDetail)
		}
		for _, price := range batch.Prices {
			if price.RetrievedAt.After(report.CollectedAt) {
				t.Fatal("a price must be observed before the reports it values")
			}
		}
	}

	unified := reportOf(t, &batch, TypeUnified)
	if text(unified.Equity) != "10000" || text(unified.AvailableEquity) != "8000" ||
		text(unified.ReportedInitialMarginRatio) != "0.1" || text(unified.ReportedMaintenanceMarginRatio) != "0.01" ||
		text(unified.AdjustedEquity) != "8000" || unified.ReportedMarginRatio != nil {
		t.Fatalf("Portfolio margin account figures = %+v", unified)
	}
	wantBalances := map[string]adapter.Balance{
		"BTC":  {AssetSymbol: "BTC", Equity: "1", UnrealizedPnl: new("-0.25"), Liability: new("0.21"), Interest: new("0.01")},
		"USDT": {AssetSymbol: "USDT", Equity: "0", Liability: new("5")},
		"ETH":  {AssetSymbol: "ETH", Equity: "0", Liability: new("0.02"), Interest: new("0.02")},
	}
	if len(unified.Balances) != len(wantBalances) {
		t.Fatalf("PM balances = %+v", unified.Balances)
	}
	for _, got := range unified.Balances {
		want, exists := wantBalances[got.AssetSymbol]
		if !exists || !reflect.DeepEqual(got, want) {
			t.Fatalf("PM balance = %+v, want %+v (exists=%v)", got, want, exists)
		}
		delete(wantBalances, got.AssetSymbol)
	}
	if len(unified.Positions) == 0 {
		t.Fatal("the synthetic linear position is missing")
	}
	for i := range unified.Positions {
		position := &unified.Positions[i]
		if position.Leverage != nil || position.LiquidationPrice != nil || position.Margin != nil {
			t.Fatalf("%s: a portfolio margin position has no leverage, liquidation price, or margin of its own", position.PositionKey)
		}
		if position.EntryPrice == nil || position.MarkPrice == nil ||
			(position.FuturesContract.Kind == adapter.KindLinearPerpetual && position.SourceQuantityUnit != adapter.UnitBase) ||
			(position.FuturesContract.Kind == adapter.KindInversePerpetual && position.SourceQuantityUnit != adapter.UnitQuote) {
			t.Fatalf("linear position = %+v", position)
		}
	}

	funding := reportOf(t, &batch, TypeFunding)
	wantFunding := []adapter.Balance{{AssetSymbol: "USDT", Equity: "100", AvailableToWithdraw: new("90")}}
	if funding.Equity != nil || !reflect.DeepEqual(funding.Balances, wantFunding) {
		t.Fatalf("Funding = %+v, want calculated balances %+v", funding, wantFunding)
	}
	earn := reportOf(t, &batch, TypeEarn)
	wantEarn := []adapter.Balance{{AssetSymbol: "USDT", Equity: "20"}}
	if !reflect.DeepEqual(earn.Balances, wantEarn) {
		t.Fatalf("Earn = %+v, want principal %+v without claimable yield", earn.Balances, wantEarn)
	}
}

func TestIsolatedMarginIgnoresAccountWideFigures(t *testing.T) {
	r := newReplay(t, "bybit_isolated", nil)
	ctx := context.Background()
	result, err := r.adapter.Validate(ctx, testCreds, adapter.StructureBybitUTA2)
	if err != nil || result.MarginMode != adapter.MarginBybitIsolated {
		t.Fatalf("validation = %+v, %v", result, err)
	}
	batch, err := r.adapter.Collect(ctx, testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeUnified})
	if err != nil {
		t.Fatal(err)
	}
	unified := reportOf(t, &batch, TypeUnified)
	if batch.MarginMode != adapter.MarginBybitIsolated || unified.Status != adapter.StatusSucceeded {
		t.Fatalf("batch = %+v", batch)
	}
	if unified.Equity != nil || unified.AvailableEquity != nil || unified.AdjustedEquity != nil || unified.ReportedInitialMarginRatio != nil || unified.ReportedMaintenanceMarginRatio != nil {
		t.Fatal("Bybit documents the account-wide figures as not applicable to isolated margin")
	}
	if len(unified.Balances) != 1 || unified.Balances[0].AssetSymbol != "BTC" || unified.Balances[0].Equity != "0.00990587" ||
		text(unified.Balances[0].UnrealizedPnl) != "-0.00029413" || text(unified.Balances[0].Liability) != "0" {
		t.Fatalf("balances = %+v", unified.Balances)
	}
	if len(unified.Positions) != 1 {
		t.Fatalf("positions = %+v", unified.Positions)
	}
	position := unified.Positions[0]
	if position.PositionKey != "BTCUSD:0" || position.Side != adapter.SideShort || position.SourceQuantity != "300" ||
		position.SourceQuantityUnit != adapter.UnitQuote || position.FuturesContract.Kind != adapter.KindInversePerpetual ||
		position.FuturesContract.SettlementAssetSymbol != "BTC" || text(position.EntryPrice) != "27464.50441675" || text(position.MarkPrice) != "28224.5" ||
		text(position.LiquidationPrice) != "30191.5" || text(position.Leverage) != "10" || text(position.Margin) != "0.00010923" ||
		text(position.UnrealizedPnl) != "-0.00029413" {
		t.Fatalf("isolated position = %+v", position)
	}
}

func TestCrossMarginMapsAccountFigures(t *testing.T) {
	r := newReplay(t, "bybit_cross", nil)
	batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeUnified})
	if err != nil {
		t.Fatal(err)
	}
	unified := reportOf(t, &batch, TypeUnified)
	if batch.MarginMode != adapter.MarginBybitCross || unified.Status != adapter.StatusSucceeded {
		t.Fatalf("batch = %+v", batch)
	}
	if text(unified.Equity) != "3.31216591" || text(unified.AvailableEquity) != "3.00326056" ||
		text(unified.ReportedInitialMarginRatio) != "0" || text(unified.ReportedMaintenanceMarginRatio) != "0" || text(unified.AdjustedEquity) != "3.00326056" {
		t.Fatalf("Cross margin account figures = %+v", unified)
	}
	if len(unified.Balances) != 0 {
		t.Fatalf("a coin whose figures are all zero is dropped: %+v", unified.Balances)
	}
	if len(unified.Positions) != 1 {
		t.Fatalf("positions = %+v", unified.Positions)
	}
	position := unified.Positions[0]
	if position.LiquidationPrice != nil || text(position.Leverage) != "10" || text(position.Margin) != "0.00010923" {
		t.Fatalf("an empty liqPrice stays unknown; leverage and position IM map: %+v", position)
	}
}

func TestAdjustedEquityAddsReportedInitialMargin(t *testing.T) {
	in := &walletAccount{TotalEquity: "100", TotalAvailableBalance: "80", TotalInitialMargin: "12"}
	report, err := mapUnifiedAccount(in, adapter.MarginBybitCross)
	if err != nil {
		t.Fatal(err)
	}
	if text(report.AvailableEquity) != "80" || text(report.AdjustedEquity) != "92" {
		t.Fatalf("account figures = %+v", report)
	}
}

func TestAdjustedEquityRequiresBothReportedFigures(t *testing.T) {
	for name, in := range map[string]*walletAccount{
		"missing initial margin": {TotalEquity: "100", TotalAvailableBalance: "80"},
		"missing available":      {TotalEquity: "100", TotalInitialMargin: "12"},
	} {
		report, err := mapUnifiedAccount(in, adapter.MarginBybitCross)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if report.AdjustedEquity != nil {
			t.Fatalf("%s: adjusted equity = %q", name, text(report.AdjustedEquity))
		}
	}
}

func TestAdjustedEquityRejectsMalformedInitialMargin(t *testing.T) {
	in := &walletAccount{TotalEquity: "100", TotalAvailableBalance: "80", TotalInitialMargin: "abc"}
	if _, err := mapUnifiedAccount(in, adapter.MarginBybitCross); err == nil {
		t.Fatal("malformed totalInitialMargin must fail the account")
	}
}

func TestOtherAccountStructuresStopEveryRead(t *testing.T) {
	r := newReplay(t, "uta_1_0_pro", nil)
	ctx := context.Background()
	_, err := r.adapter.Validate(ctx, testCreds, adapter.StructureBybitUTA2)
	if class, detail := adapter.Classify(err); class != adapter.ClassUnsupported || !strings.Contains(detail, "Unified Trading Account 1.0 Pro (unifiedMarginStatus 4)") {
		t.Fatalf("validation error = %v", err)
	}
	_, err = r.adapter.Collect(ctx, testCreds, adapter.StructureBybitUTA2, allTypes())
	if class, _ := adapter.Classify(err); class != adapter.ClassUnsupported {
		t.Fatalf("collection error = %v", err)
	}
	for _, path := range r.paths() {
		if path != epTime.path && path != epAccountInfo.path {
			t.Fatalf("read %s after the structure check failed", path)
		}
	}

	other := newReplay(t, "", nil)
	if _, err := other.adapter.Validate(ctx, testCreds, adapter.StructureOKXUnified); err == nil {
		t.Fatal("another platform's structure must be refused")
	}
	if _, err := other.adapter.Collect(ctx, testCreds, adapter.StructureKrakenUnified, allTypes()); err == nil {
		t.Fatal("another platform's structure must be refused")
	}
	if len(other.paths()) != 0 {
		t.Fatalf("another platform's structure must be refused before any request: %v", other.paths())
	}
}

func TestMarginModeMustBeKnown(t *testing.T) {
	for _, tc := range []struct {
		name, answer, class, detail string
	}{
		{"unknown mode", `{"retCode":0,"result":{"unifiedMarginStatus":6,"marginMode":"FUTURE_MARGIN"}}`, adapter.ClassUnsupported, "FUTURE_MARGIN"},
		{"empty mode", `{"retCode":0,"result":{"unifiedMarginStatus":6,"marginMode":""}}`, adapter.ClassNormalization, "marginMode"},
		{"missing status", `{"retCode":0,"result":{"marginMode":"PORTFOLIO_MARGIN"}}`, adapter.ClassNormalization, "unifiedMarginStatus"},
		{"classic account", `{"retCode":0,"result":{"unifiedMarginStatus":1,"marginMode":"REGULAR_MARGIN"}}`, adapter.ClassUnsupported, "a classic account (unifiedMarginStatus 1)"},
		{"undocumented status", `{"retCode":0,"result":{"unifiedMarginStatus":9,"marginMode":"PORTFOLIO_MARGIN"}}`, adapter.ClassUnsupported, "undocumented"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReplay(t, "", map[string]string{epAccountInfo.path: tc.answer})
			_, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, allTypes())
			if class, detail := adapter.Classify(err); class != tc.class || !strings.Contains(detail, tc.detail) {
				t.Fatalf("error = %v, want %s naming %s", err, tc.class, tc.detail)
			}
		})
	}
}

// earnAnswers are invented earn answers, so a test controls every product.
func earnAnswers(flexible, overviewUSD string) map[string]string {
	return map[string]string{
		epFlexible.path:      `{"retCode":0,"result":{"list":[` + flexible + `]}}`,
		epFixedTerm.path:     `{"retCode":0,"result":{"list":[]}}`,
		epDualAssets.path:    `{"retCode":0,"result":{"list":[]}}`,
		epAssetOverview.path: `{"retCode":0,"result":{"list":[{"accountType":"Earn","totalEquity":"` + overviewUSD + `","valuationCurrency":"USD"}]}}`,
	}
}

func TestDualAssetPrincipalCountsInTheInvestedCoin(t *testing.T) {
	r := newReplay(t, "dual_investment", nil)
	batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeDualInvestment})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, &batch, TypeDualInvestment)
	if earn.Status != adapter.StatusSucceeded || len(earn.Balances) != 1 || earn.Balances[0].AssetSymbol != "USDT" || earn.Balances[0].Equity != "20" {
		t.Fatalf("Earn = %+v: only the synthetic 20 USDT dual asset principal", earn)
	}
}

func TestDualAssetPagesAndStates(t *testing.T) {
	first := epDualAssets.request(nil)
	second := epDualAssets.request(map[string][]string{"cursor": {"page2"}})
	page := func(position, cursor string) string {
		return `{"retCode":0,"result":{"category":"DualAssets","list":[` + position + `],"nextPageCursor":"` + cursor + `"}}`
	}
	buyLow := `{"positionId":"1","category":"DualAssets","investCoin":"USDT","amount":"100","direction":"BuyLow","status":"Active"}`
	redeeming := `{"positionId":"2","category":"DualAssets","investCoin":"USDC","amount":"30","direction":"BuyLow","status":"Redeeming"}`

	answers := earnAnswers("", "130")
	answers[first] = page(redeeming, "page2")
	answers[second] = page(buyLow, "")
	r := newReplay(t, "", answers)
	batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeDualInvestment})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, &batch, TypeDualInvestment)
	if earn.Status != adapter.StatusSucceeded || len(earn.Balances) != 2 || earn.Balances[0].AssetSymbol != "USDC" || earn.Balances[0].Equity != "30" ||
		earn.Balances[1].AssetSymbol != "USDT" || earn.Balances[1].Equity != "100" {
		t.Fatalf("Earn = %+v: both pages, Active and Redeeming", earn)
	}

	for name, pages := range map[string][2]string{
		"repeated cursor": {page(buyLow, "page2"), page(buyLow, "page2")},
		"unknown state":   {page(strings.Replace(buyLow, "Active", "Settled", 1), ""), page("", "")},
		"missing coin":    {page(strings.Replace(buyLow, `"USDT"`, `""`, 1), ""), page("", "")},
	} {
		t.Run(name, func(t *testing.T) {
			answers := earnAnswers("", "0")
			answers[first], answers[second] = pages[0], pages[1]
			r := newReplay(t, "", answers)
			batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeFunding, TypeDualInvestment})
			if err != nil {
				t.Fatal(err)
			}
			if reportOf(t, &batch, TypeDualInvestment).ErrorClass != adapter.ClassNormalization || reportOf(t, &batch, TypeFunding).Status != adapter.StatusSucceeded {
				t.Fatalf("only earn fails with normalization: %+v", batch.Reports)
			}
		})
	}
}

func TestFixedTermPrincipalIncludesEarlyRedemption(t *testing.T) {
	r := newReplay(t, "fixed_saving", nil)
	batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, &batch, TypeEarn)
	if earn.Status != adapter.StatusSucceeded || len(earn.Balances) != 1 || earn.Balances[0].Equity != "301" {
		t.Fatalf("Earn = %+v: the synthetic 20 USDT of savings plus 201 active and 80 redeeming", earn)
	}
	for _, path := range r.paths() {
		if path == epWallet.path || path == epPositions.path {
			t.Fatal("an unselected account was collected")
		}
	}
}

func TestEarnCheckKeepsUnreadProductsStale(t *testing.T) {
	savings := `{"coin":"USDT","amount":"20","claimableYield":"0.5"}`
	r := newReplay(t, "", earnAnswers(savings, "500"))
	batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, allTypes())
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, &batch, TypeEarn)
	if earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassUnsupported ||
		!strings.Contains(earn.ErrorDetail, "500.00") || !strings.Contains(earn.ErrorDetail, "20.00") {
		t.Fatalf("Earn = %+v: Bybit's valuation exceeds the itemized principal", earn)
	}
	if reportOf(t, &batch, TypeUnified).Status != adapter.StatusSucceeded || reportOf(t, &batch, TypeFunding).Status != adapter.StatusSucceeded {
		t.Fatal("the earn check fails only earn")
	}

	for name, answers := range map[string]map[string]string{
		"within tolerance": earnAnswers(savings, "20.9"),
		"unpriced coin":    earnAnswers(`{"coin":"NOPRICE","amount":"5"}`, "500"),
		"no Earn bucket":   {epFlexible.path: `{"retCode":0,"result":{"list":[` + savings + `]}}`, epFixedTerm.path: `{"retCode":0,"result":{"list":[]}}`, epAssetOverview.path: `{"retCode":0,"result":{"list":[]}}`},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReplay(t, "", answers)
			batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeEarn})
			if err != nil {
				t.Fatal(err)
			}
			if earn := reportOf(t, &batch, TypeEarn); earn.Status != adapter.StatusSucceeded {
				t.Fatalf("Earn = %+v", earn)
			}
		})
	}
}

func TestMalformedAccountsFailOnlyThemselves(t *testing.T) {
	for name, answers := range map[string]map[string]string{
		"funding without balances":  {epFunding.path: `{"retCode":0,"result":{"accountType":"FUND"}}`},
		"funding without a balance": {epFunding.path: `{"retCode":0,"result":{"accountType":"FUND","balance":[{"coin":"USDT","walletBalance":""}]}}`},
		"repeated position cursor":  {epPositions.path: `{"retCode":0,"result":{"list":[],"nextPageCursor":"repeat"}}`},
		"open option position":      {epPositions.request(map[string][]string{"category": {"option"}}): `{"retCode":0,"result":{"list":[{"symbol":"BTC-26DEC26-100000-C","side":"Buy","size":"1"}],"nextPageCursor":""}}`},
		"unlisted contract":         {epPositions.request(map[string][]string{"category": {"inverse"}}): `{"retCode":0,"result":{"list":[{"symbol":"NOPEUSD","side":"Buy","size":"1"}],"nextPageCursor":""}}`},
		"savings with a cursor":     {epFlexible.path: `{"retCode":0,"result":{"list":[],"nextPageCursor":"more"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			r := newReplay(t, "", answers)
			batch, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, allTypes())
			if err != nil {
				t.Fatal(err)
			}
			failed := 0
			for _, report := range batch.Reports {
				if report.Status == adapter.StatusFailed {
					failed++
					if report.ErrorClass != adapter.ClassNormalization || len(report.Balances) != 0 {
						t.Fatalf("%s: %+v", report.AccountType, report)
					}
				}
			}
			wantFailed := 1
			if name == "savings with a cursor" {
				wantFailed = 2
			}
			if failed != wantFailed {
				t.Fatalf("the malformed account and any dependent earn/dual report fail: %+v", batch.Reports)
			}
		})
	}
}

func TestAuthenticationFailureStopsTheBatch(t *testing.T) {
	r := newReplay(t, "", nil)
	r.always(epWallet.path, r.failure(scenarioInvalidKey))
	_, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, allTypes())
	if class, _ := adapter.Classify(err); class != adapter.ClassAuthentication {
		t.Fatalf("error = %v: an authentication failure of one account fails the whole batch", err)
	}
}

func TestEveryRetryableFailureFailsTheBatch(t *testing.T) {
	r := newReplay(t, "rate_limited", nil)
	_, err := r.adapter.Collect(context.Background(), testCreds, adapter.StructureBybitUTA2, []adapter.AccountType{TypeUnified, TypeFunding})
	if class, _ := adapter.Classify(err); class != adapter.ClassRateLimited {
		t.Fatalf("error = %v: the collection service retries a run whose every account was rate limited", err)
	}
}

func TestErrorClasses(t *testing.T) {
	for _, tc := range []struct {
		name, failure, scenario, want string
	}{
		{"unknown key", scenarioInvalidKey, "", adapter.ClassAuthentication},
		{"wrong signature", scenarioBadSignature, "", adapter.ClassAuthentication},
		{"timestamp refused again after one resync", scenarioStaleTimestamp, "", adapter.ClassTemporary},
		{"region not served", "", "region_restricted", adapter.ClassUnsupported},
		{"IP over the request budget", "", "ip_rate_limited", adapter.ClassTemporary},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newReplay(t, tc.scenario, nil)
			answer := r.files[epAccountInfo.request(nil)]
			if tc.failure != "" {
				answer = r.failure(tc.failure)
				r.always(epAccountInfo.path, answer)
			}
			ctx := context.Background()
			_, err := r.adapter.Validate(ctx, testCreds, adapter.StructureBybitUTA2)
			class, detail := adapter.Classify(err)
			if class != tc.want || !strings.HasPrefix(detail, epAccountInfo.String()+": HTTP ") {
				t.Fatalf("validation error = %v, want %s naming the endpoint and status", err, tc.want)
			}
			if msg := retMsg(answer); msg != "" && strings.Contains(detail, msg) {
				t.Fatalf("detail %q repeats Bybit's message, which can echo the request", detail)
			}
			_, err = r.adapter.Collect(ctx, testCreds, adapter.StructureBybitUTA2, allTypes())
			if class, _ := adapter.Classify(err); class != tc.want {
				t.Fatalf("collection error = %v, want %s for the whole batch", err, tc.want)
			}
			for _, path := range r.paths() {
				if path != epTime.path && path != epAccountInfo.path {
					t.Fatalf("read %s after Bybit refused the first call", path)
				}
			}
		})
	}
}

func TestErrorCodesWithoutAnAnswer(t *testing.T) {
	for _, tc := range []struct {
		status, code int
		want         string
	}{
		{http.StatusOK, 10007, adapter.ClassAuthentication},
		{http.StatusOK, 33004, adapter.ClassAuthentication},
		{http.StatusOK, -2015, adapter.ClassAuthentication},
		{http.StatusUnauthorized, 0, adapter.ClassAuthentication},
		{http.StatusOK, 10005, adapter.ClassAuthorization},
		{http.StatusOK, 10010, adapter.ClassAuthorization},
		{http.StatusOK, 10018, adapter.ClassRateLimited},
		{http.StatusTooManyRequests, 0, adapter.ClassRateLimited},
		{http.StatusOK, 10028, adapter.ClassUnsupported},
		{http.StatusOK, 100028, adapter.ClassUnsupported},
		{http.StatusOK, 180004, adapter.ClassUnsupported},
		{http.StatusOK, 180024, adapter.ClassUnsupported},
		{http.StatusOK, 10016, adapter.ClassTemporary},
		{http.StatusBadGateway, 0, adapter.ClassTemporary},
	} {
		if got := classOf(tc.status, tc.code); got != tc.want {
			t.Errorf("HTTP %d, code %d: class %s, want %s", tc.status, tc.code, got, tc.want)
		}
	}
}

func TestClockResynchronizesOnceAfterATimestampRefusal(t *testing.T) {
	r := newReplay(t, "", nil)
	r.once(epAccountInfo.path, r.failure(scenarioStaleTimestamp))
	result, err := r.adapter.Validate(context.Background(), testCreds, adapter.StructureBybitUTA2)
	if err != nil || result.MarginMode != adapter.MarginBybitPM {
		t.Fatalf("validation = %+v, %v", result, err)
	}
	if r.count(epTime.path) != 2 || r.count(epAccountInfo.path) != 2 {
		t.Fatalf("server time %d, account info %d calls: sync, refusal, resync, retry", r.count(epTime.path), r.count(epAccountInfo.path))
	}
}

func TestPositionMapping(t *testing.T) {
	delivery := nativeInstrument{Symbol: "BTCUSDZ26", ContractType: "InverseFutures", BaseCoin: "BTC", QuoteCoin: "USD", SettleCoin: "BTC", DeliveryTime: "1798761600000"}
	index := 2
	row := openPosition{Symbol: delivery.Symbol, PositionIdx: &index, Side: "Sell", Size: "300", AvgPrice: "30000", MarkPrice: "29000", Leverage: "5", PositionIM: "0.002", LiqPrice: "0"}
	position, err := mapPosition(&row, big.NewRat(300, 1), &delivery, adapter.MarginBybitCross)
	if err != nil {
		t.Fatal(err)
	}
	if position.SourceQuantityUnit != adapter.UnitQuote || position.FuturesContract.Kind != adapter.KindInverseDelivery || position.FuturesContract.ExpiryAt == nil ||
		position.Side != adapter.SideShort || position.PositionKey != "BTCUSDZ26:2" || position.LiquidationPrice != nil || text(position.Leverage) != "5" {
		t.Fatalf("inverse delivery hedge position = %+v", position)
	}

	pm, err := mapPosition(&row, big.NewRat(300, 1), &delivery, adapter.MarginBybitPM)
	if err != nil {
		t.Fatal(err)
	}
	if pm.Leverage != nil || pm.Margin != nil || pm.LiquidationPrice != nil {
		t.Fatal("a portfolio margin position has no leverage, margin, or liquidation price of its own")
	}

	for name, broken := range map[string]func(*openPosition, *nativeInstrument){
		"side":          func(p *openPosition, _ *nativeInstrument) { p.Side = "" },
		"price":         func(p *openPosition, _ *nativeInstrument) { p.MarkPrice = "n/a" },
		"contract type": func(_ *openPosition, i *nativeInstrument) { i.ContractType = "InverseOption" },
		"delivery time": func(_ *openPosition, i *nativeInstrument) { i.DeliveryTime = "0" },
	} {
		p, i := row, delivery
		broken(&p, &i)
		if _, err := mapPosition(&p, big.NewRat(1, 1), &i, adapter.MarginBybitCross); err == nil {
			t.Fatalf("a malformed %s must fail the position", name)
		}
	}
}
