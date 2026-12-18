package binance

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io/fs"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rbee3u/plutus/internal/platform/adapter"
	"github.com/rbee3u/plutus/internal/platform/fixture"
	"github.com/rbee3u/plutus/internal/shared/decimal"
	"github.com/rbee3u/plutus/internal/testsupport/offline"
)

const (
	testKey    = "test-api-key"
	testSecret = "test-api-secret"
)

var testCreds = adapter.Credentials{APIKey: testKey, APISecret: testSecret}

var testEdCreds = adapter.Credentials{APIKey: testKey, APISecret: testEdPEM()}

func testEdPEM() string {
	key := ed25519.NewKeyFromSeed([]byte("plutus-binance-ed25519-test-seed"))
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))
}

var (
	pmTypes      = adapter.AccountTypeIDs(adapter.StructureBinancePM)
	classicTypes = adapter.AccountTypeIDs(adapter.StructureBinanceClassic)
)

// Explicit flat sample selections; provenance belongs to each selected response.
const (
	classicSamples        = "binance_classic"
	classicSingleAsset    = "binance_classic_single_asset"
	classicMultiAssets    = "binance_classic_multi_assets"
	classicOneWayIsolated = "binance_classic_one_way_isolated"
	classicCoinM          = "binance_classic_coin_m"
	dualOnlySamples       = "dual_investment"
)

// endpoints lists every endpoint the adapter calls; a fixture for any other is a mistake.
var endpoints = []endpoint{
	epServerTime, epTickerPrice, epSpotAccount, epAccountInfo, epUserAsset, epFundingAsset, epWalletValue,
	epFlexibleEarn, epLockedEarn, epDualInvest, epPMAccount, epPMBalance, epPMUMPositionRisk, epPMCMPositionRisk,
	epCrossMargin, epIsolatedMargin, epUMAccount, epUMPositionRisk, epUMMultiAssets, epUMSymbolConfig,
	epCMAccount, epCMPositionRisk, epUMExchangeInfo, epCMExchangeInfo,
	epFlexibleLoanOrders, epFlexibleLoanCollateral, epPMRetailCollateralRate,
}

func knownEndpoint(name string) (endpoint, bool) {
	for _, ep := range endpoints {
		if ep.String() == name {
			return ep, true
		}
	}
	return endpoint{}, false
}

// replay serves explicitly selected flat interface samples and verifies native authentication.
type replay struct {
	t          *testing.T
	answers    map[string]fixture.File // successful answers by request, as fixture headers name it
	failures   map[string]fixture.File // synthetic error answers by scenario
	serverTime int64
	started    time.Time

	mu    sync.Mutex
	calls map[string]int                           // by request
	queue map[string][]func(w http.ResponseWriter) // by endpoint
	fixed map[string]func(w http.ResponseWriter)   // by request, or by endpoint for every query
	// lenient answers a request with a bad key, signature, or timestamp with the matching error
	// fixture instead of failing the test; selected authentication tests provoke those.
	lenient bool
	secret  string
}

func newReplay(t *testing.T, selection string) (*replay, *Adapter) {
	t.Helper()
	r := &replay{
		t: t, answers: map[string]fixture.File{}, failures: map[string]fixture.File{}, started: time.Now(),
		calls: map[string]int{}, queue: map[string][]func(http.ResponseWriter){}, fixed: map[string]func(http.ResponseWriter){},
		secret: testSecret,
	}
	files, err := fixture.Load("testdata", sampleNames(selection)...)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		r.answers[f.Request.Endpoint()] = f
	}
	for _, variant := range []string{"invalid_key", "bad_signature", "stale_timestamp"} {
		r.failures[variant] = readFixture(t, "testdata/sapi_v1_account_info."+variant+".json")
	}
	var st struct {
		ServerTime int64 `json:"serverTime"`
	}
	if err := json.Unmarshal(r.answer(epServerTime, nil).Body, &st); err != nil {
		t.Fatal(err)
	}
	r.serverTime = st.ServerTime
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
	hosts := Hosts{API: server.URL, PAPI: server.URL, FAPI: server.URL, DAPI: server.URL}
	return r, New(&Options{Hosts: hosts, HTTP: offline.Client(t, server)})
}

// earnUSD values coin amounts with the synthetic tickers, as Binance values its earn wallet.
func (r *replay) earnUSD(amounts adapter.Totals) string {
	r.t.Helper()
	var rows []struct {
		Symbol string `json:"symbol"`
		Price  string `json:"price"`
	}
	if err := json.Unmarshal(r.answer(epTickerPrice, nil).Body, &rows); err != nil {
		r.t.Fatal(err)
	}
	prices := lastPrices{}
	for _, row := range rows {
		prices[row.Symbol] = row.Price
	}
	sum := new(big.Rat)
	for symbol, amount := range amounts {
		unit, ok := prices.usd(symbol)
		if !ok {
			r.t.Fatalf("no synthetic price for %s", symbol)
		}
		sum.Add(sum, new(big.Rat).Mul(amount, unit))
	}
	return sum.FloatString(8)
}

func readFixture(t *testing.T, path string) fixture.File {
	t.Helper()
	f, err := fixture.ReadSynthetic(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// requestOf names a call as fixture headers do: its method and target.
func requestOf(ep endpoint, params url.Values) string {
	return ep.method + " " + target(ep, params)
}

// answer returns the fixture that answers one call.
func (r *replay) answer(ep endpoint, params url.Values) fixture.File {
	r.t.Helper()
	f, ok := r.answers[requestOf(ep, params)]
	if !ok {
		r.t.Fatalf("no fixture for %s", requestOf(ep, params))
	}
	return f
}

func (r *replay) failure(scenario string) fixture.File {
	r.t.Helper()
	f, ok := r.failures[scenario]
	if !ok {
		r.t.Fatalf("no %s fixture", scenario)
	}
	return f
}

// then queues one-shot answers for an endpoint, served before the default fixture.
func (r *replay) then(ep endpoint, answers ...func(w http.ResponseWriter)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, answer := range answers {
		params := url.Values{}
		if ep == epFlexibleEarn || ep == epLockedEarn {
			params = simpleEarnQuery(i + 1)
		}
		name := requestOf(ep, params)
		r.queue[name] = append(r.queue[name], answer)
	}
}

// always replaces an endpoint's default answer for every query.
func (r *replay) always(ep endpoint, answer func(w http.ResponseWriter)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fixed[ep.String()] = answer
}

// alwaysAt replaces the default answer to one query of an endpoint.
func (r *replay) alwaysAt(ep endpoint, params url.Values, answer func(w http.ResponseWriter)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fixed[requestOf(ep, params)] = answer
}

// count returns how often an endpoint was called, with any query.
func (r *replay) count(ep endpoint) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for request, calls := range r.calls {
		if path, _, _ := strings.Cut(request, "?"); path == ep.String() {
			n += calls
		}
	}
	return n
}

// called lists the requests made so far.
func (r *replay) called() map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]bool{}
	for name, n := range r.calls {
		if n > 0 {
			out[name] = true
		}
	}
	return out
}

func serve(f fixture.File) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) { write(w, f.Status, f.Body) }
}

func status(code int, body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) { write(w, code, []byte(body)) }
}

