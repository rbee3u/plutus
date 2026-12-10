package okx

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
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
	testKey        = "test-api-key"
	testSecret     = "test-api-secret"
	testPassphrase = "test-passphrase"
)

var testCreds = adapter.Credentials{APIKey: testKey, APISecret: testSecret, Passphrase: testPassphrase}

var allTypes = []adapter.AccountType{TypeTrading, TypeFunding, TypeEarn, TypeDualInvestment, TypeLoans}

// replay serves explicitly selected flat interface samples and verifies native authentication.
type replay struct {
	t          *testing.T
	files      map[string]fixture.File
	serverTime int64
	started    time.Time

	mu    sync.Mutex
	calls map[string]int
	queue map[string][]func(w http.ResponseWriter)
	fixed map[string]func(w http.ResponseWriter)
}

// signedPaths are the paths whose requests must carry valid OK-ACCESS-* headers.
var signedPaths = func() map[string]bool {
	out := map[string]bool{}
	for _, ep := range []endpoint{epConfig, epBalance, epPositions, epFunding, epSavings, epFixedEarn, epStaking, epDCD, epFlexibleLoan, epValuation} {
		out[ep.path] = true
	}
	return out
}()

func newReplay(t *testing.T, scenarios ...string) (*replay, *Adapter) {
	t.Helper()
	r := &replay{t: t, files: map[string]fixture.File{}, calls: map[string]int{}, queue: map[string][]func(http.ResponseWriter){}, fixed: map[string]func(http.ResponseWriter){}, started: time.Now()}
	scenario := ""
	if len(scenarios) > 1 {
		t.Fatal("select one explicit scenario")
	}
	if len(scenarios) == 1 {
		scenario = scenarios[0]
	}
	files, err := fixture.Load("testdata", sampleNames(scenario)...)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		r.files[key(f.Request.Endpoint(), "")] = f
	}
	for _, variant := range []string{"invalid_key", "bad_signature", "stale_timestamp", "wrong_passphrase"} {
		f, err := fixture.ReadSynthetic("testdata/api_v5_account_config." + variant + ".json")
		if err != nil {
			t.Fatal(err)
		}
		r.files[key(f.Request.Endpoint(), variant)] = f
	}
	times := rowsIn[struct {
		TS string `json:"ts"`
	}](t, r.file(epTime, ""))
	if len(times) != 1 {
		t.Fatalf("public/time fixture rows %d", len(times))
	}
	r.serverTime, err = strconv.ParseInt(times[0].TS, 10, 64)
	if err != nil {
		t.Fatal(err)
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
	a := New(&Options{Host: server.URL, HTTP: offline.Client(t, server)})
	a.pace = 0
	return r, a
}

// answerScenario selects a synthetic success or failure response by its request variant; success is
// the endpoint's default answer "", and an error answer keeps the name of its failure.
func key(endpoint, scenario string) string { return endpoint + "#" + scenario }

func (r *replay) file(ep endpoint, scenario string) fixture.File {
	r.t.Helper()
	f, ok := r.files[key(ep.String(), scenario)]
	if !ok {
		r.t.Fatalf("no fixture for %s scenario %q", ep, scenario)
	}
	return f
}

// then queues one-shot answers for an endpoint, served before the default fixture.
func (r *replay) then(ep endpoint, answers ...func(w http.ResponseWriter)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue[ep.String()] = append(r.queue[ep.String()], answers...)
}

// always replaces an endpoint's default answer.
func (r *replay) always(ep endpoint, answer func(w http.ResponseWriter)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fixed[ep.String()] = answer
}

func (r *replay) count(ep endpoint) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls[ep.String()]
}

func (r *replay) configAt(level string) func(w http.ResponseWriter) {
	r.t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal(r.file(epConfig, "").Body, &top); err != nil {
		r.t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(top["data"], &rows); err != nil {
		r.t.Fatal(err)
	}
	rows[0]["acctLv"] = level
	var err error
	if top["data"], err = json.Marshal(rows); err != nil {
		r.t.Fatal(err)
	}
	body, err := json.Marshal(top)
	if err != nil {
		r.t.Fatal(err)
	}
	return status(http.StatusOK, string(body))
}

func serve(f fixture.File) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) { write(w, f.Status, f.Body) }
}

func status(code int, body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) { write(w, code, []byte(body)) }
}

// ok answers a successful envelope with the given data rows.
func ok(data string) func(w http.ResponseWriter) {
	return status(http.StatusOK, `{"code":"0","msg":"","data":`+data+`}`)
}

func write(w http.ResponseWriter, code int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(body)
}

func (r *replay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	name := req.Method + " " + req.URL.RequestURI()
	r.mu.Lock()
	r.calls[name]++
	answer := r.fixed[name]
	if queue := r.queue[name]; len(queue) > 0 {
		answer, r.queue[name] = queue[0], queue[1:]
	}
	r.mu.Unlock()
	if signedPaths[req.URL.Path] {
		if msg := r.checkSigned(req); msg != "" {
			r.t.Errorf("%s: %s", name, msg)
			serve(r.files[key(epConfig.String(), "bad_signature")])(w)
			return
		}
	}
	if answer != nil {
		answer(w)
		return
	}
	f, ok := r.files[key(name, "")]
	if !ok {
		r.t.Errorf("unexpected request %s", name)
		write(w, http.StatusNotFound, []byte(`{"code":"50005","msg":"no fixture","data":[]}`))
		return
	}
	serve(f)(w)
}

func (r *replay) checkSigned(req *http.Request) string {
	if req.Header.Get("Ok-Access-Key") != testKey {
		return "missing or wrong OK-ACCESS-KEY header"
	}
	if req.Header.Get("Ok-Access-Passphrase") != testPassphrase {
		return "missing or wrong OK-ACCESS-PASSPHRASE header"
	}
	stamp := req.Header.Get("Ok-Access-Timestamp")
	at, err := time.Parse(timestampLayout, stamp)
	if err != nil {
		return "OK-ACCESS-TIMESTAMP is not ISO 8601 UTC with milliseconds: " + stamp
	}
	mac := hmac.New(sha256.New, []byte(testSecret))
	_, _ = mac.Write([]byte(stamp + req.Method + req.URL.RequestURI()))
	if req.Header.Get("Ok-Access-Sign") != base64.StdEncoding.EncodeToString(mac.Sum(nil)) {
		return "signature does not match"
	}
	expected := r.serverTime + time.Since(r.started).Milliseconds()
	if diff := at.UnixMilli() - expected; diff > 5000 || diff < -5000 {
		return fmt.Sprintf("timestamp is not aligned with the synthetic server time: off by %d ms", diff)
	}
	return ""
}

// rowsIn decodes the data rows of a fixture.
func rowsIn[T any](t *testing.T, f fixture.File) []T {
	t.Helper()
	var envelope struct {
		Data []T `json:"data"`
	}
	if err := json.Unmarshal(f.Body, &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data
}

func rat(t *testing.T, value string) *big.Rat {
	t.Helper()
	out, ok := decimal.Parse(value)
	if !ok {
		t.Fatalf("not a decimal: %q", value)
	}
	return out
}

// sameDecimal compares a mapped value with the reported one by value, not by spelling.
func sameDecimal(t *testing.T, got *string, want string) bool {
	t.Helper()
	return got != nil && rat(t, *got).Cmp(rat(t, want)) == 0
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

func classOfErr(t *testing.T, err error) string {
	t.Helper()
	var adapterErr *adapter.Error
	if !errors.As(err, &adapterErr) {
		t.Fatalf("error %v is not an adapter error", err)
	}
	return adapterErr.Class
}

var eighteenDigits = regexp.MustCompile(`\b[0-9]{18}\b`)

func TestFixturesHaveNoCredentialOrIdentityEcho(t *testing.T) {
	t.Parallel()

	var paths []string
	err := filepath.WalkDir("testdata", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".json") {
			paths = append(paths, path)
		}
		return err
	})
	if err != nil || len(paths) == 0 {
		t.Fatalf("no fixtures in testdata: %v", err)
	}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, forbidden := range []string{"apiKey", "secretKey", "OK-ACCESS-SIGN:", "OK-ACCESS-KEY:"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("%s contains %q", path, forbidden)
			}
		}
		if ipv4.MatchString(strings.ReplaceAll(text, RedactedIP, "")) {
			t.Errorf("%s contains an IPv4 address other than the redaction placeholder", path)
		}
		// OKX UIDs are 18 digits; position ids are 19 and times 13, so any 18-digit number
		// must be a placeholder.
		for _, number := range eighteenDigits.FindAllString(text, -1) {
			if number != RedactedUID && number != RedactedMainUID {
				t.Errorf("%s contains the 18-digit number %s, which may be an account UID", path, number)
			}
		}
	}
	configs := rowsIn[map[string]any](t, fixtureFile(t, epConfig, ""))
	if len(configs) != 1 {
		t.Fatalf("account/config rows %d", len(configs))
	}
	cfg := configs[0]
	if cfg["uid"] != RedactedUID || (cfg["mainUid"] != RedactedUID && cfg["mainUid"] != RedactedMainUID) || cfg["ip"] != RedactedIP || cfg["label"] != RedactedLabel {
		t.Fatalf("account/config is not redacted: uid %v, mainUid %v, ip %v, label %v", cfg["uid"], cfg["mainUid"], cfg["ip"], cfg["label"])
	}
}

