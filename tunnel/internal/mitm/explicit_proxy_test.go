package mitm

import (
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type webTestBlocker struct{}

func (webTestBlocker) IsDomainBlocked(host string) bool              { return host == "ads.test" }
func (webTestBlocker) LookupIP(string) (net.IP, error)               { return net.ParseIP("127.0.0.1"), nil }
func (webTestBlocker) IsDoHBlockingEnabled() bool                    { return false }
func (webTestBlocker) LogConnection(FlowID, int)                     {}
func (webTestBlocker) DialProxy(net.IP, int) (net.Conn, bool, error) { return nil, false, nil }

type webBypass bool

func (b webBypass) BypassWebFiltering(string) bool { return bool(b) }

func proxyClient(t *testing.T, p *ExplicitProxy, roots *x509.CertPool) *http.Client {
	t.Helper()
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	t.Cleanup(p.Stop)
	addr, _ := url.Parse(server.URL)
	tr := &http.Transport{Proxy: http.ProxyURL(addr), TLSClientConfig: &tls.Config{RootCAs: roots}}
	t.Cleanup(tr.CloseIdleConnections)
	return &http.Client{Transport: tr, Timeout: 5 * time.Second}
}

func readWeb(t *testing.T, client *http.Client, target string) (int, string) {
	t.Helper()
	resp, err := client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestExplicitProxyHTTPFiltersAndBypasses(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><head></head><body>allowed</body></html>")
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	cert, err := NewCertManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	filter := NewMitmFilter()
	filter.SetAdPathPatterns([]string{"/ads.js"})
	proxy := NewExplicitProxy(cert, filter, webTestBlocker{}, false, nil)
	client := proxyClient(t, proxy, nil)
	if status, _ := readWeb(t, client, "http://ads.test:"+u.Port()+"/"); status != 403 {
		t.Fatalf("blocked domain = %d", status)
	}
	if status, _ := readWeb(t, client, "http://site.test:"+u.Port()+"/ads.js"); status != 204 {
		t.Fatalf("ad path = %d", status)
	}
	if status, body := readWeb(t, client, "http://site.test:"+u.Port()+"/"); status != 200 || !strings.Contains(body, "local.pwhs.app") {
		t.Fatalf("cosmetic injection = %d %s", status, body)
	}
	if !strings.Contains(proxy.StatsJSON(), `"blocked":2`) {
		t.Fatal(proxy.StatsJSON())
	}
	bypass := NewExplicitProxy(cert, filter, webTestBlocker{}, false, webBypass(true))
	other := proxyClient(t, bypass, nil)
	if status, body := readWeb(t, other, "http://ads.test:"+u.Port()+"/ads.js"); status != 200 || strings.Contains(body, "local.pwhs.app") {
		t.Fatalf("bypass was filtered: %d %s", status, body)
	}
}

func TestExplicitProxyAppliesDomainModules(t *testing.T) {
	if err := ActiveModuleStore.UpdateFromJSON(`{"modules":[{"id":"test","enabled":true,"domains":["site.test"],"mock_paths":[{"pattern":"/module-ad","status":200,"body":"{}"}]}]}`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ActiveModuleStore.UpdateFromJSON("") })
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "upstream")
	}))
	t.Cleanup(up.Close)
	_, port, _ := net.SplitHostPort(up.Listener.Addr().String())
	p := NewExplicitProxy(nil, NewMitmFilter(), webTestBlocker{}, false, nil)
	client := proxyClient(t, p, nil)
	if code, body := readWeb(t, client, "http://site.test:"+port+"/module-ad"); code != 200 || body != "{}" {
		t.Fatalf("domain module response: %d %s", code, body)
	}
	if code, body := readWeb(t, client, "http://other.test:"+port+"/module-ad"); code != 200 || body != "upstream" {
		t.Fatalf("domain module affected another host: %d %s", code, body)
	}
}

func TestExplicitProxyHTTPSFiltersWithSeparateTrust(t *testing.T) {
	upCA, err := NewCertManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listener, err := tls.Listen("tcp4", "127.0.0.1:0", upCA.GetDynamicTLSConfigForHost("site.test"))
	if err != nil {
		t.Fatal(err)
	}
	up := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><head></head><body>secure</body></html>")
	})}
	go func() { _ = up.Serve(listener) }()
	defer up.Close()
	cert, err := NewCertManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	filter := NewMitmFilter()
	filter.SetAdPathPatterns([]string{"/ads.js"})
	proxy := NewExplicitProxy(cert, filter, webTestBlocker{}, true, nil)
	upRoots := x509.NewCertPool()
	upRoots.AppendCertsFromPEM([]byte(upCA.GetCACertPEM()))
	proxy.transport.TLSClientConfig = &tls.Config{RootCAs: upRoots}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(cert.GetCACertPEM()))
	client := proxyClient(t, proxy, roots)
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	target := "https://site.test:" + port
	if status, body := readWeb(t, client, target+"/"); status != 200 || !strings.Contains(body, "local.pwhs.app") {
		t.Fatalf("HTTPS injection = %d %s", status, body)
	}
	if status, _ := readWeb(t, client, target+"/ads.js"); status != 204 {
		t.Fatalf("HTTPS URL rule = %d", status)
	}
	proxy.transport.CloseIdleConnections()
	proxy.transport.TLSClientConfig = &tls.Config{RootCAs: x509.NewCertPool()}
	if status, _ := readWeb(t, client, target+"/untrusted"); status != 502 {
		t.Fatalf("untrusted upstream certificate accepted = %d", status)
	}
}