func write(w http.ResponseWriter, code int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func (r *replay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	name := req.Method + " " + req.URL.Path
	request := name + unsignedQuery(req)
	r.mu.Lock()
	r.calls[request]++
	answer, lenient := r.fixed[request], r.lenient
	if answer == nil {
		answer = r.fixed[name]
	}
	if queue := r.queue[request]; len(queue) > 0 {
		answer, r.queue[request] = queue[0], queue[1:]
	}
	r.mu.Unlock()
	if ep, ok := knownEndpoint(name); ok && ep.signed {
		if scenario, msg := r.checkSigned(req); msg != "" {
			if !lenient {
				r.t.Errorf("%s: %s", name, msg)
			}
			serve(r.failures[scenario])(w)
			return
		}
	}
	if ep, ok := knownEndpoint(name); ok && ep.keyOnly {
		if req.Header.Get("X-Mbx-Apikey") != testKey {
			r.t.Errorf("%s: missing or wrong X-MBX-APIKEY header", name)
		}
		if req.URL.Query().Get("timestamp") != "" || req.URL.Query().Get("recvWindow") != "" || req.URL.Query().Get("signature") != "" {
			r.t.Errorf("%s: API-key-only request carried signing parameters", name)
		}
	}
	if answer != nil {
		answer(w)
		return
	}
	f, ok := r.answers[request]
	if !ok {
		r.t.Errorf("unexpected request %s", request)
		write(w, http.StatusNotFound, []byte(`{"code":-1100,"msg":"no fixture"}`))
		return
	}
	serve(f)(w)
}

// unsignedQuery is a request's query without the signing parameters, with its "?", as the
// adapter encodes it before signing.
func unsignedQuery(req *http.Request) string {
	query := req.URL.Query()
	for _, signing := range []string{"timestamp", "recvWindow", "signature"} {
		query.Del(signing)
	}
	if len(query) == 0 {
		return ""
	}
	return "?" + query.Encode()
}

// checkSigned returns the error scenario a signed request falls into and why, or empty strings.
func (r *replay) checkSigned(req *http.Request) (scenario, msg string) {
	if req.Header.Get("X-Mbx-Apikey") != testKey {
		return "invalid_key", "missing or wrong X-MBX-APIKEY header"
	}
	raw := req.URL.RawQuery
	idx := strings.LastIndex(raw, "&signature=")
	if idx < 0 {
		return "bad_signature", "signature is not the last parameter"
	}
	key, ed, err := adapter.BinancePrivateKey(r.secret)
	if err != nil {
		return "bad_signature", "test signing key is invalid"
	}
	if ed {
		signature, err := base64.StdEncoding.DecodeString(req.URL.Query().Get("signature"))
		if err != nil || !ed25519.Verify(key.Public().(ed25519.PublicKey), []byte(raw[:idx]), signature) ||
			raw[idx+len("&signature="):] != url.QueryEscape(base64.StdEncoding.EncodeToString(signature)) {
			return "bad_signature", "Ed25519 signature does not match"
		}
	} else {
		mac := hmac.New(sha256.New, []byte(r.secret))
		_, _ = mac.Write([]byte(raw[:idx]))
		if raw[idx+len("&signature="):] != hex.EncodeToString(mac.Sum(nil)) {
			return "bad_signature", "HMAC signature does not match"
		}
	}
	if req.URL.Query().Get("recvWindow") != recvWindowMillis {
		return "bad_signature", "recvWindow is not " + recvWindowMillis
	}
	ts, err := strconv.ParseInt(req.URL.Query().Get("timestamp"), 10, 64)
	if err != nil {
		return "stale_timestamp", "timestamp is not a number"
	}
	expected := r.serverTime + time.Since(r.started).Milliseconds()
	if diff := ts - expected; diff > 5000 || diff < -5000 {
		return "stale_timestamp", "timestamp is not aligned with the synthetic server time: off by " + strconv.FormatInt(diff, 10) + " ms"
	}
	return "", ""
}

func body[T any](t *testing.T, r *replay, ep endpoint, params url.Values) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(r.answer(ep, params).Body, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func rat(t *testing.T, value string) *big.Rat {
	t.Helper()
	out, ok := decimal.Parse(value)
	if !ok {
		t.Fatalf("not a decimal: %q", value)
	}
	return out
}

func deref(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

func reportOf(t *testing.T, batch adapter.Batch, accountType adapter.AccountType) adapter.AccountReport {
	t.Helper()
	for _, report := range batch.Reports {
		if report.AccountType == accountType {
			return report
		}
	}
	t.Fatalf("no %s report in %+v", accountType, batch.Reports)
	return adapter.AccountReport{}
}

func balanceOf(t *testing.T, report adapter.AccountReport, symbol string) adapter.Balance {
	t.Helper()
	for _, b := range report.Balances {
		if b.AssetSymbol == symbol {
			return b
		}
	}
	t.Fatalf("no %s balance in %s: %+v", symbol, report.AccountType, report.Balances)
	return adapter.Balance{}
}

func classOfErr(t *testing.T, err error) string {
	t.Helper()
	var adapterErr *adapter.Error
	if !errors.As(err, &adapterErr) {
		t.Fatalf("error %v is not an adapter error", err)
	}
	return adapterErr.Class
}

func collect(t *testing.T, a *Adapter, structure adapter.AccountStructure, accounts ...adapter.AccountType) adapter.Batch {
	t.Helper()
	batch, err := a.Collect(context.Background(), testCreds, structure, accounts)
	if err != nil {
		t.Fatal(err)
	}
	return batch
}

func TestFixturesHaveNoCredentialOrIdentityEcho(t *testing.T) {
	t.Parallel()

	err := filepath.WalkDir("testdata", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(raw)
		for _, forbidden := range []string{"apiKey", "secret", "signature=", "X-MBX-APIKEY"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s contains %q", path, forbidden)
			}
		}
		if ipv4.MatchString(strings.ReplaceAll(text, RedactedIP, "")) {
			t.Errorf("%s contains an IPv4 address other than the redaction placeholder", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := newReplay(t, "")
	var spot struct {
		UID int64 `json:"uid"`
	}
	if err := json.Unmarshal(r.answer(epSpotAccount, spotAccountQuery()).Body, &spot); err != nil || spot.UID != RedactedUID {
		t.Fatalf("api/v3/account uid %d is not the redaction placeholder: %v", spot.UID, err)
	}
}

func TestValidateReturnsTheUIDInBothStructures(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		structure adapter.AccountStructure
		selection string
	}{{adapter.StructureBinancePM, ""}, {adapter.StructureBinanceClassic, classicSamples}} {
		t.Run(string(tc.structure), func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t, tc.selection)
			result, err := a.Validate(context.Background(), testCreds, tc.structure)
			if err != nil {
				t.Fatal(err)
			}
			if result.ExternalRef != strconv.Itoa(RedactedUID) || result.MarginMode != "" {
				t.Fatalf("result %+v", result)
			}
			if r.count(epServerTime) != 1 || r.count(epAccountInfo) != 1 {
				t.Fatalf("clock synced %d times and structure read %d times, want 1 each", r.count(epServerTime), r.count(epAccountInfo))
			}
		})
	}
}

// Synthetic Ed25519 credentials reuse the existing response fixtures. This exercises signing for
// every signed endpoint in both structures; it does not establish live Ed25519 access.
func TestEd25519ValidateAndCollectBothStructures(t *testing.T) {
	for _, tc := range []struct {
		structure adapter.AccountStructure
		selection string
	}{{adapter.StructureBinancePM, ""}, {adapter.StructureBinanceClassic, classicSamples}} {
		t.Run(string(tc.structure), func(t *testing.T) {
			r, a := newReplay(t, tc.selection)
			r.secret = testEdCreds.APISecret
			if _, err := a.Validate(context.Background(), testEdCreds, tc.structure); err != nil {
				t.Fatal(err)
			}
			batch, err := a.Collect(context.Background(), testEdCreds, tc.structure, adapter.AccountTypeIDs(tc.structure))
			if err != nil {
				t.Fatal(err)
			}
			if len(batch.Reports) != len(adapter.AccountTypeIDs(tc.structure)) {
				t.Fatalf("got %d account reports", len(batch.Reports))
			}
			if r.count(epAccountInfo) != 2 || r.count(epSpotAccount) != 1 {
				t.Fatalf("account info %d times, spot account %d times", r.count(epAccountInfo), r.count(epSpotAccount))
			}
		})
	}
}

func TestStructureMismatchStopsBeforeAnyAccountRead(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		selection  string
		configured adapter.AccountStructure
		reported   string
	}{
		{"", adapter.StructureBinanceClassic, "Portfolio margin"},
		{classicSamples, adapter.StructureBinancePM, "Classic trading"},
	} {
		t.Run(string(tc.configured), func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t, tc.selection)
			_, validateErr := a.Validate(context.Background(), testCreds, tc.configured)
			_, collectErr := a.Collect(context.Background(), testCreds, tc.configured, adapter.AccountTypeIDs(tc.configured))
			for _, err := range []error{validateErr, collectErr} {
				if classOfErr(t, err) != adapter.ClassUnsupported || !strings.Contains(err.Error(), tc.reported) ||
					!strings.Contains(err.Error(), adapter.StructureName(tc.configured)) {
					t.Fatalf("mismatch error %v", err)
				}
			}
			for name := range r.called() {
				if name != epServerTime.String() && name != epAccountInfo.String() {
					t.Fatalf("%s was read after the structure mismatch", name)
				}
			}
		})
	}
}

func TestAnotherPlatformsStructureIsUnsupported(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	_, validateErr := a.Validate(context.Background(), testCreds, adapter.StructureOKXUnified)
	_, collectErr := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeSpot})
	for _, err := range []error{validateErr, collectErr} {
		if classOfErr(t, err) != adapter.ClassUnsupported {
			t.Fatalf("foreign structure error %v", err)
		}
	}
	if len(r.called()) != 0 {
		t.Fatalf("calls %v for a structure Binance does not have", r.called())
	}
}