func fixtureFile(t *testing.T, ep endpoint, variant string) fixture.File {
	t.Helper()
	r, _ := newReplay(t)
	return r.file(ep, variant)
}

func TestValidateReportsTheMarginMode(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	result, err := a.Validate(context.Background(), testCreds, adapter.StructureOKXUnified)
	if err != nil || result.ExternalRef != RedactedUID || result.MarginMode != adapter.MarginOKXPM {
		t.Fatalf("validate the synthetic portfolio margin account: %v %+v", err, result)
	}
	if r.count(epTime) != 1 || r.count(epConfig) != 1 {
		t.Fatalf("server time %d, config %d calls; want one clock sync and one config read", r.count(epTime), r.count(epConfig))
	}
	for level, mode := range marginModes {
		t.Run("acctLv "+level, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(epConfig, r.configAt(level))
			result, err := a.Validate(context.Background(), testCreds, adapter.StructureOKXUnified)
			if err != nil || result.ExternalRef != RedactedUID || result.MarginMode != mode {
				t.Fatalf("validate at acctLv %s: %v %+v, want %s", level, err, result, mode)
			}
		})
	}
}

func TestUnknownAccountLevelIsRefused(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		level, class, name string
	}{
		{"5", adapter.ClassUnsupported, "acctLv 5"},
		{"", adapter.ClassNormalization, "acctLv"},
	} {
		t.Run("acctLv "+tc.level, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(epConfig, r.configAt(tc.level))
			_, err := a.Validate(context.Background(), testCreds, adapter.StructureOKXUnified)
			if classOfErr(t, err) != tc.class || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("validate: %v, want %s naming %q", err, tc.class, tc.name)
			}
			_, err = a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
			if classOfErr(t, err) != tc.class || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("collect: %v, want %s naming %q", err, tc.class, tc.name)
			}
			for _, ep := range []endpoint{epTickers, epBalance, epFunding, epSavings, epFixedEarn} {
				if r.count(ep) != 0 {
					t.Errorf("%s called %d times after the margin mode was refused", ep, r.count(ep))
				}
			}
		})
	}
	if adapter.StopsScheduling(adapter.ClassUnsupported) || adapter.Retryable(adapter.ClassUnsupported) {
		t.Fatal("an unknown margin mode must neither invalidate the connection nor be retried")
	}
}

func TestOtherStructuresAreRefused(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	for _, structure := range []adapter.AccountStructure{adapter.StructureBinancePM, adapter.StructureBybitUTA2, ""} {
		if _, err := a.Validate(context.Background(), testCreds, structure); classOfErr(t, err) != adapter.ClassUnsupported {
			t.Fatalf("validate %q: %v", structure, err)
		}
		if _, err := a.Collect(context.Background(), testCreds, structure, allTypes); classOfErr(t, err) != adapter.ClassUnsupported {
			t.Fatalf("collect %q: %v", structure, err)
		}
	}
	if r.count(epConfig) != 0 {
		t.Fatalf("another structure reached OKX %d times", r.count(epConfig))
	}
}

func TestLevelChangedInsideOKXIsObserved(t *testing.T) {
	t.Parallel()

	// The margin mode is observed, never declared: a level switched inside OKX is reported with
	// the batch instead of failing it.
	r, a := newReplay(t)
	r.always(epConfig, r.configAt("3"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
	if err != nil || batch.MarginMode != adapter.MarginOKXMCM {
		t.Fatalf("collect after a switch to acctLv 3: %v, margin mode %q", err, batch.MarginMode)
	}
	for _, report := range batch.Reports {
		if report.Status != adapter.StatusSucceeded {
			t.Fatalf("%s failed: %+v", report.AccountType, report)
		}
	}
}

func TestUnknownAccountTypeFailsOnlyItsAccount(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t)
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeFunding, "margin"})
	if err != nil {
		t.Fatal(err)
	}
	unknown := reportOf(t, batch, "margin")
	if unknown.Status != adapter.StatusFailed || unknown.ErrorClass != adapter.ClassUnsupported || !strings.Contains(unknown.ErrorDetail, "margin") {
		t.Fatalf("unknown account type report %+v", unknown)
	}
	if reportOf(t, batch, TypeFunding).Status != adapter.StatusSucceeded {
		t.Fatal("funding must not fail with an unknown account type")
	}
}

func TestCollectMapsTradingAccount(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeTrading)
	if report.Status != adapter.StatusSucceeded || report.CollectedAt.IsZero() {
		t.Fatalf("report %+v", report)
	}
	accounts := rowsIn[tradingAccount](t, r.file(epBalance, ""))
	account := accounts[0]
	checks := map[string][2]string{
		"equity":                       {deref(report.Equity), decimal.Compact(account.TotalEq)},
		"adjustedEquity":               {deref(report.AdjustedEquity), decimal.Compact(account.AdjEq)},
		"availableEquity":              {deref(report.AvailableEquity), decimal.Compact(account.AvailEq)},
		"marginRatio":                  {deref(report.ReportedMarginRatio), decimal.Compact(account.MgnRatio)},
		"initialMarginRequirement":     {deref(report.InitialMarginRequirementUSD), decimal.Compact(account.IMR)},
		"maintenanceMarginRequirement": {deref(report.MaintenanceMarginRequirementUSD), decimal.Compact(account.MMR)},
	}
	for name, pair := range checks {
		if pair[0] != pair[1] {
			t.Errorf("%s = %s, want %s", name, pair[0], pair[1])
		}
	}

	// OKX's own per-coin USD equities add up to totalEq exactly, which is why `eq` is taken as
	// reported instead of being rebuilt from cash, PnL, and liabilities.
	var withUSD []struct {
		Ccy   string `json:"ccy"`
		EqUSD string `json:"eqUsd"`
	}
	var details struct {
		Details json.RawMessage `json:"details"`
	}
	raw := rowsIn[json.RawMessage](t, r.file(epBalance, ""))
	if err := json.Unmarshal(raw[0], &details); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(details.Details, &withUSD); err != nil {
		t.Fatal(err)
	}
	sumUSD := new(big.Rat)
	for _, d := range withUSD {
		sumUSD.Add(sumUSD, rat(t, d.EqUSD))
	}
	if sumUSD.Cmp(rat(t, account.TotalEq)) != 0 {
		t.Errorf("Σ eqUsd %s differs from totalEq %s", decimal.Format(sumUSD), account.TotalEq)
	}

	wantBalances := map[string]adapter.Balance{
		"USDT": {AssetSymbol: "USDT", Equity: "5000", AvailableToTrade: new("4000"), AvailableToWithdraw: new("4000"), Liability: new("0"), Interest: new("0"), UnrealizedPnl: new("0")},
		"BTC":  {AssetSymbol: "BTC", Equity: "0.1", AvailableToTrade: new("0.08"), AvailableToWithdraw: new("0.08"), Liability: new("0"), Interest: new("0"), UnrealizedPnl: new("0")},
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

	// Σ balance equity × spot price lands within 0.5% of totalEq, which ties
	// the per-coin mapping to OKX's own account equity (USDT and USDC count at
	// 1 per ADR 0003).
	prices := map[string]*big.Rat{"USDT": big.NewRat(1, 1), "USDC": big.NewRat(1, 1)}
	for _, p := range batch.Prices {
		prices[p.CanonicalAssetSymbol] = rat(t, p.Price)
	}
	sum := new(big.Rat)
	for _, b := range report.Balances {
		price, ok := prices[b.AssetSymbol]
		if !ok {
			t.Fatalf("no price for %s in %+v", b.AssetSymbol, batch.Prices)
		}
		sum.Add(sum, new(big.Rat).Mul(rat(t, b.Equity), price))
	}
	total := rat(t, account.TotalEq)
	gap, _ := new(big.Rat).Quo(new(big.Rat).Sub(sum, total), total).Float64()
	if gap > 0.005 || gap < -0.005 {
		t.Fatalf("Σ balance equity × price differs from totalEq by %.4f%%", gap*100)
	}
}

