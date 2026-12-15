package main

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// webHome makes a database for the web dashboard on 17/11/2026: a credit
// card with a late bill, a schedule that is due, a budget, a goal, a
// note and an account of another person.
func webHome(t *testing.T) string {
	t.Helper()
	home := ledger(t)
	at := func(args ...string) { on(t, home, "2026-11-17", args...) }
	at("cc", "add", "--name", "Visa Gold", "--code", "VISA", "--currency", "BRL", "--limit", "5000", "--closing", "25", "--due", "5")
	at("tx", "add", "--title", "Shoes", "--value", "300", "--account", "VISA", "--category", "OTHER", "--type", "expense", "--date", "20/10/2026")
	at("sc", "add", "--title", "Rent", "--code", "RENT", "--value", "900", "--account", "INTER", "--category", "OTHER", "--type", "expense", "--date", "17/11/2026", "--every", "month")
	at("bg", "add", "--title", "Food", "--code", "FOOD", "--limit", "50", "--currency", "BRL", "--categories", "FOOD", "--every", "month")
	at("gl", "add", "--title", "Trip", "--type", "save", "--code", "TRIP", "--target", "1000", "--currency", "BRL")
	at("tx", "add", "--title", "Market", "--value", "45", "--account", "INTER", "--category", "FOOD", "--tags", "weekly", "--date", "17/11/2026")
	at("nt", "add", "--title", "Ask about the fee", "--remind", "17/11/2026")
	at("ac", "add", "--name", "Conta Ana", "--code", "ANA", "--currency", "BRL", "--owner", "Ana")
	at("tx", "add", "--title", "Her market", "--value", "80", "--account", "ANA", "--category", "FOOD", "--date", "16/11/2026")
	t.Setenv("FINUX_DB", filepath.Join(home, "finux.db"))
	t.Setenv("HOME", home)
	t.Setenv("FINUX_TODAY", "2026-11-17")
	return home
}

// webGet asks the handler of the web dashboard for a path. change can
// change the request before it goes.
func webGet(t *testing.T, handler http.Handler, method, path string, change func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "http://127.0.0.1:8080"+path, nil)
	if change != nil {
		change(request)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestWebServesThePage(t *testing.T) {
	webHome(t)
	handler := webHandler("")
	page := webGet(t, handler, http.MethodGet, "/", nil)
	if page.Code != 200 || !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("page = %d %q", page.Code, page.Header().Get("Content-Type"))
	}
	for _, want := range []string{"<title>Finux</title>", `src="app.js"`, `src="pt-BR.js"`, `<html lang="en">`, `value="pt-BR"`, `id="language"`, `href="app.css"`, `<summary>View filters</summary>`, `<h1 id="page-title">Overview</h1>`} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("page lacks %q", want)
		}
	}
	// The page loads nothing from other computers.
	for _, file := range []string{"/", "/app.js", "/pt-BR.js", "/app.css", "/balance.svg"} {
		got := webGet(t, handler, http.MethodGet, file, nil)
		if got.Code != 200 || got.Body.Len() == 0 {
			t.Errorf("%s = %d with %d bytes", file, got.Code, got.Body.Len())
		}
		// The name of the SVG format looks like an address, but the
		// browser does not read it.
		if text := strings.ReplaceAll(got.Body.String(), "'http://www.w3.org/2000/svg'", ""); strings.Contains(text, "https://") || strings.Contains(text, "http://") {
			t.Errorf("%s has an address of another computer", file)
		}
		if got.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(got.Header().Get("Content-Security-Policy"), "default-src 'self'") {
			t.Errorf("%s lacks the security headers: %v", file, got.Header())
		}
	}
	if got := webGet(t, handler, http.MethodGet, "/nothing", nil); got.Code != 404 {
		t.Errorf("unknown path = %d", got.Code)
	}
	// The dashboard only reads.
	if got := webGet(t, handler, http.MethodPost, "/api/data", nil); got.Code != 405 {
		t.Errorf("POST = %d", got.Code)
	}
	// A page of another site cannot read the data through a name that
	// points to this computer.
	if got := webGet(t, handler, http.MethodGet, "/api/data", func(r *http.Request) { r.Host = "evil.example:8080" }); got.Code != 403 {
		t.Errorf("request for another host = %d", got.Code)
	}
	if got := webGet(t, handler, http.MethodGet, "/api/data", func(r *http.Request) { r.Host = "localhost:8080" }); got.Code != 200 {
		t.Errorf("request for localhost = %d", got.Code)
	}
}