func TestMissingStructureFlagIsNormalization(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epAccountInfo, status(http.StatusOK, `{"vipLevel":0,"isMarginEnabled":true,"isFutureEnabled":true}`))
	_, err := a.Validate(context.Background(), testCreds, adapter.StructureBinancePM)
	if classOfErr(t, err) != adapter.ClassNormalization || !strings.Contains(err.Error(), "isPortfolioMarginRetailEnabled") {
		t.Fatalf("error %v", err)
	}
}

func TestCollectMapsPortfolioMarginAccount(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	batch := collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin)
	if batch.MarginMode != "" {
		t.Fatalf("Binance has no margin mode, got %q", batch.MarginMode)
	}
	report := reportOf(t, batch, TypePortfolioMargin)
	if report.Status != adapter.StatusSucceeded || report.CollectedAt.IsZero() {
		t.Fatalf("report %+v", report)
	}
	account := body[pmAccount](t, r, epPMAccount, nil)
	checks := map[string][2]string{
		"equity":                       {deref(report.Equity), decimal.Compact(account.ActualEquity)},
		"adjustedEquity":               {deref(report.AdjustedEquity), decimal.Compact(account.AccountEquity)},
		"availableEquity":              {deref(report.AvailableEquity), decimal.Compact(account.TotalAvailable)},
		"marginRatio":                  {deref(report.ReportedMarginRatio), decimal.Compact(account.UniMMR)},
		"initialMarginRequirement":     {deref(report.InitialMarginRequirementUSD), decimal.Compact(account.AccountInitialMargin)},
		"maintenanceMarginRequirement": {deref(report.MaintenanceMarginRequirementUSD), decimal.Compact(account.AccountMaintMargin)},
	}
	for name, pair := range checks {
		if pair[0] != pair[1] {
			t.Errorf("%s = %s, want %s", name, pair[0], pair[1])
		}
	}

	wantBalances := map[string]adapter.Balance{
		"USDT": {AssetSymbol: "USDT", Equity: "999", Liability: new("11"), Interest: new("1"), UnrealizedPnl: new("10")},
		"BTC":  {AssetSymbol: "BTC", Equity: "-0.001", Liability: new("0"), Interest: new("0"), UnrealizedPnl: new("-0.002")},
	}
	if len(report.Balances) != len(wantBalances) {
		t.Fatalf("PM balances = %+v", report.Balances)
	}
	for _, got := range report.Balances {
		want, exists := wantBalances[got.AssetSymbol]
		if !exists || !reflect.DeepEqual(got, want) {
			t.Fatalf("PM balance = %+v, want %+v (exists=%v)", got, want, exists)
		}
		delete(wantBalances, got.AssetSymbol)
	}
}

func TestCollectPMBorrowingAndInterest(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	// Exercise debt and interest without subtracting negativeBalance twice.
	r.always(epPMBalance, status(http.StatusOK, `[{"asset":"USDT","totalWalletBalance":"-5","umUnrealizedPNL":"2","cmUnrealizedPNL":"-3","crossMarginBorrowed":"10","crossMarginInterest":"0.5","negativeBalance":"-5"}]`))
	report := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin), TypePortfolioMargin)
	if report.Status != adapter.StatusSucceeded || len(report.Balances) != 1 {
		t.Fatalf("synthetic borrowing report %+v", report)
	}
	b := balanceOf(t, report, "USDT")
	if b.Equity != "-16.5" || deref(b.Liability) != "10.5" || deref(b.Interest) != "0.5" || deref(b.UnrealizedPnl) != "-1" {
		t.Fatalf("borrowing and interest must reduce equity without subtracting negativeBalance twice: %+v", b)
	}
}

func TestCollectPMFuturesDebtIsLiability(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	// Futures debt is the negative part of the UM and CM wallets. It counts even while cross
	// margin funds hold the same coin, which is why negativeBalance cannot supply the liability.
	r.always(epPMBalance, status(http.StatusOK, `[
		{"asset":"USDT","totalWalletBalance":"-5","crossMarginFree":"8","crossMarginBorrowed":"10","crossMarginInterest":"0.5","umWalletBalance":"-3","cmWalletBalance":"0","negativeBalance":"-5"},
		{"asset":"BTC","totalWalletBalance":"0","crossMarginFree":"1","crossMarginBorrowed":"0","crossMarginInterest":"0","umWalletBalance":"-3","cmWalletBalance":"2","negativeBalance":"0"}
	]`))
	report := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin), TypePortfolioMargin)
	if report.Status != adapter.StatusSucceeded || len(report.Balances) != 2 {
		t.Fatalf("synthetic futures debt report %+v", report)
	}
	usdt := balanceOf(t, report, "USDT")
	if usdt.Equity != "-15.5" || deref(usdt.Liability) != "13.5" || deref(usdt.Interest) != "0.5" {
		t.Fatalf("cross margin borrowing, interest, and futures debt %+v", usdt)
	}
	btc := balanceOf(t, report, "BTC")
	if btc.Equity != "0" || deref(btc.Liability) != "1" {
		t.Fatalf("netting UM and CM wallets leaves one futures debt %+v", btc)
	}
}

func TestCollectMapsPortfolioMarginPositionsAndFuturesContracts(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	batch := collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin)
	report := reportOf(t, batch, TypePortfolioMargin)
	// Fixed synthetic expectations are independent of the production response decoder.
	want := map[string]struct {
		symbol, side, quantity, unit, kind, quote, settlement, contractSize string
		entry, mark, pnl, leverage                                          string
	}{
		"um:BTCUSDT:BOTH":     {"BTCUSDT", adapter.SideLong, "0.01", adapter.UnitBase, adapter.KindLinearPerpetual, "USDT", "USDT", "", "29000", "30000", "10", "5"},
		"cm:BTCUSD_PERP:BOTH": {"BTCUSD_PERP", adapter.SideShort, "2", adapter.UnitContracts, adapter.KindInversePerpetual, "USD", "BTC", "100", "20000", "25000", "-0.002", "3"},
	}
	if report.Status != adapter.StatusSucceeded || len(report.Positions) != len(want) {
		t.Fatalf("PM positions: %+v", report)
	}
	for _, got := range report.Positions {
		expected, ok := want[got.PositionKey]
		if !ok {
			t.Fatalf("unexpected or duplicate position: %+v", got)
		}
		if got.Side != expected.side || got.SourceQuantity != expected.quantity || got.SourceQuantityUnit != expected.unit {
			t.Errorf("%s holding = %+v, want %+v", got.PositionKey, got, expected)
		}
		futuresContract := got.FuturesContract
		if futuresContract.Symbol != expected.symbol || futuresContract.Kind != expected.kind || futuresContract.BaseAssetSymbol != "BTC" || futuresContract.QuoteAssetSymbol != expected.quote || futuresContract.SettlementAssetSymbol != expected.settlement || (expected.contractSize != "" && deref(futuresContract.ContractSize) != expected.contractSize) || (futuresContract.ContractSize == nil) != (expected.contractSize == "") {
			t.Errorf("%s futures contract = %+v, want %+v", got.PositionKey, futuresContract, expected)
		}
		if got.Margin != nil || got.LiquidationPrice != nil || deref(got.EntryPrice) != expected.entry || deref(got.MarkPrice) != expected.mark || deref(got.UnrealizedPnl) != expected.pnl || deref(got.Leverage) != expected.leverage {
			t.Errorf("%s measures = %+v, want %+v", got.PositionKey, got, expected)
		}
		delete(want, got.PositionKey)
	}
	if r.count(epUMExchangeInfo) != 1 || r.count(epCMExchangeInfo) != 1 {
		t.Fatalf("exchangeInfo fetched UM %d / CM %d times", r.count(epUMExchangeInfo), r.count(epCMExchangeInfo))
	}
	collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin)
	if r.count(epUMExchangeInfo) != 2 || r.count(epCMExchangeInfo) != 2 {
		t.Fatal("contract observations must be refreshed for each collection run")
	}
}