func TestEmptyFieldsStayUnknown(t *testing.T) {
	t.Parallel()

	// Futures mode (acctLv 2) leaves the account-level margin figures empty; an empty string is
	// unknown, never zero.
	r, a := newReplay(t)
	r.always(epBalance, ok(`[{"totalEq":"100","adjEq":"","availEq":"","imr":"","mmr":"","mgnRatio":"","details":[
		{"ccy":"BTC","eq":"0.5","availEq":"","availBal":"0.5","liab":"","interest":"","upl":""},
		{"ccy":"ETH","eq":"-1","availEq":"0","availBal":"0","liab":"-1.2","interest":"0.01","upl":"0.2"},
		{"ccy":"DUST","eq":"0","availEq":"0","availBal":"0","liab":"0","interest":"0","upl":"0"}]}]`))
	r.always(epPositions, ok(`[]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeTrading)
	if deref(report.Equity) != "100" || report.AdjustedEquity != nil || report.AvailableEquity != nil ||
		report.ReportedInitialMarginRatio != nil || report.ReportedMaintenanceMarginRatio != nil || report.ReportedMarginRatio != nil {
		t.Fatalf("empty account figures must stay nil: %+v", report)
	}
	if len(report.Balances) != 2 {
		t.Fatalf("balances %+v; the all-zero DUST row must be dropped", report.Balances)
	}
	btc, eth := report.Balances[0], report.Balances[1]
	if btc.AvailableToTrade != nil || btc.Liability != nil || btc.Interest != nil || btc.UnrealizedPnl != nil || deref(btc.AvailableToWithdraw) != "0.5" {
		t.Fatalf("BTC balance %+v", btc)
	}
	if eth.Equity != "-1" || deref(eth.Liability) != "1.2" || deref(eth.Interest) != "0.01" {
		t.Fatalf("ETH balance %+v: a liability is stored as a positive amount", eth)
	}
}

func TestZeroAdjustedEquityLeavesMarginRatiosNull(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epBalance, ok(`[{"totalEq":"0","adjEq":"0","availEq":"0","imr":"0","mmr":"0","mgnRatio":"","details":[]}]`))
	r.always(epPositions, ok(`[]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeTrading)
	if report.Status != adapter.StatusSucceeded || report.ReportedInitialMarginRatio != nil || report.ReportedMaintenanceMarginRatio != nil || deref(report.Equity) != "0" {
		t.Fatalf("report %+v", report)
	}
}

func TestCollectMapsPositionsAndFuturesContracts(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeTrading)
	rows := rowsIn[openPosition](t, r.file(epPositions, ""))
	if len(report.Positions) != len(rows) || len(rows) == 0 {
		t.Fatalf("%d positions for %d synthetic rows", len(report.Positions), len(rows))
	}
	for i := range rows {
		row := &rows[i]
		var p adapter.Position
		for _, candidate := range report.Positions {
			if candidate.FuturesContract.Symbol == row.InstID {
				p = candidate
			}
		}
		if p.PositionKey != row.InstID+":"+row.PosSide || p.SourceQuantityUnit != adapter.UnitContracts {
			t.Fatalf("position %+v for row %+v", p, *row)
		}
		if rat(t, p.SourceQuantity).Cmp(new(big.Rat).Abs(rat(t, row.Pos))) != 0 || p.Side != adapter.SideLong {
			t.Errorf("%s side %s quantity %s from pos %s", row.InstID, p.Side, p.SourceQuantity, row.Pos)
		}
		if !sameDecimal(t, p.EntryPrice, row.AvgPx) || !sameDecimal(t, p.MarkPrice, row.MarkPx) || !sameDecimal(t, p.UnrealizedPnl, row.Upl) {
			t.Errorf("%s prices %+v", row.InstID, p)
		}
		// Documented portfolio margin cross: lever "0", liqPx and margin empty.
		if p.Leverage != nil || p.LiquidationPrice != nil || p.Margin != nil {
			t.Errorf("%s leverage %s, liquidation %s, margin %s must be nil", row.InstID, deref(p.Leverage), deref(p.LiquidationPrice), deref(p.Margin))
		}
	}
	futuresContract := report.Positions[0].FuturesContract
	if futuresContract.Symbol != "BTC-USDT-SWAP" || futuresContract.Kind != adapter.KindLinearPerpetual || futuresContract.BaseAssetSymbol != "BTC" || futuresContract.QuoteAssetSymbol != "USDT" ||
		futuresContract.SettlementAssetSymbol != "USDT" || deref(futuresContract.ContractSize) != "0.01" || futuresContract.ExpiryAt != nil {
		t.Fatalf("DOGE-USDT-SWAP futures contract %+v", futuresContract)
	}
	if r.count(epSwaps) != 1 || r.count(epFutures) != 0 {
		t.Fatalf("instrument lists fetched: SWAP %d, FUTURES %d; want only the list a position needs", r.count(epSwaps), r.count(epFutures))
	}
}

func TestFuturesContractKinds(t *testing.T) {
	t.Parallel()

	listed := map[string]nativeInstrumentRow{}
	for _, ep := range []endpoint{epSwaps, epFutures} {
		for _, row := range rowsIn[nativeInstrumentRow](t, fixtureFile(t, ep, "")) {
			listed[row.InstID] = row
		}
	}
	for _, tc := range []struct {
		instID, kind, base, quote, settle, size string
		m                                       market
		expires                                 bool
	}{
		{"BTC-USDT-SWAP", adapter.KindLinearPerpetual, "BTC", "USDT", "USDT", "0.01", marketSwap, false},
		{"BTC-USD-SWAP", adapter.KindInversePerpetual, "BTC", "USD", "BTC", "100", marketSwap, false},
		{sampleFuture(t, "linear"), adapter.KindLinearDelivery, "BTC", "USDT", "USDT", "0.01", marketFutures, true},
		{sampleFuture(t, "inverse"), adapter.KindInverseDelivery, "BTC", "USD", "BTC", "100", marketFutures, true},
	} {
		row, ok := listed[tc.instID]
		if !ok {
			t.Fatalf("%s is not in the synthetic instruments", tc.instID)
		}
		got, ok := mapFuturesContract(tc.m, &row)
		if !ok || got.Kind != tc.kind || got.BaseAssetSymbol != tc.base || got.QuoteAssetSymbol != tc.quote || got.SettlementAssetSymbol != tc.settle || deref(got.ContractSize) != tc.size {
			t.Errorf("%s mapped to %+v (size %s)", tc.instID, got, deref(got.ContractSize))
		}
		if tc.expires != (got.ExpiryAt != nil) {
			t.Errorf("%s expiry %v", tc.instID, got.ExpiryAt)
		}
		if tc.expires && got.ExpiryAt.UnixMilli() != mustMillis(t, row.ExpTime) {
			t.Errorf("%s expiry %v, want expTime %s", tc.instID, got.ExpiryAt, row.ExpTime)
		}
	}

	// Rows Plutus cannot store are skipped, so a position in them fails through lookup.
	for _, tc := range []struct {
		name string
		m    market
		row  nativeInstrumentRow
	}{
		{"pre-open listing without an id", marketFutures, nativeInstrumentRow{CtType: "linear", Uly: "AR-USD", CtVal: "1", ExpTime: "1948176000000"}},
		{"no contract type", marketSwap, nativeInstrumentRow{InstID: "X-USDT-SWAP", Uly: "X-USDT", CtVal: "1"}},
		{"future without a delivery time", marketFutures, nativeInstrumentRow{InstID: "X-USD-261225", CtType: "inverse", Uly: "X-USD", CtVal: "10"}},
	} {
		if got, ok := mapFuturesContract(tc.m, &tc.row); ok {
			t.Errorf("%s mapped to %+v", tc.name, got)
		}
	}
	multiplied, ok := mapFuturesContract(marketSwap, &nativeInstrumentRow{InstID: "X-USDT-SWAP", CtType: "linear", Uly: "X-USDT", CtVal: "0.1", CtMult: "10"})
	if !ok || deref(multiplied.ContractSize) != "1" {
		t.Fatalf("contract size is ctVal × ctMult: %+v", multiplied)
	}
}