func TestExplicitProxySensitiveHTTPSRemainsEncrypted(t *testing.T) {
	upCA, err := NewCertManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	listener, err := tls.Listen("tcp4", "127.0.0.1:0", upCA.GetDynamicTLSConfigForHost("bank.test"))
	if err != nil {
		t.Fatal(err)
	}
	up := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><head></head><body>bank</body></html>")
	})}
	go func() { _ = up.Serve(listener) }()
	defer up.Close()
	cert, err := NewCertManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proxy := NewExplicitProxy(cert, NewMitmFilter(), webTestBlocker{}, true, nil)
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(upCA.GetCACertPEM()))
	client := proxyClient(t, proxy, roots)
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	if status, body := readWeb(t, client, "https://bank.test:"+port+"/"); status != 200 || strings.Contains(body, "local.pwhs.app") {
		t.Fatalf("sensitive connection intercepted = %d %s", status, body)
	}
}

type whiteTestBlocker struct{ webTestBlocker }

func (whiteTestBlocker) CheckDomainBlock(host string) (bool, string) {
	return host == "ads.test", "test-reason"
}
func (whiteTestBlocker) IsDomainWhitelisted(host string) bool           { return host == "white.test" }
func (whiteTestBlocker) LogMitmQuery(FlowID, string, bool, string, int) {}
func TestExplicitProxyWhitelistAndDiagnosticsStayLocal(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__blockads_log__" {
			t.Error("diagnostic reached upstream")
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><head></head><body>allowed</body></html>")
	}))
	defer up.Close()
	u, _ := url.Parse(up.URL)
	filter := NewMitmFilter()
	filter.SetAdPathPatterns([]string{"/ads.js"})
	p := NewExplicitProxy(nil, filter, whiteTestBlocker{}, false, nil)
	client := proxyClient(t, p, nil)
	if status, body := readWeb(t, client, "http://white.test:"+u.Port()+"/ads.js"); status != 200 || strings.Contains(body, "local.pwhs.app") {
		t.Fatalf("explicit whitelist failed: %d %s", status, body)
	}
	if status, _ := readWeb(t, client, "http://site.test:"+u.Port()+"/ads.js"); status != 204 {
		t.Fatalf("URL rule missed: %d", status)
	}
	if status, _ := readWeb(t, client, "http://site.test:"+u.Port()+"/__blockads_log__"); status != 204 {
		t.Fatalf("beacon was not local: %d", status)
	}
}

func TestExplicitProxyTranslatesHTTP2UpstreamToHTTP1(t *testing.T) {
	upstreamCA, err := NewCertManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Errorf("expected HTTP/2 upstream, got %s", r.Proto)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><head></head><body>normal page</body></html>")
	}))
	upstream.EnableHTTP2 = true
	upstream.TLS = upstreamCA.GetDynamicTLSConfigForHost("site.test")
	upstream.TLS.NextProtos = []string{"h2", "http/1.1"}
	upstream.StartTLS()
	t.Cleanup(upstream.Close)
	ca, err := NewCertManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proxy := NewExplicitProxy(ca, NewMitmFilter(), webTestBlocker{}, true, nil)
	upstreamRoots := x509.NewCertPool()
	upstreamRoots.AppendCertsFromPEM([]byte(upstreamCA.GetCACertPEM()))
	proxy.transport.TLSClientConfig = &tls.Config{RootCAs: upstreamRoots}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(ca.GetCACertPEM()))
	client := proxyClient(t, proxy, roots)
	_, port, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	for i := 0; i < 2; i++ {
		resp, err := client.Get("https://site.test:" + port + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.ProtoMajor != 1 || resp.ProtoMinor != 1 {
			t.Errorf("expected textual HTTP/1.1 downstream, got %s", resp.Proto)
		}
		if resp.StatusCode != 200 || !strings.Contains(string(body), "normal page") || !strings.Contains(string(body), "local.pwhs.app/cosmetic.css") {
			t.Errorf("content/injection lost: %d %s", resp.StatusCode, body)
		}
	}
}