func TestContractKinds(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t, "")
	c := a.client(testCreds)
	um, err := fetchFuturesContracts(context.Background(), c, marketUM)
	if err != nil {
		t.Fatal(err)
	}
	_, cmAdapter := newReplay(t, classicCoinM)
	cm, err := fetchFuturesContracts(context.Background(), cmAdapter.client(testCreds), marketCM)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, set := range []*futuresContractSet{um, cm} {
		for symbol, in := range set.bySymbol {
			kinds[in.Kind]++
			delivery := in.Kind == adapter.KindLinearDelivery || in.Kind == adapter.KindInverseDelivery
			if delivery != (in.ExpiryAt != nil) {
				t.Errorf("%s %s expiry %v", symbol, in.Kind, in.ExpiryAt)
			}
			if delivery && !strings.Contains(symbol, "_") {
				t.Errorf("%s is mapped as delivery", symbol)
			}
		}
	}
	for _, kind := range []string{adapter.KindLinearPerpetual, adapter.KindLinearDelivery, adapter.KindInversePerpetual, adapter.KindInverseDelivery} {
		if kinds[kind] == 0 {
			t.Errorf("fixtures cover no %s contract; re-record with the coverage sample", kind)
		}
	}
	for symbol, in := range um.bySymbol {
		if strings.HasSuffix(symbol, "USDT") && in.Kind != adapter.KindLinearPerpetual {
			t.Errorf("%s (including TRADIFI_PERPETUAL) should be linear_perpetual, got %s", symbol, in.Kind)
		}
	}
}

func TestCollectMapsWalletsAndEarn(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	// The synthetic aggregate matches the selected savings, dual principal and prices.
	r.always(epWalletValue, status(http.StatusOK, mappingEarnWallet))
	batch := collect(t, a, adapter.StructureBinancePM, TypeSpot, TypeFunding, TypeEarn)
	for _, tc := range []struct {
		accountType adapter.AccountType
		balances    map[string]struct{ equity, available string }
	}{
		{TypeSpot, map[string]struct{ equity, available string }{"USDT": {"110", "100"}, "ETH": {"0.2", "0.2"}}},
		{TypeFunding, map[string]struct{ equity, available string }{"USDT": {"16", "10"}}},
	} {
		report := reportOf(t, batch, tc.accountType)
		if report.Status != adapter.StatusSucceeded || report.Equity != nil || report.AdjustedEquity != nil || report.ReportedMarginRatio != nil || len(report.Balances) != len(tc.balances) {
			t.Fatalf("%s wallet report: %+v", tc.accountType, report)
		}
		for _, got := range report.Balances {
			want, ok := tc.balances[got.AssetSymbol]
			if !ok || got.Equity != want.equity || deref(got.AvailableToWithdraw) != want.available || deref(got.AvailableToTrade) != want.available {
				t.Errorf("%s balance = %+v, want %+v", tc.accountType, got, want)
			}
			delete(tc.balances, got.AssetSymbol)
		}
	}
	// The account endpoint includes a receipt token; collection must use getUserAsset instead.
	if r.count(epSpotAccount) != 0 || r.count(epUserAsset) != 1 {
		t.Fatal("Spot collection must use getUserAsset rather than account balances with earn receipts")
	}
	spotAccount := body[struct {
		Balances []struct {
			Asset string `json:"asset"`
		} `json:"balances"`
	}](t, r, epSpotAccount, spotAccountQuery())
	hasReceipt := false
	for _, b := range spotAccount.Balances {
		hasReceipt = hasReceipt || strings.HasPrefix(b.Asset, "LD")
	}
	for _, b := range reportOf(t, batch, TypeSpot).Balances {
		if strings.HasPrefix(b.AssetSymbol, "LD") && b.AssetSymbol != "LDO" {
			t.Errorf("spot balance %s is a Simple Earn receipt", b.AssetSymbol)
		}
	}
	if !hasReceipt {
		t.Fatal("synthetic api/v3/account response must retain its LDUSDT receipt")
	}
	earn := reportOf(t, batch, TypeEarn)
	if earn.Status != adapter.StatusSucceeded {
		t.Fatalf("earn report %+v", earn)
	}
	want := map[string]string{"USDT": "2", "ETH": "0.01"}
	if len(earn.Balances) != len(want) {
		t.Fatalf("earn balances %+v, want %+v", earn.Balances, want)
	}
	for _, got := range earn.Balances {
		if amount, ok := want[got.AssetSymbol]; !ok || got.Equity != amount {
			t.Errorf("earn balance %+v, want %s", got, amount)
		}
		delete(want, got.AssetSymbol)
	}
	if r.count(epWalletValue) != 1 {
		t.Fatalf("the earn valuation was read %d times, want once", r.count(epWalletValue))
	}
}

func TestEarnAddsPledgedLoanCollateralToTheFlexiblePosition(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	// A recorded Flexible Loan account shows totalAmount 1.91009022 with collateralAmount 0.1:
	// Binance reports the pledged part separately while the Earn wallet balance includes it.
	r.always(epFlexibleEarn, status(http.StatusOK, `{"total":1,"rows":[{"asset":"BNB","totalAmount":"1.91","collateralAmount":"0.1","productId":"BNB001","canRedeem":true}]}`))
	r.always(epLockedEarn, status(http.StatusOK, `{"total":0,"rows":[]}`))
	r.always(epWalletValue, status(http.StatusOK, `[{"activate":true,"balance":"0","walletName":"Spot"},{"activate":true,"balance":"804","walletName":"Earn"}]`))
	// The Earn valuation is 2.01 BNB at 400 USD; only the sum of both fields reconciles with it.
	r.always(epTickerPrice, status(http.StatusOK, `[{"symbol":"BNBUSDT","price":"400"}]`))
	report := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeEarn), TypeEarn)
	if report.Status != adapter.StatusSucceeded || len(report.EarnPositions) != 1 {
		t.Fatalf("report %+v", report)
	}
	if got := balanceOf(t, report, "BNB"); got.Equity != "2.01" {
		t.Fatalf("BNB balance %+v, want the pledged collateral included once", got)
	}
	position := report.EarnPositions[0]
	if len(position.Assets) != 1 || position.Assets[0].Amount != "2.01" {
		t.Fatalf("position assets %+v", position.Assets)
	}
	var pledged string
	for _, detail := range position.Details {
		if detail.Label == "Pledged as loan collateral" && detail.Value != nil {
			pledged = *detail.Value
		}
	}
	if pledged != "0.1" {
		t.Fatalf("pledged collateral detail %q in %+v", pledged, position.Details)
	}
}

func TestEarnSeparatesSimpleEarnAndDualInvestment(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.then(epFlexibleEarn,
		status(http.StatusOK, `{"total":3,"rows":[{"asset":"USDT","totalAmount":"1.5","collateralAmount":"0"},{"asset":"SOL","totalAmount":"0.2","collateralAmount":"0"}]}`),
		status(http.StatusOK, `{"total":3,"rows":[{"asset":"ETH","totalAmount":"0.01","collateralAmount":"0"}]}`))
	r.then(epLockedEarn, status(http.StatusOK, `{"total":1,"rows":[{"asset":"USDT","amount":"10","positionId":1}]}`))
	// PURCHASE_SUCCESS spans two pages, and its ETH position starts settling between that read and
	// the SETTLING one, so both list it. REFUNDING keeps the synthetic account's empty answer.
	r.alwaysAt(epDualInvest, dualInvestmentQuery("PENDING", 1), status(http.StatusOK,
		`{"total":1,"list":[{"id":4,"investCoin":"USDC","subscriptionAmount":"20","purchaseStatus":"PENDING"}]}`))
	r.alwaysAt(epDualInvest, dualInvestmentQuery("PURCHASE_SUCCESS", 1), status(http.StatusOK,
		`{"total":2,"list":[{"id":"1","investCoin":"USDT","subscriptionAmount":"100","purchaseStatus":"PURCHASE_SUCCESS"}]}`))
	r.alwaysAt(epDualInvest, dualInvestmentQuery("PURCHASE_SUCCESS", 2), status(http.StatusOK,
		`{"total":2,"list":[{"id":"2","investCoin":"ETH","subscriptionAmount":"0.5","purchaseStatus":"PURCHASE_SUCCESS"}]}`))
	r.alwaysAt(epDualInvest, dualInvestmentQuery("SETTLING", 1), status(http.StatusOK,
		`{"total":1,"list":[{"id":"2","investCoin":"ETH","subscriptionAmount":"0.5","purchaseStatus":"SETTLING"}]}`))
	want := map[string]string{"USDT": "111.5", "SOL": "0.2", "ETH": "0.51", "USDC": "20"}
	value := adapter.Totals{}
	for symbol, amount := range want {
		if err := value.Add("test", symbol, rat(t, amount)); err != nil {
			t.Fatal(err)
		}
	}
	r.always(epWalletValue, status(http.StatusOK, `[{"activate":true,"balance":"0","walletName":"Spot"},{"activate":true,"balance":"`+r.earnUSD(value)+`","walletName":"Earn"}]`))
	batch := collect(t, a, adapter.StructureBinancePM, TypeEarn, TypeDualInvestment)
	earn := reportOf(t, batch, TypeEarn)
	dual := reportOf(t, batch, TypeDualInvestment)
	if dual.Status != adapter.StatusSucceeded || len(dual.DualPositions) != 3 {
		t.Fatalf("dual report %+v", dual)
	}
	if balanceOf(t, earn, "USDT").Equity != "11.5" || balanceOf(t, dual, "USDT").Equity != "100" {
		t.Fatal("principal must be separated from savings")
	}
	if earn.Status != adapter.StatusSucceeded {
		t.Fatalf("earn report %+v", earn)
	}
	got := map[string]string{}
	for _, b := range append(earn.Balances, dual.Balances...) {
		got[b.AssetSymbol] = decimal.Format(decimal.Add(decimalOrZero(got[b.AssetSymbol]), rat(t, b.Equity)))
	}
	if len(got) != len(want) {
		t.Fatalf("earn balances %v, want %v", got, want)
	}
	for symbol, equity := range want {
		if got[symbol] != equity {
			t.Fatalf("earn balances %v, want %v: a position listed under two states is counted once", got, want)
		}
	}
	if r.count(epFlexibleEarn) != 2 || r.count(epDualInvest) != 5 {
		t.Fatalf("flexible pages %d, dual investment pages %d; want 2 and 5", r.count(epFlexibleEarn), r.count(epDualInvest))
	}
}