func sampleFuture(t *testing.T, ctType string) string {
	t.Helper()
	for _, row := range rowsIn[nativeInstrumentRow](t, fixtureFile(t, epFutures, "")) {
		if row.CtType == ctType && strings.HasPrefix(row.InstID, "BTC-") {
			return row.InstID
		}
	}
	t.Fatalf("the synthetic FUTURES sample has no %s BTC contract", ctType)
	return ""
}

func mustMillis(t *testing.T, value string) int64 {
	t.Helper()
	millis, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return millis
}

func TestPositionSidesAndSkippedRows(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	linear := sampleFuture(t, "linear")
	r.always(epPositions, ok(`[
		{"instType":"MARGIN","instId":"BTC-USDT","posSide":"net","pos":"0.5","mgnMode":"cross","posCcy":"BTC"},
		{"instType":"SWAP","instId":"BTC-USDT-SWAP","posSide":"net","pos":"0","mgnMode":"isolated"},
		{"instType":"SWAP","instId":"BTC-USD-SWAP","posSide":"net","pos":"-3","mgnMode":"cross","avgPx":"60000","markPx":"61000","liqPx":"","upl":"-0.00008","lever":"0","margin":""},
		{"instType":"FUTURES","instId":"`+linear+`","posSide":"short","pos":"2","mgnMode":"isolated","avgPx":"62000","markPx":"61000","liqPx":"65000","upl":"20","lever":"5","margin":"12.5"}]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	positions := reportOf(t, batch, TypeTrading).Positions
	if len(positions) != 2 {
		t.Fatalf("positions %+v; the MARGIN row and the zero-size row must be skipped", positions)
	}
	inverse, future := positions[0], positions[1]
	if inverse.Side != adapter.SideShort || inverse.SourceQuantity != "3" || inverse.FuturesContract.Kind != adapter.KindInversePerpetual || inverse.PositionKey != "BTC-USD-SWAP:net" {
		t.Fatalf("net short position %+v", inverse)
	}
	if future.Side != adapter.SideShort || future.SourceQuantity != "2" || deref(future.LiquidationPrice) != "65000" || deref(future.Leverage) != "5" ||
		deref(future.Margin) != "12.5" || future.FuturesContract.Kind != adapter.KindLinearDelivery || future.PositionKey != linear+":short" {
		t.Fatalf("long/short-mode short position %+v", future)
	}
}

func TestUnstorablePositionFailsTheAccount(t *testing.T) {
	t.Parallel()

	for _, instType := range []string{"OPTION", "EVENTS"} {
		t.Run(instType, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(epPositions, ok(`[{"instType":"`+instType+`","instId":"BTC-USD-261225-100000-C","posSide":"net","pos":"1"}]`))
			batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading, TypeFunding})
			if err != nil {
				t.Fatal(err)
			}
			trading := reportOf(t, batch, TypeTrading)
			if trading.Status != adapter.StatusFailed || trading.ErrorClass != adapter.ClassNormalization ||
				!strings.Contains(trading.ErrorDetail, "BTC-USD-261225-100000-C") || !strings.Contains(trading.ErrorDetail, instType) {
				t.Fatalf("trading report %+v", trading)
			}
			if reportOf(t, batch, TypeFunding).Status != adapter.StatusSucceeded {
				t.Fatal("funding must not fail with the trading account")
			}
		})
	}
}

func TestCollectMapsFundingAndEarn(t *testing.T) {
	t.Parallel()

	_, a := newReplay(t)
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeFunding, TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	funding := reportOf(t, batch, TypeFunding)
	if funding.Status != adapter.StatusSucceeded || len(funding.Balances) != 1 || funding.Equity != nil {
		t.Fatalf("funding report %+v", funding)
	}
	b := funding.Balances[0]
	if b.AssetSymbol != "USDT" || b.Equity != "100" || b.AvailableToWithdraw == nil || *b.AvailableToWithdraw != "90" || b.AvailableToTrade != nil {
		t.Fatalf("funding balance %+v", b)
	}
	// A successful earn report has also passed the earn check against the synthetic valuation.
	earn := reportOf(t, batch, TypeEarn)
	want := map[string]string{"USDT": "20", "ETH": "0.1"}
	if earn.Status != adapter.StatusSucceeded || len(earn.Balances) != len(want) || earn.Equity != nil {
		t.Fatalf("earn report %+v, want %v", earn, want)
	}
	for _, b := range earn.Balances {
		amount, ok := want[b.AssetSymbol]
		if !ok || b.Equity != amount || b.AvailableToTrade != nil || b.AvailableToWithdraw != nil || b.Liability != nil {
			t.Errorf("earn balance %+v, want %v", b, amount)
		}
		delete(want, b.AssetSymbol)
	}
}

// A nonzero synthetic valuation must expose omitted earn funds.
func TestSyntheticValuationCatchesUnreadEarn(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	synthetic := rat(t, rowsIn[struct {
		Details struct {
			Earn string `json:"earn"`
		} `json:"details"`
	}](t, r.file(epValuation, ""))[0].Details.Earn)
	if synthetic.Cmp(big.NewRat(1, 1)) <= 0 {
		t.Fatal("the synthetic scenario must contain earn value to detect omitted funds")
	}
	r.always(epSavings, ok(`[]`))
	r.always(epStaking, ok(`[]`))
	r.always(epDCD, ok(`[]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeEarn)
	if earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassUnsupported || !strings.Contains(earn.ErrorDetail, synthetic.FloatString(2)+" USD") {
		t.Fatalf("earn report %+v; want unsupported naming the synthetic %s USD", earn, synthetic.FloatString(2))
	}
}

func TestEarnMergesSavingsAndOnChainOrders(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[{"ccy":"USDT","amt":"100","loanAmt":"99","pendingAmt":"1"},{"ccy":"ETH","amt":"0"}]`))
	r.always(epStaking, ok(`[
		{"ordId":"1","ccy":"USDT","state":"1","investData":[{"ccy":"USDT","amt":"10.5"}]},
		{"ordId":"2","ccy":"SOL","state":"2","investData":[{"ccy":"SOL","amt":"2.5"}]}]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	balances := reportOf(t, batch, TypeEarn).Balances
	if len(balances) != 2 || balances[0].AssetSymbol != "SOL" || balances[0].Equity != "2.5" || balances[1].AssetSymbol != "USDT" || balances[1].Equity != "110.5" {
		t.Fatalf("earn balances %+v; want SOL 2.5 and USDT 100 + 10.5, and no zero ETH", balances)
	}
}

// A fixed order's principal is held outside funding and trading, so it must be
// itemized instead of tripping the earn check against OKX's own valuation.
func TestEarnReadsSimpleEarnFixedOrders(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[]`))
	r.always(epStaking, ok(`[]`))
	r.always(epDCD, ok(`[]`))
	r.always(epFixedEarn, ok(`[
		{"reqId":"fixed-1","ccy":"USDT","amt":"47.12","rate":"0.045","term":"14D","state":"earning","accruedInterest":"0.08","cTime":"1776068177000"},
		{"reqId":"fixed-2","ccy":"USDT","amt":"1","rate":"0.03","term":"30D","state":"pending"},
		{"reqId":"fixed-3","ccy":"ETH","amt":"0.01","state":"settled"},
		{"reqId":"fixed-4","ccy":"USDC","amt":"7","state":"cancelled"}]`))
	r.always(epValuation, valuation("48.12"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeEarn)
	if report.Status != adapter.StatusSucceeded || len(report.Balances) != 1 || report.Balances[0].AssetSymbol != "USDT" || report.Balances[0].Equity != "48.12" {
		t.Fatalf("fixed earn balances %+v", report)
	}
	if len(report.EarnPositions) != 2 {
		t.Fatalf("fixed earn positions %+v; settled and cancelled orders must not count", report.EarnPositions)
	}
	earning, pending := report.EarnPositions[0], report.EarnPositions[1]
	if earning.PositionKey != "fixed:fixed-1" || earning.Type != "fixed" || earning.Granularity != "position" ||
		earning.AmountBasis != "principal" || deref(earning.Status) != "Earning" || earning.SubscribedAt == nil ||
		len(earning.Rates) != 1 || earning.Rates[0].Value != "0.045" || earning.Rates[0].Qualifier != "reported" ||
		len(earning.Rewards) != 1 || earning.Rewards[0].Kind != "pending" || earning.Rewards[0].Amount != "0.08" {
		t.Fatalf("earning fixed order %+v", earning)
	}
	if pending.PositionKey != "fixed:fixed-2" || deref(pending.Status) != "Pending" || pending.SubscribedAt != nil || len(pending.Rates) != 1 {
		t.Fatalf("pending fixed order %+v", pending)
	}
}

func TestEarnSumsFixedAndFlexiblePrincipal(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[{"ccy":"USDT","amt":"10"}]`))
	r.always(epStaking, ok(`[]`))
	r.always(epDCD, ok(`[]`))
	r.always(epFixedEarn, ok(`[{"reqId":"fixed-1","ccy":"USDT","amt":"47.12","state":"earning"}]`))
	r.always(epValuation, valuation("57.12"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	report := reportOf(t, batch, TypeEarn)
	if report.Status != adapter.StatusSucceeded || len(report.Balances) != 1 || report.Balances[0].Equity != "57.12" || len(report.EarnPositions) != 2 {
		t.Fatalf("fixed and flexible principal did not combine: %+v", report)
	}
}

func TestEarnFixedOrderFailuresNameTheProblem(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		rows  string
		class string
		want  string
	}{
		"unknown state":  {`[{"reqId":"fixed-1","ccy":"USDT","amt":"1","state":"settling"}]`, adapter.ClassNormalization, "settling"},
		"missing order":  {`[{"ccy":"USDT","amt":"1","state":"earning"}]`, adapter.ClassNormalization, "order id"},
		"missing amount": {`[{"reqId":"fixed-1","ccy":"USDT","state":"earning"}]`, adapter.ClassNormalization, "USDT"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(epSavings, ok(`[]`))
			r.always(epStaking, ok(`[]`))
			r.always(epDCD, ok(`[]`))
			r.always(epFixedEarn, ok(tc.rows))
			batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
			if err != nil {
				t.Fatal(err)
			}
			earn := reportOf(t, batch, TypeEarn)
			if earn.Status != adapter.StatusFailed || earn.ErrorClass != tc.class || !strings.Contains(earn.ErrorDetail, tc.want) {
				t.Fatalf("earn report %+v, want %s naming %q", earn, tc.class, tc.want)
			}
		})
	}
}