// webData reads the data of the dashboard as the page gets it.
func webData(t *testing.T, handler http.Handler, query string) map[string]any {
	t.Helper()
	got := webGet(t, handler, http.MethodGet, "/api/data"+query, nil)
	if got.Code != 200 || !strings.HasPrefix(got.Header().Get("Content-Type"), "application/json") || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("data = %d %v %s", got.Code, got.Header(), got.Body.String())
	}
	var data map[string]any
	if err := json.Unmarshal(got.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

// webCodes joins one field of each item of a list of the data.
func webCodes(t *testing.T, data map[string]any, list, field string) string {
	t.Helper()
	items, ok := data[list].([]any)
	if !ok {
		t.Fatalf("data has no list %q: %v", list, data[list])
	}
	values := make([]string, len(items))
	for i, item := range items {
		values[i], _ = item.(map[string]any)[field].(string)
	}
	return strings.Join(values, " ")
}

func TestWebDuesInDateOrderAcrossBillsAndSchedules(t *testing.T) {
	home := webHome(t)
	on(t, home, "2026-11-17", "sc", "add", "--title", "Power", "--code", "POWER", "--value", "80", "--account", "INTER", "--category", "OTHER", "--type", "expense", "--date", "01/11/2026", "--every", "month")
	data := webData(t, webHandler(""), "")
	if got := webCodes(t, data, "dues", "code"); got != "POWER VISA RENT" {
		t.Errorf("dues = %q, want POWER VISA RENT", got)
	}
}

func TestWebGivesTheData(t *testing.T) {
	webHome(t)
	handler := webHandler("")
	data := webData(t, handler, "")
	if data["today"] != "2026-11-17" || data["month_end"] != "2026-11-30" || data["version"] != version {
		t.Errorf("today = %v, month_end = %v, version = %v", data["today"], data["month_end"], data["version"])
	}
	for list, want := range map[string]string{
		"accounts": "INTER NU WISE", "credit_cards": "VISA", "budgets": "FOOD", "goals": "TRIP", "schedules": "RENT",
	} {
		if got := webCodes(t, data, list, "code"); got != want {
			t.Errorf("%s = %q, want %q", list, got, want)
		}
	}
	if got := webCodes(t, data, "transactions", "title"); got != "Market Shoes" {
		t.Errorf("transactions = %q", got)
	}
	if got := webCodes(t, data, "notes", "title"); got != "Ask about the fee" {
		t.Errorf("notes = %q", got)
	}
	if got := webCodes(t, data, "categories", "code"); !strings.Contains(got, "FOOD") {
		t.Errorf("categories = %q", got)
	}
	if got := webCodes(t, data, "colors", "key"); !strings.Contains(got, "orange") || at(t, data, "colors", 0, "hex") != "#EF4444" {
		t.Errorf("colors = %q", got)
	}
	// The page formats the totals that it adds as Finux does.
	if got := webCodes(t, data, "currencies", "code") + " " + at(t, data, "currencies", 2, "symbol") + at(t, data, "currencies", 2, "decimal"); got != "USD EUR BRL BTC R$," {
		t.Errorf("currencies = %q", got)
	}
	// The credit card has its bills, and the page knows the current one.
	if got := at(t, data, "credit_cards", 0, "current_bill"); got != "2026-12" {
		t.Errorf("current bill = %q", got)
	}
	if period, status := at(t, data, "credit_cards", 0, "bills", 0, "period"), at(t, data, "credit_cards", 0, "bills", 0, "status"); period != "2026-11" || status != "late" {
		t.Errorf("first bill = %s %s", period, status)
	}
	// What waits until the month ends: the late bill and the schedule.
	if got := webCodes(t, data, "dues", "code") + " / " + webCodes(t, data, "dues", "kind") + " / " + webCodes(t, data, "dues", "status") + " / " + webCodes(t, data, "dues", "date"); got != "VISA RENT / bill schedule / overdue today / 2026-11-05 2026-11-17" {
		t.Errorf("dues = %q", got)
	}
	if got := at(t, data, "dues", 0, "amount", "minor") + " " + at(t, data, "dues", 1, "amount", "formatted") + " " + at(t, data, "dues", 0, "title"); got != "-30000 -R$ 900,00 Bill 11/2026" {
		t.Errorf("amounts of the dues = %q", got)
	}

	// The accounts of other persons come only when the page asks.
	all := webData(t, handler, "?include_others=1")
	if got := webCodes(t, all, "accounts", "code"); got != "INTER ANA NU WISE" {
		t.Errorf("accounts of all persons = %q", got)
	}
	if got := webCodes(t, all, "transactions", "title"); got != "Market Her market Shoes" {
		t.Errorf("transactions of all persons = %q", got)
	}
}

func TestWebAsksForThePassword(t *testing.T) {
	webHome(t)
	handler := webHandler("secret")
	fromOutside := func(password string) func(*http.Request) {
		return func(r *http.Request) {
			r.Host = "192.168.0.10:8080"
			if password != "" {
				r.SetBasicAuth("me", password)
			}
		}
	}
	for _, path := range []string{"/", "/api/data"} {
		got := webGet(t, handler, http.MethodGet, path, fromOutside(""))
		if got.Code != 401 || !strings.HasPrefix(got.Header().Get("WWW-Authenticate"), "Basic") || strings.Contains(got.Body.String(), "INTER") {
			t.Errorf("%s without a password = %d %v", path, got.Code, got.Header())
		}
		if got := webGet(t, handler, http.MethodGet, path, fromOutside("wrong")); got.Code != 401 {
			t.Errorf("%s with a wrong password = %d", path, got.Code)
		}
		if got := webGet(t, handler, http.MethodGet, path, fromOutside("secret")); got.Code != 200 {
			t.Errorf("%s with the password = %d", path, got.Code)
		}
	}
}

// freeAddress returns an address of this computer that nothing uses.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().String()
}