func TestDualInvestmentQueriesOnlyRunningStates(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	collect(t, a, adapter.StructureBinancePM, TypeEarn)
	var queried []string
	for request := range r.called() {
		path, query, _ := strings.Cut(request, "?")
		if path != epDualInvest.String() {
			continue
		}
		values, err := url.ParseQuery(query)
		if err != nil || values.Get("pageIndex") != "1" || values.Get("pageSize") != strconv.Itoa(pageSize) {
			t.Fatalf("dual investment request %s", request)
		}
		queried = append(queried, values.Get("status"))
	}
	slices.Sort(queried)
	if want := []string{"PENDING", "PURCHASE_SUCCESS", "REFUNDING", "SETTLING"}; !slices.Equal(queried, want) {
		t.Fatalf("queried states %v, want %v: finished positions are never read", queried, want)
	}
}

// dualInvestmentAnswer is a dual investment page holding one 0.25 ETH position in state.
func dualInvestmentAnswer(state string) func(w http.ResponseWriter) {
	return status(http.StatusOK, `{"total":1,"list":[{"id":"7","investCoin":"ETH","subscriptionAmount":"0.25","purchaseStatus":"`+state+`"}]}`)
}

func TestDualInvestmentStatuses(t *testing.T) {
	t.Parallel()

	for _, state := range runningDualInvestmentStates() {
		t.Run(state+" is counted", func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t, "")
			for _, other := range runningDualInvestmentStates() {
				r.alwaysAt(epDualInvest, dualInvestmentQuery(other, 1), status(http.StatusOK, `{"total":0,"list":[]}`))
			}
			r.alwaysAt(epDualInvest, dualInvestmentQuery(state, 1), dualInvestmentAnswer(state))
			r.always(epWalletValue, status(http.StatusOK, `[{"activate":true,"balance":"522","walletName":"Earn"}]`))
			earn := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeDualInvestment), TypeDualInvestment)
			if earn.Status != adapter.StatusSucceeded || balanceOf(t, earn, "ETH").Equity != "0.25" {
				t.Fatalf("earn report %+v", earn)
			}
		})
	}
	// A query answered with a finished, undocumented, or other running state no longer shows which
	// positions are running.
	unexpected := []string{"EXERCISING", "SETTLING"}
	for _, state := range slices.Sorted(maps.Keys(dualInvestmentStates)) {
		if !dualInvestmentStates[state] {
			unexpected = append(unexpected, state)
		}
	}
	for _, state := range unexpected {
		t.Run("PURCHASE_SUCCESS answered with "+state, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t, "")
			r.alwaysAt(epDualInvest, dualInvestmentQuery("PURCHASE_SUCCESS", 1), dualInvestmentAnswer(state))
			batch := collect(t, a, adapter.StructureBinancePM, TypeEarn, TypeSpot)
			earn := reportOf(t, batch, TypeEarn)
			if earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassNormalization || !strings.Contains(earn.ErrorDetail, state) {
				t.Fatalf("earn report %+v", earn)
			}
			if reportOf(t, batch, TypeSpot).Status != adapter.StatusSucceeded {
				t.Fatal("spot must not fail with earn")
			}
		})
	}
}

func TestDualInvestmentCountsPrincipal(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t, dualOnlySamples)
	earn := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeDualInvestment), TypeDualInvestment)
	if earn.Status != adapter.StatusSucceeded || len(earn.Balances) != 2 || balanceOf(t, earn, "USDT").Equity != "10" || balanceOf(t, earn, "SOL").Equity != "0.1" {
		t.Fatalf("earn report %+v: both synthetic principal balances must be counted", earn)
	}
}

func TestEarnCompletenessCheck(t *testing.T) {
	t.Parallel()

	t.Run("an unread product fails Earn", func(t *testing.T) {
		t.Parallel()
		r, a := newReplay(t, dualOnlySamples)
		r.always(epWalletValue, status(http.StatusOK, `[{"activate":true,"balance":"5000","walletName":"Earn"}]`))
		batch := collect(t, a, adapter.StructureBinancePM, TypeEarn, TypeSpot)
		earn := reportOf(t, batch, TypeEarn)
		if earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassUnsupported ||
			!strings.Contains(earn.ErrorDetail, "5000.00") || !strings.Contains(earn.ErrorDetail, "12.00") {
			t.Fatalf("earn report %+v", earn)
		}
		if reportOf(t, batch, TypeSpot).Status != adapter.StatusSucceeded {
			t.Fatal("spot must not fail with earn")
		}
	})
	t.Run("the tolerance absorbs price differences", func(t *testing.T) {
		t.Parallel()
		r, a := newReplay(t, dualOnlySamples)
		r.always(epWalletValue, status(http.StatusOK, `[{"activate":true,"balance":"12.99","walletName":"Earn"}]`))
		if earn := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeEarn), TypeEarn); earn.Status != adapter.StatusSucceeded {
			t.Fatalf("earn report %+v", earn)
		}
	})
	t.Run("no Earn wallet is a normalization failure", func(t *testing.T) {
		t.Parallel()
		r, a := newReplay(t, dualOnlySamples)
		r.always(epWalletValue, status(http.StatusOK, `[{"activate":true,"balance":"0","walletName":"Spot"}]`))
		if earn := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeEarn), TypeEarn); earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassNormalization {
			t.Fatalf("earn report %+v", earn)
		}
	})
	t.Run("a coin without a price skips the check", func(t *testing.T) {
		t.Parallel()
		r, a := newReplay(t, dualOnlySamples)
		r.always(epTickerPrice, status(http.StatusServiceUnavailable, ``))
		r.alwaysAt(epDualInvest, dualInvestmentQuery("PURCHASE_SUCCESS", 1), status(http.StatusOK,
			`{"total":1,"list":[{"id":"7","investCoin":"BNB","subscriptionAmount":"3","purchaseStatus":"PURCHASE_SUCCESS"}]}`))
		r.always(epWalletValue, status(http.StatusOK, `[{"activate":true,"balance":"5000","walletName":"Earn"}]`))
		if earn := reportOf(t, collect(t, a, adapter.StructureBinancePM, TypeEarn), TypeEarn); earn.Status != adapter.StatusSucceeded {
			t.Fatalf("earn report %+v", earn)
		}
	})
}

func TestClassicCrossMargin(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, classicSamples)
	report := reportOf(t, collect(t, a, adapter.StructureBinanceClassic, TypeCrossMargin), TypeCrossMargin)
	if report.Status != adapter.StatusSucceeded || report.Equity != nil || report.AdjustedEquity != nil || report.ReportedInitialMarginRatio != nil {
		t.Fatalf("report %+v: a classic wallet is valued from its balances", report)
	}
	account := body[crossMarginAccount](t, r, epCrossMargin, nil)
	if deref(report.ReportedMarginRatio) != decimal.Compact(account.MarginLevel) {
		t.Fatalf("margin level %s, want %s", deref(report.ReportedMarginRatio), account.MarginLevel)
	}
	if len(report.Balances) != 2 {
		t.Fatalf("balances %+v: the all-zero ETH row is omitted", report.Balances)
	}
	usdt := balanceOf(t, report, "USDT")
	if usdt.Equity != "-50.00416667" || deref(usdt.Liability) != "100.00416667" || deref(usdt.Interest) != "0.00416667" || usdt.AvailableToTrade != nil {
		t.Fatalf("USDT %+v", usdt)
	}
	if btc := balanceOf(t, report, "BTC"); btc.Equity != "0.004995" || deref(btc.Liability) != "0" {
		t.Fatalf("BTC %+v", btc)
	}
}