func TestCollectPrices(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
	if err != nil {
		t.Fatal(err)
	}
	last := map[string]string{}
	for _, row := range rowsIn[struct {
		InstID string `json:"instId"`
		Last   string `json:"last"`
	}](t, r.file(epTickers, "")) {
		last[row.InstID] = row.Last
	}
	held := map[string]bool{}
	for _, report := range batch.Reports {
		for _, b := range report.Balances {
			if !adapter.USDEquivalent(b.AssetSymbol) {
				held[b.AssetSymbol] = true
			}
		}
	}
	if len(batch.Prices) != len(held) || len(held) == 0 {
		t.Fatalf("prices %+v for held coins %v", batch.Prices, held)
	}
	for _, p := range batch.Prices {
		if !held[p.CanonicalAssetSymbol] || p.QuoteCanonicalAssetSymbol != "USDT" || p.Price != last[p.CanonicalAssetSymbol+"-USDT"] || p.RetrievedAt.IsZero() || p.RetrievedAt.After(batch.CollectedAt) {
			t.Errorf("price %+v", p)
		}
		for _, report := range batch.Reports {
			if p.RetrievedAt.After(report.CollectedAt) {
				t.Errorf("price %s observed after the %s report", p.CanonicalAssetSymbol, report.AccountType)
			}
		}
	}
}

func TestPricesFallBackToUSDC(t *testing.T) {
	t.Parallel()

	reports := []adapter.AccountReport{{Balances: []adapter.Balance{{AssetSymbol: "AAA"}, {AssetSymbol: "BBB"}, {AssetSymbol: "CCC"}, {AssetSymbol: "USDT"}, {AssetSymbol: "USDC"}}}}
	tickers := map[string]string{"AAA-USDT": "2", "AAA-USDC": "2.1", "BBB-USDC": "3", "CCC-BTC": "4", "USDC-USDT": "0.9998"}
	prices := adapter.QuotePrices(reports, quotes, spotLookup(tickers), time.Unix(1, 0))
	if len(prices) != 2 || prices[0].CanonicalAssetSymbol != "AAA" || prices[0].QuoteCanonicalAssetSymbol != "USDT" || prices[1].CanonicalAssetSymbol != "BBB" || prices[1].QuoteCanonicalAssetSymbol != "USDC" {
		t.Fatalf("prices %+v", prices)
	}
}

func TestTickerFailureKeepsReports(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epTickers, status(http.StatusServiceUnavailable, ``))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Prices) != 0 {
		t.Fatalf("prices %+v after a ticker failure", batch.Prices)
	}
	for _, report := range batch.Reports {
		if report.Status != adapter.StatusSucceeded {
			t.Fatalf("%s failed with the ticker: %+v", report.AccountType, report)
		}
	}
}

func TestErrorCodeInsideHTTP200IsAFailure(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, status(http.StatusOK, `{"code":"50011","msg":"Rate limit reached.","data":[]}`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
	if err != nil {
		t.Fatal(err)
	}
	if earn := reportOf(t, batch, TypeEarn); earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassRateLimited || !strings.Contains(earn.ErrorDetail, "50011") {
		t.Fatalf("earn report %+v", earn)
	}

	r, a = newReplay(t)
	r.always(epFunding, status(http.StatusOK, `{"code":"50120","msg":"This API key doesn't have permission to use this function","data":[]}`))
	_, err = a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
	if classOfErr(t, err) != adapter.ClassAuthorization || !adapter.StopsScheduling(adapter.ClassAuthorization) {
		t.Fatalf("permission error %v must fail the batch and stop scheduling", err)
	}
}

func TestAuthenticationFailsTheBatch(t *testing.T) {
	t.Parallel()

	for _, scenario := range []string{"invalid_key", "bad_signature", "wrong_passphrase"} {
		for _, ep := range []endpoint{epConfig, epFunding} {
			t.Run(scenario+" on "+ep.path, func(t *testing.T) {
				t.Parallel()
				r, a := newReplay(t)
				r.always(ep, serve(r.file(epConfig, scenario)))
				_, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
				if classOfErr(t, err) != adapter.ClassAuthentication || !adapter.StopsScheduling(adapter.ClassAuthentication) {
					t.Fatalf("error %v", err)
				}
			})
		}
	}
}

func TestErrorDetailNamesOKXCodeOnly(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epConfig, serve(r.file(epConfig, "invalid_key")))
	_, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
	_, detail := adapter.Classify(err)
	if !strings.Contains(detail, "GET /api/v5/account/config") || !strings.Contains(detail, "50111") {
		t.Fatalf("detail %q", detail)
	}
	if strings.Contains(detail, testKey) || strings.Contains(detail, testPassphrase) || strings.Contains(detail, "{") {
		t.Fatalf("detail %q echoes a credential or a body", detail)
	}
}

func TestStaleTimestampResyncsAndRetries(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.then(epBalance, serve(r.file(epConfig, "stale_timestamp")))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil {
		t.Fatal(err)
	}
	if reportOf(t, batch, TypeTrading).Status != adapter.StatusSucceeded {
		t.Fatal("the retried call must succeed")
	}
	if r.count(epTime) != 2 || r.count(epBalance) != 2 {
		t.Fatalf("server time %d, balance %d calls; want one resync and one retry", r.count(epTime), r.count(epBalance))
	}
}