func TestDaemonServesTheWebDashboard(t *testing.T) {
	home := ledger(t)
	address := freeAddress(t)
	succeed(t, home, "config", "set", "daemon-web", address)
	stop := startDaemon(t, home, nil)
	var status int
	var body string
	for range 100 {
		response, err := http.Get("http://" + address + "/api/data")
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		text, _ := io.ReadAll(response.Body)
		response.Body.Close()
		status, body = response.StatusCode, string(text)
		break
	}
	if status != 200 || !strings.Contains(body, `"code":"INTER"`) {
		t.Fatalf("data = %d %q", status, body)
	}
	if log := stop(); !strings.Contains(log, "Finux web dashboard listens on http://"+address+"/ (no password)") {
		t.Fatalf("log:\n%s", log)
	}

	// Other computers can reach this address: it needs a password.
	_, port, _ := net.SplitHostPort(freeAddress(t))
	succeed(t, home, "config", "set", "daemon-web", "0.0.0.0:"+port)
	stop = startDaemon(t, home, nil)
	time.Sleep(300 * time.Millisecond)
	if log := stop(); !strings.Contains(log, "Web dashboard: other computers can reach the address 0.0.0.0:"+port+": set a password in the FINUX_WEB_PASSWORD environment variable") {
		t.Fatalf("log without a password:\n%s", log)
	}
	stop = startDaemon(t, home, nil, "FINUX_WEB_PASSWORD=secret")
	for range 100 {
		response, err := http.Get("http://127.0.0.1:" + port + "/")
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			continue
		}
		response.Body.Close()
		status = response.StatusCode
		break
	}
	if log := stop(); status != 401 || !strings.Contains(log, "(password from FINUX_WEB_PASSWORD)") {
		t.Fatalf("status with a password = %d, log:\n%s", status, log)
	}
}