func TestClassicCrossMarginNotCreatedIsEmpty(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, classicSamples)
	r.always(epCrossMargin, status(http.StatusOK, `{"created":false,"marginLevel":"999","userAssets":[]}`))
	report := reportOf(t, collect(t, a, adapter.StructureBinanceClassic, TypeCrossMargin), TypeCrossMargin)
	if report.Status != adapter.StatusSucceeded || len(report.Balances) != 0 || report.ReportedMarginRatio != nil {
		t.Fatalf("report %+v", report)
	}
}

func TestClassicIsolatedMarginSumsCoinsAcrossPairs(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t, classicSamples)
	report := reportOf(t, collect(t, a, adapter.StructureBinanceClassic, TypeIsolatedMargin), TypeIsolatedMargin)
	if report.Status != adapter.StatusSucceeded || report.Equity != nil || report.ReportedMarginRatio != nil || len(report.Balances) != 3 {
		t.Fatalf("report %+v", report)
	}
	usdt := balanceOf(t, report, "USDT")
	if usdt.Equity != "699.97916667" || deref(usdt.Liability) != "500.02083333" || deref(usdt.Interest) != "0.02083333" {
		t.Fatalf("USDT across BTCUSDT and ETHUSDT %+v", usdt)
	}
	if balanceOf(t, report, "BTC").Equity != "0.1" || balanceOf(t, report, "ETH").Equity != "1" {
		t.Fatalf("base coins %+v", report.Balances)
	}
}

func TestClassicMultiAssetsWithOneWayPosition(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, classicSamples)
	// Preserve the synthetic Multi-Assets position's illustrative configuration.
	r.always(epUMSymbolConfig, status(http.StatusOK, `[{"symbol":"BTCUSDT","marginType":"CROSSED","isAutoAddMargin":false,"leverage":21,"maxNotionalValue":"1000000"}]`))
	report := reportOf(t, collect(t, a, adapter.StructureBinanceClassic, TypeUMFutures), TypeUMFutures)
	if report.Status != adapter.StatusSucceeded || report.Equity != nil || report.ReportedMarginRatio != nil {
		t.Fatalf("report %+v", report)
	}
	account := body[futuresAccount](t, r, epUMAccount, nil)
	checks := map[string][2]string{
		"adjustedEquity":               {deref(report.AdjustedEquity), decimal.Compact(account.TotalMarginBalance)},
		"availableEquity":              {deref(report.AvailableEquity), decimal.Compact(account.AvailableBalance)},
		"initialMarginRequirement":     {deref(report.InitialMarginRequirementUSD), decimal.Compact(account.TotalInitialMargin)},
		"maintenanceMarginRequirement": {deref(report.MaintenanceMarginRequirementUSD), decimal.Compact(account.TotalMaintMargin)},
	}
	for name, pair := range checks {
		if pair[0] != pair[1] || pair[0] == "0" {
			t.Errorf("%s = %s, want %s", name, pair[0], pair[1])
		}
	}
	if len(report.Balances) != 2 {
		t.Fatalf("balances %+v: only the two nonzero asset rows are kept", report.Balances)
	}
	usdt := balanceOf(t, report, "USDT")
	if usdt.Equity != "101.5" || deref(usdt.UnrealizedPnl) != "1.5" || deref(usdt.AvailableToTrade) != "90" || deref(usdt.AvailableToWithdraw) != "80" {
		t.Fatalf("USDT %+v", usdt)
	}
	if eth := balanceOf(t, report, "ETH"); eth.Equity != "0.01" || deref(eth.AvailableToTrade) != "0.005" || deref(eth.AvailableToWithdraw) != "0.004" {
		t.Fatalf("ETH %+v", eth)
	}
	if len(report.Positions) != 1 {
		t.Fatalf("positions %+v", report.Positions)
	}
	p := report.Positions[0]
	if p.PositionKey != "um:BTCUSDT:BOTH" || p.SourceQuantityUnit != adapter.UnitBase || p.SourceQuantity != "0.01" || p.Side != adapter.SideLong ||
		deref(p.Leverage) != "21" || p.LiquidationPrice != nil || p.FuturesContract.Kind != adapter.KindLinearPerpetual {
		t.Fatalf("position %+v", p)
	}
	if r.count(epUMSymbolConfig) != 1 {
		t.Fatalf("symbol configuration read %d times, want once", r.count(epUMSymbolConfig))
	}
}

func TestClassicUSDMFuturesInSingleAssetModeKeepsAccountFigures(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t, classicSingleAsset)
	report := reportOf(t, collect(t, a, adapter.StructureBinanceClassic, TypeUMFutures), TypeUMFutures)
	if report.Status != adapter.StatusSucceeded || deref(report.AdjustedEquity) != "101.5" ||
		deref(report.AvailableEquity) != "100" || deref(report.InitialMarginRequirementUSD) != "12.15" ||
		deref(report.MaintenanceMarginRequirementUSD) != "2.43" ||
		report.ReportedInitialMarginRatio != nil || report.ReportedMaintenanceMarginRatio != nil || len(report.Balances) != 1 {
		t.Fatalf("report %+v: Single-Asset account figures were not retained", report)
	}
}

func TestClassicUSDMWithoutPositionSkipsSymbolConfig(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, classicSamples)
	r.always(epUMPositionRisk, status(http.StatusOK, `[]`))
	report := reportOf(t, collect(t, a, adapter.StructureBinanceClassic, TypeUMFutures), TypeUMFutures)
	if report.Status != adapter.StatusSucceeded || len(report.Positions) != 0 || r.count(epUMSymbolConfig) != 0 {
		t.Fatalf("report %+v, symbol configuration read %d times", report, r.count(epUMSymbolConfig))
	}
}

func TestClassicCOINMFuturesOmitsZeroRows(t *testing.T) {
	t.Parallel()
	_, a := newReplay(t, classicCoinM)
	report := reportOf(t, collect(t, a, adapter.StructureBinanceClassic, TypeCMFutures), TypeCMFutures)
	if report.Status != adapter.StatusSucceeded || report.Equity != nil || report.AdjustedEquity != nil || len(report.Balances) != 1 {
		t.Fatalf("report %+v", report)
	}
	if eth := balanceOf(t, report, "ETH"); eth.Equity != "0.011" || deref(eth.AvailableToWithdraw) != "0.007" {
		t.Fatalf("ETH %+v", eth)
	}
	if len(report.Positions) != 2 {
		t.Fatalf("positions %+v: only the two nonzero rows are retained", report.Positions)
	}
}

func TestClassicWalletsBinanceSaysAreNotOpenedReportEmpty(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, classicSamples)
	r.always(epAccountInfo, status(http.StatusOK, `{"vipLevel":0,"isMarginEnabled":false,"isFutureEnabled":false,"isOptionsEnabled":false,"isPortfolioMarginRetailEnabled":false}`))
	batch := collect(t, a, adapter.StructureBinanceClassic, TypeCrossMargin, TypeIsolatedMargin, TypeUMFutures, TypeCMFutures)
	for _, report := range batch.Reports {
		if report.Status != adapter.StatusSucceeded || len(report.Balances) != 0 || len(report.Positions) != 0 || report.CollectedAt.IsZero() {
			t.Fatalf("%s report %+v", report.AccountType, report)
		}
	}
	for _, ep := range []endpoint{epCrossMargin, epIsolatedMargin, epUMMultiAssets, epUMAccount, epUMPositionRisk, epCMAccount, epCMPositionRisk} {
		if r.count(ep) != 0 {
			t.Fatalf("%s was read for a wallet that is not opened", ep)
		}
	}
}