func TestErrorClasses(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		status int
		body   string
		class  string
	}{
		{http.StatusUnauthorized, `{"code":"50111","msg":"Invalid OK-ACCESS-KEY."}`, adapter.ClassAuthentication},
		{http.StatusUnauthorized, `{"code":"50110","msg":"Your IP 203.0.113.1 is not included in your API key's IP whitelist."}`, adapter.ClassAuthentication},
		{http.StatusUnauthorized, `{"code":"50101","msg":"APIKey does not match current environment."}`, adapter.ClassAuthentication},
		{http.StatusForbidden, `{"code":"50035","msg":"This endpoint requires that APIKey must be bound to IP"}`, adapter.ClassAuthentication},
		{http.StatusOK, `{"code":"50030","msg":"You don't have permission to use this API endpoint"}`, adapter.ClassAuthorization},
		{http.StatusOK, `{"code":"59500","msg":"Only the API key of the main account has permission."}`, adapter.ClassAuthorization},
		{http.StatusTooManyRequests, `{"code":"50011","msg":"Too Many Requests"}`, adapter.ClassRateLimited},
		{http.StatusTooManyRequests, `{"code":"50013","msg":"Systems are busy. Please try again later."}`, adapter.ClassRateLimited},
		{http.StatusOK, `{"code":"50040","msg":"Too frequent operations, please try again later"}`, adapter.ClassRateLimited},
		{http.StatusTooManyRequests, ``, adapter.ClassRateLimited},
		{http.StatusServiceUnavailable, `{"code":"50001","msg":"Service temporarily unavailable. Please try again later."}`, adapter.ClassTemporary},
		{http.StatusBadRequest, `{"code":"50004","msg":"API endpoint request timeout."}`, adapter.ClassTemporary},
		{http.StatusOK, `{"code":"51767","msg":"System maintenance, please retry"}`, adapter.ClassTemporary},
		{http.StatusOK, `{"code":"51008_1000","msg":"Order failed."}`, adapter.ClassTemporary},
		{http.StatusInternalServerError, ``, adapter.ClassTemporary},
		{http.StatusForbidden, `<html>Forbidden</html>`, adapter.ClassTemporary},
		{http.StatusUnauthorized, ``, adapter.ClassAuthentication},
		// The dual investment endpoints send the code as a number.
		{http.StatusOK, `{"code":50011,"msg":"Too Many Requests","data":[]}`, adapter.ClassRateLimited},
		{http.StatusOK, `{"code":50120,"msg":"no permission","data":[]}`, adapter.ClassAuthorization},
	} {
		err := decode(epBalance, response{status: tc.status, body: []byte(tc.body)}, &json.RawMessage{})
		if got := classOfErr(t, err); got != tc.class {
			t.Errorf("HTTP %d %s: class %s, want %s", tc.status, tc.body, got, tc.class)
		}
	}
}

func TestErrorDetailKeepsWholeCharacters(t *testing.T) {
	t.Parallel()

	body := `{"code":"50001","msg":"` + strings.Repeat("系统", 100) + `"}`
	_, detail := adapter.Classify(decode(epBalance, response{status: http.StatusOK, body: []byte(body)}, &json.RawMessage{}))
	if !utf8.ValidString(detail) || !strings.Contains(detail, "系统") {
		t.Fatalf("detail %q", detail)
	}
}

func TestNumericAnswerCodeIsDecoded(t *testing.T) {
	t.Parallel()

	var rows []dcdOrder
	if err := decode(epDCD, response{status: http.StatusOK, body: []byte(`{"code":0,"msg":"","data":[]}`)}, &rows); err != nil || len(rows) != 0 {
		t.Fatalf("a numeric success code: %v %v", err, rows)
	}
	err := decode(epDCD, response{status: http.StatusOK, body: []byte(`{"code":{},"msg":"","data":[]}`)}, &rows)
	if classOfErr(t, err) != adapter.ClassNormalization {
		t.Fatalf("a code that is neither a string nor a number: %v", err)
	}
}

func TestOneFailingAccountLeavesSiblingsOK(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, status(http.StatusInternalServerError, `{"code":"50026","msg":"System error. Try again later","data":[]}`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, allTypes)
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeEarn)
	if earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassTemporary || !strings.Contains(earn.ErrorDetail, "50026") {
		t.Fatalf("earn report %+v", earn)
	}
	for _, sibling := range []adapter.AccountType{TypeTrading, TypeFunding} {
		if reportOf(t, batch, sibling).Status != adapter.StatusSucceeded {
			t.Fatalf("%s failed with earn", sibling)
		}
	}
}

func TestEveryAccountRetryableFailureFailsTheBatch(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	for _, ep := range []endpoint{epBalance, epFunding} {
		r.always(ep, status(http.StatusServiceUnavailable, ``))
	}
	_, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading, TypeFunding})
	if classOfErr(t, err) != adapter.ClassTemporary {
		t.Fatalf("error %v: the collection service retries only a batch error", err)
	}
}

func TestUnknownFuturesContractFailsTheAccount(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epPositions, ok(`[{"instType":"SWAP","instId":"NOPE-USDT-SWAP","posSide":"net","pos":"2","avgPx":"1","markPx":"1"}]`))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading, TypeFunding})
	if err != nil {
		t.Fatal(err)
	}
	trading := reportOf(t, batch, TypeTrading)
	if trading.Status != adapter.StatusFailed || trading.ErrorClass != adapter.ClassNormalization || !strings.Contains(trading.ErrorDetail, "NOPE-USDT-SWAP") {
		t.Fatalf("trading report %+v", trading)
	}
	if reportOf(t, batch, TypeFunding).Status != adapter.StatusSucceeded {
		t.Fatal("funding must not fail with an unknown contract")
	}
}

func TestNonDecimalFieldIsNormalizationFailure(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]string{
		"account total": `[{"totalEq":"n/a","adjEq":"1","availEq":"1","imr":"0","mmr":"0","mgnRatio":"","details":[]}]`,
		"missing total": `[{"totalEq":"","adjEq":"1","availEq":"1","imr":"0","mmr":"0","mgnRatio":"","details":[]}]`,
		"coin equity":   `[{"totalEq":"1","adjEq":"1","availEq":"1","imr":"0","mmr":"0","mgnRatio":"","details":[{"ccy":"BTC","eq":"1e-3"}]}]`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(epBalance, ok(answer))
			batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading, TypeFunding})
			if err != nil {
				t.Fatal(err)
			}
			if trading := reportOf(t, batch, TypeTrading); trading.Status != adapter.StatusFailed || trading.ErrorClass != adapter.ClassNormalization {
				t.Fatalf("trading report %+v", trading)
			}
		})
	}
}

func TestEmptyAmountFailsItsAccount(t *testing.T) {
	t.Parallel()

	// An empty amount is unknown. Read as zero it would drop the coin under the complete set rule,
	// so it fails its account, naming the coin, and leaves the siblings alone.
	for name, tc := range map[string]struct {
		ep      endpoint
		answer  string
		account adapter.AccountType
		coin    string
	}{
		"trading eq":        {epBalance, `[{"totalEq":"1","adjEq":"1","availEq":"1","imr":"0","mmr":"0","mgnRatio":"","details":[{"ccy":"BTC","eq":"","availBal":"0.5"}]}]`, TypeTrading, "BTC"},
		"funding bal":       {epFunding, `[{"ccy":"ENS","bal":"","availBal":"0.5"}]`, TypeFunding, "ENS"},
		"savings amt":       {epSavings, `[{"ccy":"USDC","amt":""}]`, TypeEarn, "USDC"},
		"on-chain earn amt": {epStaking, `[{"ordId":"1","ccy":"SOL","investData":[{"ccy":"SOL","amt":""}]}]`, TypeEarn, "SOL"},
		"dual investment":   {epDCD, `[{"ordId":"1","state":"live","notionalSz":"","notionalCcy":"ETH"}]`, TypeEarn, "ETH"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(tc.ep, ok(tc.answer))
			batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading, TypeFunding, TypeEarn})
			if err != nil {
				t.Fatal(err)
			}
			for _, report := range batch.Reports {
				if report.AccountType != tc.account {
					if report.Status != adapter.StatusSucceeded {
						t.Errorf("%s report %+v must not fail", report.AccountType, report)
					}
					continue
				}
				if report.Status != adapter.StatusFailed || report.ErrorClass != adapter.ClassNormalization || !strings.Contains(report.ErrorDetail, tc.coin) {
					t.Errorf("%s report %+v, want a normalization failure naming %s", report.AccountType, report, tc.coin)
				}
			}
		})
	}
}

func TestSpotModeMapsBorrowingFigures(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "okx_spot")
	result, err := a.Validate(context.Background(), testCreds, adapter.StructureOKXUnified)
	if err != nil || result.MarginMode != adapter.MarginOKXSpot {
		t.Fatalf("validate: %v %+v", err, result)
	}
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil || batch.MarginMode != adapter.MarginOKXSpot {
		t.Fatalf("collect: %v, margin mode %q", err, batch.MarginMode)
	}
	report := reportOf(t, batch, TypeTrading)
	account := rowsIn[tradingAccount](t, r.file(epBalance, ""))[0]
	// Spot mode reports the adjusted equity, the margin requirements of its borrowings, and the
	// margin ratio, but no account-level available equity.
	if !sameDecimal(t, report.Equity, account.TotalEq) || !sameDecimal(t, report.AdjustedEquity, account.AdjEq) ||
		!sameDecimal(t, report.ReportedMarginRatio, account.MgnRatio) || report.AvailableEquity != nil {
		t.Fatalf("account figures %+v", report)
	}
	if report.ReportedInitialMarginRatio != nil || report.ReportedMaintenanceMarginRatio != nil ||
		!sameDecimal(t, report.InitialMarginRequirementUSD, account.IMR) || !sameDecimal(t, report.MaintenanceMarginRequirementUSD, account.MMR) {
		t.Fatalf("source requirements and ratios: %+v", report)
	}
	if len(report.Balances) != len(account.Details) || len(report.Positions) != 0 {
		t.Fatalf("balances %+v, positions %+v", report.Balances, report.Positions)
	}
	for _, b := range report.Balances {
		if b.AvailableToTrade != nil || b.UnrealizedPnl != nil || b.AvailableToWithdraw == nil {
			t.Errorf("%s: Spot mode reports no per-coin available equity or PnL: %+v", b.AssetSymbol, b)
		}
		if b.AssetSymbol == "USDT" && (deref(b.Liability) != "100.0125" || deref(b.Interest) != "0.0125") {
			t.Errorf("the USDT borrowing is %s with interest %s", deref(b.Liability), deref(b.Interest))
		}
	}
}

func TestFuturesModeLeavesAccountMarginFiguresUnknown(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "okx_futures")
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeTrading})
	if err != nil || batch.MarginMode != adapter.MarginOKXFutures {
		t.Fatalf("collect: %v, margin mode %q", err, batch.MarginMode)
	}
	report := reportOf(t, batch, TypeTrading)
	account := rowsIn[tradingAccount](t, r.file(epBalance, ""))[0]
	// Futures mode reports only totalEq at account level; margin is assessed per coin.
	if !sameDecimal(t, report.Equity, account.TotalEq) || report.AdjustedEquity != nil || report.AvailableEquity != nil ||
		report.ReportedInitialMarginRatio != nil || report.ReportedMaintenanceMarginRatio != nil || report.ReportedMarginRatio != nil {
		t.Fatalf("account figures %+v", report)
	}
	if len(report.Balances) != len(account.Details) {
		t.Fatalf("balances %+v", report.Balances)
	}
	for _, b := range report.Balances {
		// Borrowings live on the skipped MARGIN position rows: no liability or interest per coin.
		if b.AvailableToTrade == nil || b.UnrealizedPnl == nil || b.Liability != nil || b.Interest != nil {
			t.Errorf("%s: %+v", b.AssetSymbol, b)
		}
	}
	if len(report.Positions) != 1 {
		t.Fatalf("positions %+v; the MARGIN row must be skipped", report.Positions)
	}
	swap := report.Positions[0]
	if swap.FuturesContract.Symbol != "BTC-USDT-SWAP" || swap.PositionKey != "BTC-USDT-SWAP:long" || swap.Side != adapter.SideLong ||
		swap.SourceQuantity != "2" || deref(swap.Leverage) != "10" || deref(swap.LiquidationPrice) != "31012.5" ||
		deref(swap.Margin) != "125.7838" || swap.MarginAssetSymbol != "USDT" || swap.MarginBasis != "initial" {
		t.Fatalf("cross swap position %+v", swap)
	}
}

// earnWithout empties Simple Earn and on-chain earn so a test sees only dual investment, and
// answers an empty earn valuation, which the earn check passes whatever the orders hold.
func (r *replay) earnWithout() {
	r.always(epSavings, ok(`[]`))
	r.always(epStaking, ok(`[]`))
	r.always(epValuation, valuation("0"))
}

// dcdOrders is a page of dual investment orders, one per id, all in state with 1 of ccy.
func dcdOrders(state, ccy string, ids ...int) string {
	rows := make([]string, 0, len(ids))
	for _, id := range ids {
		rows = append(rows, fmt.Sprintf(`{"ordId":"%d","state":%q,"notionalSz":"1","notionalCcy":%q}`, id, state, ccy))
	}
	return "[" + strings.Join(rows, ",") + "]"
}

// descending lists count ids from newest down.
func descending(newest, count int) []int {
	out := make([]int, count)
	for i := range out {
		out[i] = newest - i
	}
	return out
}

func TestDualInvestmentCountsInvestedPrincipal(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t, "dual_investment")
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeDualInvestment})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeDualInvestment)
	if earn.Status != adapter.StatusSucceeded {
		t.Fatalf("earn report %+v", earn)
	}
	want := map[string]*big.Rat{}
	add := func(ccy, amount string) { want[ccy] = decimal.Add(want[ccy], rat(t, amount)) }
	settled := 0
	for _, order := range rowsIn[dcdOrder](t, r.file(epDCD, "")) {
		if dcdInvested[order.State] {
			add(order.NotionalCcy, order.NotionalSz)
		} else {
			settled++
		}
	}
	if settled == 0 {
		t.Fatal("the scenario must include an order that has paid its principal back")
	}
	got := map[string]string{}
	for _, b := range earn.Balances {
		got[b.AssetSymbol] = b.Equity
	}
	for ccy, amount := range want {
		if amount.Sign() != 0 && (got[ccy] == "" || rat(t, got[ccy]).Cmp(amount) != 0) {
			t.Errorf("%s: earn %s, want %s", ccy, got[ccy], decimal.Format(amount))
		}
	}
	if len(got) != len(want) {
		t.Errorf("earn balances %v, want %v", got, want)
	}
}

func TestDualInvestmentStates(t *testing.T) {
	t.Parallel()

	var rows []string
	for state := range dcdInvested {
		for _, form := range []string{state, strings.ToUpper(state), strings.ToUpper(state[:1]) + state[1:]} {
			rows = append(rows, fmt.Sprintf(`{"ordId":"%d","state":%q,"notionalSz":"1","notionalCcy":%q}`,
				1000-len(rows), form, strings.ToUpper(strings.ReplaceAll(state, "_", ""))))
		}
	}
	r, a := newReplay(t)
	r.earnWithout()
	r.always(epDCD, ok("["+strings.Join(rows, ",")+"]"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeDualInvestment})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeDualInvestment)
	if earn.Status != adapter.StatusSucceeded {
		t.Fatalf("earn report %+v", earn)
	}
	got := map[string]string{}
	for _, b := range earn.Balances {
		got[b.AssetSymbol] = b.Equity
	}
	for state, invested := range dcdInvested {
		coin := strings.ToUpper(strings.ReplaceAll(state, "_", ""))
		if invested && got[coin] != "3" || !invested && got[coin] != "" {
			t.Errorf("state %s counted %q %s, invested %v", state, got[coin], coin, invested)
		}
	}

	r, a = newReplay(t)
	r.always(epDCD, ok(dcdOrders("ExPiReD", "BTC", 7)))
	batch, err = a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeFunding, TypeDualInvestment})
	if err != nil {
		t.Fatal(err)
	}
	if earn := reportOf(t, batch, TypeDualInvestment); earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassNormalization || !strings.Contains(earn.ErrorDetail, `"ExPiReD"`) {
		t.Fatalf("an undocumented state must fail earn by name: %+v", earn)
	}
	if reportOf(t, batch, TypeFunding).Status != adapter.StatusSucceeded {
		t.Fatal("funding must not fail with earn")
	}
}

func TestDualInvestmentReadsEveryPage(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.earnWithout()
	r.always(epDCD, ok(dcdOrders("live", "USDT", descending(1000, dcdPageSize)...)))
	r.always(dcdPage("901"), ok(dcdOrders("live", "USDT", descending(900, 3)...)))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeDualInvestment})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeDualInvestment)
	if earn.Status != adapter.StatusSucceeded || len(earn.Balances) != 1 || earn.Balances[0].Equity != "103" {
		t.Fatalf("earn report %+v; want every order of both pages", earn)
	}
	if r.count(epDCD) != 1 || r.count(dcdPage("901")) != 1 {
		t.Fatalf("pages read: first %d, second %d", r.count(epDCD), r.count(dcdPage("901")))
	}
}

func TestDualInvestmentHistoryMustBeNewestFirst(t *testing.T) {
	t.Parallel()

	for name, page := range map[string]string{
		"ascending":       dcdOrders("live", "USDT", 1, 2),
		"repeated":        dcdOrders("live", "USDT", 5, 5),
		"missing id":      `[{"ordId":"","state":"live","notionalSz":"1","notionalCcy":"USDT"}]`,
		"not above page1": "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			if page == "" {
				// The second page repeats an order at or above the first page's oldest.
				r.always(epDCD, ok(dcdOrders("live", "USDT", descending(1000, dcdPageSize)...)))
				r.always(dcdPage("901"), ok(dcdOrders("live", "USDT", 901)))
			} else {
				r.always(epDCD, ok(page))
			}
			batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
			if err != nil {
				t.Fatal(err)
			}
			if earn := reportOf(t, batch, TypeEarn); earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassNormalization {
				t.Fatalf("earn report %+v", earn)
			}
		})
	}
}