func TestClassicBatchValuesEveryAccount(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, classicSamples)
	// The synthetic aggregate matches the selected savings, dual principal and prices.
	r.always(epWalletValue, status(http.StatusOK, mappingEarnWallet))
	batch := collect(t, a, adapter.StructureBinanceClassic, classicTypes...)
	if len(batch.Reports) != len(classicTypes) {
		t.Fatalf("%d reports for %d account types", len(batch.Reports), len(classicTypes))
	}
	priced := map[string]bool{}
	for _, p := range batch.Prices {
		priced[p.CanonicalAssetSymbol] = true
	}
	for _, report := range batch.Reports {
		if report.Status != adapter.StatusSucceeded {
			t.Fatalf("%s failed: %s %s", report.AccountType, report.ErrorClass, report.ErrorDetail)
		}
		for _, b := range report.Balances {
			if !adapter.USDEquivalent(b.AssetSymbol) && !priced[b.AssetSymbol] {
				t.Errorf("%s balance %s has no price", report.AccountType, b.AssetSymbol)
			}
		}
	}
	for _, ep := range []endpoint{epPMAccount, epPMBalance, epPMUMPositionRisk, epPMCMPositionRisk} {
		if r.count(ep) != 0 {
			t.Fatalf("Classic trading read the portfolio margin endpoint %s", ep)
		}
	}
}

func TestAccountTypeOfTheOtherStructureFailsOnlyItself(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	batch := collect(t, a, adapter.StructureBinancePM, TypeUMFutures, TypeSpot)
	if um := reportOf(t, batch, TypeUMFutures); um.Status != adapter.StatusFailed || um.ErrorClass != adapter.ClassUnsupported {
		t.Fatalf("um_futures under portfolio margin %+v", um)
	}
	if reportOf(t, batch, TypeSpot).Status != adapter.StatusSucceeded || r.count(epUMAccount) != 0 {
		t.Fatal("spot must still be collected and no classic endpoint read")
	}
}

func TestCollectPrices(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	// The synthetic aggregate matches the selected savings, dual principal and prices.
	r.always(epWalletValue, status(http.StatusOK, mappingEarnWallet))
	batch := collect(t, a, adapter.StructureBinancePM, pmTypes...)
	priced := map[string]adapter.Price{}
	for _, p := range batch.Prices {
		priced[p.CanonicalAssetSymbol] = p
		if p.QuoteCanonicalAssetSymbol != "USDT" && p.QuoteCanonicalAssetSymbol != "USDC" {
			t.Errorf("%s quoted in %s", p.CanonicalAssetSymbol, p.QuoteCanonicalAssetSymbol)
		}
		if p.RetrievedAt.IsZero() {
			t.Errorf("%s has no observation time", p.CanonicalAssetSymbol)
		}
		for _, report := range batch.Reports {
			if p.RetrievedAt.After(report.CollectedAt) {
				t.Errorf("price %s observed after the %s report; valuation would not pick it", p.CanonicalAssetSymbol, report.AccountType)
			}
		}
	}
	for _, stable := range []string{"USDT", "USDC", "USD"} {
		if _, ok := priced[stable]; ok {
			t.Errorf("%s must not get a price row", stable)
		}
	}
	for _, report := range batch.Reports {
		if report.Status != adapter.StatusSucceeded {
			t.Fatalf("%s failed: %s %s", report.AccountType, report.ErrorClass, report.ErrorDetail)
		}
		for _, b := range report.Balances {
			if !adapter.USDEquivalent(b.AssetSymbol) {
				if _, ok := priced[b.AssetSymbol]; !ok {
					t.Errorf("%s balance %s has no price", report.AccountType, b.AssetSymbol)
				}
			}
		}
	}
}

func TestPricesFallBackToUSDC(t *testing.T) {
	t.Parallel()

	reports := []adapter.AccountReport{{Balances: []adapter.Balance{{AssetSymbol: "AAA"}, {AssetSymbol: "BBB"}, {AssetSymbol: "CCC"}, {AssetSymbol: "USDT"}}}}
	table := lastPrices{"AAAUSDT": "2", "AAAUSDC": "2.1", "BBBUSDC": "3", "CCCFDUSD": "4"}
	prices := adapter.QuotePrices(reports, quotes, table.quote, time.Unix(1, 0))
	if len(prices) != 2 || prices[0].CanonicalAssetSymbol != "AAA" || prices[0].QuoteCanonicalAssetSymbol != "USDT" || prices[1].CanonicalAssetSymbol != "BBB" || prices[1].QuoteCanonicalAssetSymbol != "USDC" {
		t.Fatalf("prices %+v", prices)
	}
}

// Binance keeps delisted pairs in the ticker at price 0, such as the synthetic BCPTUSDC; such a
// pair must not value a coin at zero.
func TestDelistedPairIsNotAPrice(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	synthetic, _ := a.lastPrices(context.Background(), a.client(testCreds))
	if _, ok := synthetic.quote("BCPT", "USDC"); ok {
		t.Fatal("the synthetic BCPTUSDC pair is listed at price 0 and must not price BCPT")
	}
	r.always(epTickerPrice, status(http.StatusOK, `[{"symbol":"AAAUSDT","price":"0.00000000"},{"symbol":"AAAUSDC","price":"2.5"}]`))
	prices, _ := a.lastPrices(context.Background(), a.client(testCreds))
	reports := []adapter.AccountReport{{Balances: []adapter.Balance{{AssetSymbol: "AAA"}}}}
	got := adapter.QuotePrices(reports, quotes, prices.quote, time.Unix(1, 0))
	if len(got) != 1 || got[0].QuoteCanonicalAssetSymbol != "USDC" || got[0].Price != "2.5" {
		t.Fatalf("prices %+v: the delisted USDT pair must give way to the USDC one", got)
	}
}

func TestTickerFailureKeepsReports(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epTickerPrice, status(http.StatusServiceUnavailable, ``))
	batch := collect(t, a, adapter.StructureBinancePM, pmTypes...)
	if len(batch.Prices) != 0 {
		t.Fatalf("prices %+v after a ticker failure", batch.Prices)
	}
	for _, report := range batch.Reports {
		if report.Status != adapter.StatusSucceeded {
			t.Fatalf("%s failed with the ticker: %+v", report.AccountType, report)
		}
	}
}

func TestAuthenticationFailsTheBatch(t *testing.T) {
	t.Parallel()

	for _, scenario := range []string{"invalid_key", "bad_signature"} {
		for _, ep := range []endpoint{epAccountInfo, epPMAccount} {
			t.Run(scenario+" "+ep.path, func(t *testing.T) {
				t.Parallel()
				r, a := newReplay(t, "")
				r.always(ep, serve(r.failure(scenario)))
				_, err := a.Collect(context.Background(), testCreds, adapter.StructureBinancePM, pmTypes)
				if classOfErr(t, err) != adapter.ClassAuthentication {
					t.Fatalf("%s on %s: error %v", scenario, ep, err)
				}
				if !adapter.StopsScheduling(classOfErr(t, err)) {
					t.Fatal("authentication must stop scheduling")
				}
			})
		}
	}
}

func TestErrorDetailNamesBinanceCodeOnly(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epAccountInfo, serve(r.failure("invalid_key")))
	_, err := a.Collect(context.Background(), testCreds, adapter.StructureBinancePM, []adapter.AccountType{TypePortfolioMargin})
	_, detail := adapter.Classify(err)
	if !strings.Contains(detail, "GET /sapi/v1/account/info") || !strings.Contains(detail, "-2015") {
		t.Fatalf("detail %q", detail)
	}
	if strings.Contains(detail, testKey) || strings.Contains(detail, "{") {
		t.Fatalf("detail %q echoes a key or a body", detail)
	}
}

func TestStaleTimestampResyncsAndRetries(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.then(epAccountInfo, serve(r.failure("stale_timestamp")))
	batch := collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin)
	if reportOf(t, batch, TypePortfolioMargin).Status != adapter.StatusSucceeded {
		t.Fatal("the retried call must succeed")
	}
	if r.count(epServerTime) != 2 || r.count(epAccountInfo) != 2 {
		t.Fatalf("server time %d, account info %d calls; want one resync and one retry", r.count(epServerTime), r.count(epAccountInfo))
	}
}