func TestDualInvestmentHistoryBeyondTheLimitFailsEarn(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	before, newest := "", 10000
	for page := 0; page < dcdMaxPages; page++ {
		r.always(dcdPage(before), ok(dcdOrders("settled", "USDT", descending(newest, dcdPageSize)...)))
		newest -= dcdPageSize
		before = strconv.Itoa(newest + 1)
	}
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeEarn)
	if earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassUnsupported || !strings.Contains(earn.ErrorDetail, "1000 orders") {
		t.Fatalf("earn report %+v", earn)
	}
	if r.count(dcdPage(before)) != 0 {
		t.Fatal("the walk read past its limit")
	}
}

func TestDualInvestmentPagesWaitForTheRateLimit(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.earnWithout()
	pageTimes := make(chan time.Time, 2)
	r.always(epDCD, func(w http.ResponseWriter) {
		select {
		case pageTimes <- time.Now():
		default:
			t.Error("unexpected repeated page request")
		}
		ok(dcdOrders("live", "USDT", descending(1000, dcdPageSize)...))(w)
	})
	r.always(dcdPage("901"), func(w http.ResponseWriter) {
		select {
		case pageTimes <- time.Now():
		default:
			t.Error("unexpected repeated page request")
		}
		ok(`[]`)(w)
	})
	a.pace = 50 * time.Millisecond
	if _, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn}); err != nil {
		t.Fatal(err)
	}
	if first, second := r.count(epDCD), r.count(dcdPage("901")); first != 1 || second != 1 {
		t.Fatalf("page requests = %d, %d; want exactly one of each", first, second)
	}
	first, second := <-pageTimes, <-pageTimes
	if elapsed := second.Sub(first); elapsed < a.pace {
		t.Fatalf("two pages %s apart, want at least %s", elapsed, a.pace)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := a.wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled run must stop waiting: %v", err)
	}
}

// valuation answers asset-valuation with an earn bucket of earn USD.
func valuation(earn string) func(w http.ResponseWriter) {
	return ok(`[{"details":{"classic":"0","earn":"` + earn + `","funding":"0","trading":"0"},"totalBal":"` + earn + `","ts":"1"}]`)
}

func TestEarnCheckComparesWithOKXValuation(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		earn string
		ok   bool
	}{
		{"100", true},
		{"150", false},
	} {
		t.Run(tc.earn, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(epSavings, ok(`[{"ccy":"USDT","amt":"60"},{"ccy":"USDC","amt":"40"}]`))
			r.always(epStaking, ok(`[]`))
			r.always(epDCD, ok(`[]`))
			r.always(epValuation, valuation(tc.earn))
			batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeFunding, TypeEarn})
			if err != nil {
				t.Fatal(err)
			}
			earn := reportOf(t, batch, TypeEarn)
			if tc.ok != (earn.Status == adapter.StatusSucceeded) {
				t.Fatalf("OKX values earn at %s against 100 itemized: %+v", tc.earn, earn)
			}
			if !tc.ok && (earn.ErrorClass != adapter.ClassUnsupported || !strings.Contains(earn.ErrorDetail, "100.00 USD")) {
				t.Fatalf("the failure must name both amounts: %+v", earn)
			}
			if reportOf(t, batch, TypeFunding).Status != adapter.StatusSucceeded {
				t.Fatal("funding must not fail with the earn check")
			}
		})
	}
}

func TestEarnCheckExplainsPledgedLoanCollateral(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[]`))
	r.always(epStaking, ok(`[]`))
	r.always(epDCD, ok(`[]`))
	r.always(epFlexibleLoan, ok(`[{
		"ordId":"loan-1",
		"collateralData":[{"ccy":"BTC","amt":"0.00100545"}],
		"collateralNotionalUsd":"48.2897888",
		"loanData":[{"ccy":"USDT","amt":"2"}],
		"curLTV":"0.0415"}]`))
	r.always(epValuation, valuation("47.27"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeEarn)
	if earn.Status != adapter.StatusSucceeded || len(earn.Balances) != 0 || len(earn.EarnPositions) != 0 {
		t.Fatalf("pledged collateral should explain the earn bucket: %+v", earn)
	}
	if r.count(epFlexibleLoan) != 1 {
		t.Fatalf("flexible loan reads = %d, want 1", r.count(epFlexibleLoan))
	}
}

func TestEarnCheckDoesNotHideAnUnreadProductBehindCollateral(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[]`))
	r.always(epStaking, ok(`[]`))
	r.always(epDCD, ok(`[]`))
	r.always(epFlexibleLoan, ok(`[{
		"ordId":"loan-1",
		"collateralData":[{"ccy":"BTC","amt":"0.00100545"}],
		"collateralNotionalUsd":"48.2897888",
		"loanData":[{"ccy":"USDT","amt":"2"}],
		"curLTV":"0.0415"}]`))
	r.always(epValuation, valuation("57.27"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	earn := reportOf(t, batch, TypeEarn)
	if earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassUnsupported ||
		!strings.Contains(earn.ErrorDetail, "57.27 USD") || !strings.Contains(earn.ErrorDetail, "48.29 USD") {
		t.Fatalf("an unread product beyond collateral must fail: %+v", earn)
	}
}

func TestEarnCheckWithoutLoanOrdersStillFails(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[]`))
	r.always(epStaking, ok(`[]`))
	r.always(epDCD, ok(`[]`))
	r.always(epFlexibleLoan, ok(`[]`))
	r.always(epValuation, valuation("47.27"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	if earn := reportOf(t, batch, TypeEarn); earn.Status != adapter.StatusFailed || earn.ErrorClass != adapter.ClassUnsupported {
		t.Fatalf("without collateral the unread product must still fail: %+v", earn)
	}
}

func TestEarnAndLoansShareOneFlexibleLoanRead(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[]`))
	r.always(epStaking, ok(`[]`))
	r.always(epDCD, ok(`[]`))
	r.always(epFlexibleLoan, ok(`[{
		"ordId":"loan-1",
		"collateralData":[{"ccy":"BTC","amt":"0.001"}],
		"collateralNotionalUsd":"48",
		"loanData":[{"ccy":"USDT","amt":"2"}],
		"curLTV":"0.04"}]`))
	r.always(epValuation, valuation("47.5"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn, TypeLoans})
	if err != nil {
		t.Fatal(err)
	}
	if reportOf(t, batch, TypeEarn).Status != adapter.StatusSucceeded || reportOf(t, batch, TypeLoans).Status != adapter.StatusSucceeded {
		t.Fatalf("earn and loans reports %+v", batch.Reports)
	}
	if r.count(epFlexibleLoan) != 1 {
		t.Fatalf("flexible loan reads = %d, want 1", r.count(epFlexibleLoan))
	}
}

func TestEarnCheckNeedsTheValuation(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		answer func(w http.ResponseWriter)
		class  string
	}{
		"no earn bucket": {ok(`[{"details":{"trading":"1"},"totalBal":"1","ts":"1"}]`), adapter.ClassNormalization},
		"no rows":        {ok(`[]`), adapter.ClassNormalization},
		"not a decimal":  {valuation("n/a"), adapter.ClassNormalization},
		"rate limited":   {status(http.StatusTooManyRequests, `{"code":"50011","msg":"Too Many Requests","data":[]}`), adapter.ClassRateLimited},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, a := newReplay(t)
			r.always(epValuation, tc.answer)
			batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeFunding, TypeEarn})
			if err != nil {
				t.Fatal(err)
			}
			if earn := reportOf(t, batch, TypeEarn); earn.Status != adapter.StatusFailed || earn.ErrorClass != tc.class {
				t.Fatalf("earn report %+v, want %s", earn, tc.class)
			}
		})
	}
}

func TestEarnCheckIsSkippedWithoutPrices(t *testing.T) {
	t.Parallel()

	r, a := newReplay(t)
	r.always(epSavings, ok(`[{"ccy":"BTC","amt":"1"}]`))
	r.always(epStaking, ok(`[]`))
	r.always(epTickers, status(http.StatusServiceUnavailable, ``))
	r.always(epValuation, valuation("1000000"))
	batch, err := a.Collect(context.Background(), testCreds, adapter.StructureOKXUnified, []adapter.AccountType{TypeEarn})
	if err != nil {
		t.Fatal(err)
	}
	if earn := reportOf(t, batch, TypeEarn); earn.Status != adapter.StatusSucceeded {
		t.Fatalf("an unpriced balance cannot be compared, so the check must pass: %+v", earn)
	}
}