func TestErrorClasses(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		status int
		body   string
		class  string
	}{
		{http.StatusTooManyRequests, `{"code":-1003,"msg":"Too many requests."}`, adapter.ClassRateLimited},
		{http.StatusTeapot, `{"code":-1003,"msg":"Way too many requests; IP banned."}`, adapter.ClassRateLimited},
		{http.StatusForbidden, ``, adapter.ClassRateLimited},
		{http.StatusInternalServerError, ``, adapter.ClassTemporary},
		{http.StatusServiceUnavailable, `{"code":-1001,"msg":"Internal error; unable to process your request."}`, adapter.ClassTemporary},
		{http.StatusUnauthorized, ``, adapter.ClassAuthentication},
		{http.StatusBadRequest, `{"code":-1102,"msg":"Mandatory parameter was not sent."}`, adapter.ClassTemporary},
		{http.StatusBadRequest, `{"code":-2014,"msg":"API-key format invalid."}`, adapter.ClassAuthentication},
		{http.StatusBadRequest, `{"code":-2008,"msg":"Invalid Api-Key ID."}`, adapter.ClassAuthentication},
	} {
		err := classify(epPMAccount, response{status: tc.status, body: []byte(tc.body)})
		if got := classOfErr(t, err); got != tc.class {
			t.Errorf("HTTP %d %s: class %s, want %s", tc.status, tc.body, got, tc.class)
		}
	}
}

func TestErrorDetailKeepsWholeCharacters(t *testing.T) {
	t.Parallel()

	body := `{"code":-1102,"msg":"` + strings.Repeat("参数", 100) + `"}`
	_, detail := adapter.Classify(classify(epPMAccount, response{status: http.StatusBadRequest, body: []byte(body)}))
	if !utf8.ValidString(detail) || !strings.Contains(detail, "参数") {
		t.Fatalf("detail %q", detail)
	}
}

func TestOneFailingAccountLeavesSiblingsOK(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epFlexibleEarn, status(http.StatusBadRequest, `{"code":-6001,"msg":"Simple Earn is not available for this account."}`))
	batch := collect(t, a, adapter.StructureBinancePM, pmTypes...)
	earn := reportOf(t, batch, TypeEarn)
	if earn.Status != adapter.StatusFailed || !strings.Contains(earn.ErrorDetail, "-6001") {
		t.Fatalf("earn report %+v", earn)
	}
	for _, sibling := range []adapter.AccountType{TypePortfolioMargin, TypeSpot, TypeFunding} {
		if reportOf(t, batch, sibling).Status != adapter.StatusSucceeded {
			t.Fatalf("%s failed with earn", sibling)
		}
	}
}

func TestEveryAccountRetryableFailureFailsTheBatch(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	for _, ep := range []endpoint{epPMAccount, epUserAsset} {
		r.always(ep, status(http.StatusServiceUnavailable, ``))
	}
	_, err := a.Collect(context.Background(), testCreds, adapter.StructureBinancePM, []adapter.AccountType{TypePortfolioMargin, TypeSpot})
	if classOfErr(t, err) != adapter.ClassTemporary {
		t.Fatalf("error %v: the collection service retries only a batch error", err)
	}
}

func TestUnknownFuturesContractFailsTheAccount(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epPMCMPositionRisk, status(http.StatusOK, `[{"symbol":"NOPEUSD_PERP","positionAmt":"2","positionSide":"BOTH","entryPrice":"1","markPrice":"1","liquidationPrice":"0","unRealizedProfit":"0","leverage":"2"}]`))
	batch := collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin, TypeSpot)
	pm := reportOf(t, batch, TypePortfolioMargin)
	if pm.Status != adapter.StatusFailed || pm.ErrorClass != adapter.ClassNormalization || !strings.Contains(pm.ErrorDetail, "NOPEUSD_PERP") {
		t.Fatalf("pm report %+v", pm)
	}
	if reportOf(t, batch, TypeSpot).Status != adapter.StatusSucceeded {
		t.Fatal("spot must not fail with an unknown contract")
	}
}

func TestNonDecimalFieldIsNormalizationFailure(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "")
	r.always(epPMAccount, status(http.StatusOK, `{"actualEquity":"n/a","accountEquity":"1","accountInitialMargin":"0","accountMaintMargin":"0","totalAvailableBalance":"1","uniMMR":"0"}`))
	batch := collect(t, a, adapter.StructureBinancePM, TypePortfolioMargin, TypeSpot)
	if pm := reportOf(t, batch, TypePortfolioMargin); pm.Status != adapter.StatusFailed || pm.ErrorClass != adapter.ClassNormalization {
		t.Fatalf("pm report %+v", pm)
	}
}

func TestAmountWithoutACoinIsNormalizationFailure(t *testing.T) {
	t.Parallel()

	if _, err := mapWallet(epUserAsset, []walletAsset{{Asset: " ", Free: "1"}}); classOfErr(t, err) != adapter.ClassNormalization {
		t.Fatalf("error %v: an amount without a coin must not disappear", err)
	}
	if balances, err := mapWallet(epUserAsset, []walletAsset{{Asset: "", Free: "0"}}); err != nil || len(balances) != 0 {
		t.Fatalf("an empty row is skipped: %+v %v", balances, err)
	}
}

func TestZeroEquityLeavesMarginRatiosNull(t *testing.T) {
	t.Parallel()

	report, err := mapPMAccount(&pmAccount{ActualEquity: "0", AccountEquity: "0", AccountInitialMargin: "0", AccountMaintMargin: "0", TotalAvailable: "0", UniMMR: "0"})
	if err != nil {
		t.Fatal(err)
	}
	if report.ReportedInitialMarginRatio != nil || report.ReportedMaintenanceMarginRatio != nil || deref(report.Equity) != "0" {
		t.Fatalf("report %+v", report)
	}
}

func TestShortPositionAndZeroLiquidation(t *testing.T) {
	t.Parallel()

	in := adapter.FuturesContract{Symbol: "BTCUSDT", Kind: adapter.KindLinearPerpetual}
	row := &positionRisk{Symbol: "BTCUSDT", PositionAmt: "-0.5", PositionSide: "BOTH", EntryPrice: "100", MarkPrice: "90", LiquidationPrice: "0", UnRealizedProfit: "5", Leverage: "3"}
	p, err := mapPosition(marketUM, epPMUMPositionRisk, row, rat(t, row.PositionAmt), &in)
	if err != nil {
		t.Fatal(err)
	}
	if p.Side != adapter.SideShort || p.SourceQuantity != "0.5" || p.LiquidationPrice != nil || p.PositionKey != "um:BTCUSDT:BOTH" {
		t.Fatalf("position %+v", p)
	}
	hedged := &positionRisk{Symbol: "BTCUSDT", PositionAmt: "0.5", PositionSide: "SHORT", EntryPrice: "1", MarkPrice: "1", LiquidationPrice: "1", UnRealizedProfit: "0", Leverage: "1"}
	if p, _ := mapPosition(marketUM, epPMUMPositionRisk, hedged, rat(t, hedged.PositionAmt), &in); p.Side != adapter.SideShort {
		t.Fatalf("hedge-mode SHORT mapped to %s", p.Side)
	}
}

func decimalOrZero(value string) *big.Rat {
	if value == "" {
		return new(big.Rat)
	}
	return decimal.ParseOrZero(value)
}

// TestClassicFuturesOmitRequirementsWithAnIsolatedPosition locks the cross-only
// account totals: equity is retained, but the maintenance and initial
// requirements stay unknown because Binance excludes isolated positions.
func TestClassicFuturesOmitRequirementsWithAnIsolatedPosition(t *testing.T) {
	t.Parallel()

	account := futuresAccount{
		TotalInitialMargin: "12.15", TotalMaintMargin: "2.43",
		TotalMarginBalance: "101.5", AvailableBalance: "100",
	}
	report := adapter.AccountReport{}
	if err := mapOptionalFuturesFigures("test", &account, true, &report); err != nil {
		t.Fatal(err)
	}
	if deref(report.AdjustedEquity) != "101.5" || deref(report.AvailableEquity) != "100" ||
		report.InitialMarginRequirementUSD != nil || report.MaintenanceMarginRequirementUSD != nil {
		t.Fatalf("single-asset isolated report = %+v", report)
	}

	multi := adapter.AccountReport{}
	if err := mapMultiAssets(&account, true, &multi); err != nil {
		t.Fatal(err)
	}
	if deref(multi.AdjustedEquity) != "101.5" || deref(multi.AvailableEquity) != "100" ||
		multi.InitialMarginRequirementUSD != nil || multi.MaintenanceMarginRequirementUSD != nil {
		t.Fatalf("multi-asset isolated report = %+v", multi)
	}

	if !hasOpenIsolatedPosition([]positionRisk{{MarginType: "isolated", PositionAmt: "2"}}) {
		t.Fatal("open isolated position was missed")
	}
	if hasOpenIsolatedPosition([]positionRisk{{MarginType: "isolated", PositionAmt: "0"}, {MarginType: "cross", PositionAmt: "1"}}) {
		t.Fatal("flat isolated position marked the account")
	}
}
