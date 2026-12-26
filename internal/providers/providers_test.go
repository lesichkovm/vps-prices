package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func getFixture(t *testing.T, filename string) []byte {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", filename)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("Failed to read fixture %s: %v", filename, err)
	}
	return data
}

func TestLinodeProvider(t *testing.T) {
	fixture := getFixture(t, "linode_types.json")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewLinodeProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Linode Fetch error: %v", err)
	}

	if len(plans) == 0 {
		t.Fatal("Expected Linode plans, got 0")
	}

	p0 := plans[0]
	if p0.Provider != "Linode" || p0.Memory != "1" || p0.CPU != "1" || p0.Disk != "25" || p0.Price != "5.00" {
		t.Errorf("Unexpected Linode plan 0: %+v", p0)
	}
}

func TestVultrProvider(t *testing.T) {
	fixture := getFixture(t, "vultr_plans.json")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewVultrProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Vultr Fetch error: %v", err)
	}

	if len(plans) == 0 {
		t.Fatal("Expected Vultr plans, got 0")
	}

	hasIPv6 := false
	for _, p := range plans {
		if p.Provider == "Vultr (IPv6)" {
			hasIPv6 = true
			break
		}
	}
	if !hasIPv6 {
		t.Error("Expected Vultr (IPv6) plan in Vultr results")
	}
}

func TestAWSLightsailProvider(t *testing.T) {
	fixture := getFixture(t, "aws_lightsail.json")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewAWSLightsailProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("AWS Lightsail Fetch error: %v", err)
	}

	if len(plans) == 0 {
		t.Fatal("Expected AWS Lightsail plans, got 0")
	}
}

func TestHetznerProvider(t *testing.T) {
	regularFixture := getFixture(t, "hetzner_regular_performance.html")
	costFixture := getFixture(t, "hetzner_cost_optimized.html")
	dataFixture := getFixture(t, "hetzner_cloud_data.json")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/regular":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write(regularFixture)
		case "/cost":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write(costFixture)
		case "/data":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(dataFixture)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewHetznerProvider(client, server.URL+"/regular", server.URL+"/cost", server.URL+"/data")

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Hetzner Fetch error: %v", err)
	}

	if len(plans) != 11 {
		t.Fatalf("Expected 11 shared x86 Hetzner plans, got %d", len(plans))
	}

	p0 := plans[0]
	if p0.Provider != "Hetzner" || p0.PlanID != "CX23" || p0.Memory != "4" || p0.CPU != "2" || p0.Disk != "40" || p0.Price != "5.49" || p0.Currency != "eur" {
		t.Errorf("Unexpected Hetzner plan 0: %+v", p0)
	}
	p6 := plans[6]
	if p6.PlanID != "CPX22" || p6.Memory != "4" || p6.CPU != "2" || p6.Disk != "80" || p6.Price != "19.49" {
		t.Errorf("Unexpected Hetzner plan 6: %+v", p6)
	}
	p10 := plans[10]
	if p10.PlanID != "CPX62" || p10.Memory != "32" || p10.CPU != "16" || p10.Disk != "640" || p10.Price != "129.99" {
		t.Errorf("Unexpected Hetzner plan 10: %+v", p10)
	}
}

func TestHetznerProviderRejectsMissingTable(t *testing.T) {
	if _, err := parseHetznerRegularPerformancePlans("<html><body></body></html>", "https://example.com", 0.5, nil); err == nil {
		t.Fatal("Expected Hetzner parser to reject missing pricing rows")
	}
}

func TestDigitalOceanProvider(t *testing.T) {
	fixture := getFixture(t, "digitalocean_droplets.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewDigitalOceanProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("DigitalOcean Fetch error: %v", err)
	}

	if len(plans) != 7 {
		t.Fatalf("Expected 7 DigitalOcean plans, got %d", len(plans))
	}

	p0 := plans[0]
	if p0.Provider != "DigitalOcean" || p0.PlanID != "s-1vcpu-512mb-10gb" || p0.Memory != "0.5" || p0.CPU != "1" || p0.Disk != "10" || p0.Price != "4.00" || p0.Currency != "usd" {
		t.Errorf("Unexpected DigitalOcean plan 0: %+v", p0)
	}
	p3 := plans[3]
	if p3.PlanID != "s-2vcpu-2gb" || p3.Memory != "2" || p3.CPU != "2" || p3.Disk != "60" || p3.Price != "18.00" {
		t.Errorf("Unexpected DigitalOcean plan 3: %+v", p3)
	}
}

func TestDigitalOceanProviderRejectsMissingTable(t *testing.T) {
	if _, err := parseDigitalOceanDropletPlans("<html><body></body></html>", "https://example.com"); err == nil {
		t.Fatal("Expected DigitalOcean parser to reject a missing Basic Droplets section")
	}
}

func TestHostingerProvider(t *testing.T) {
	fixture := getFixture(t, "hostinger.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewHostingerProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Hostinger Fetch error: %v", err)
	}

	if len(plans) != 4 {
		t.Fatalf("Expected 4 Hostinger plans, got %d", len(plans))
	}

	if plans[0].Provider != "Hostinger" || plans[0].Price != "19.49" {
		t.Errorf("Unexpected Hostinger plan 0: %+v", plans[0])
	}
}

func TestNetcupProvider(t *testing.T) {
	fixture := getFixture(t, "netcup.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewNetcupProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Netcup Fetch error: %v", err)
	}

	if len(plans) != 5 {
		t.Fatalf("Expected 5 Netcup plans, got %d", len(plans))
	}

	if plans[0].Provider != "Netcup" || plans[0].Currency != "eur" {
		t.Errorf("Unexpected Netcup plan 0: %+v", plans[0])
	}
}

func TestIONOSProvider(t *testing.T) {
	fixture := getFixture(t, "ionos.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewIONOSProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("IONOS Fetch error: %v", err)
	}

	if len(plans) != 4 {
		t.Fatalf("Expected 4 IONOS plans, got %d", len(plans))
	}

	p0 := plans[0]
	if p0.Provider != "IONOS" || p0.PlanID != "VPS S+" || p0.Memory != "2" || p0.CPU != "1" || p0.Disk != "60" || p0.Price != "6.00" || p0.Currency != "usd" {
		t.Errorf("Unexpected IONOS plan 0: %+v", p0)
	}
	p3 := plans[3]
	if p3.PlanID != "VPS XL+" || p3.Memory != "16" || p3.CPU != "8" || p3.Disk != "480" || p3.Price != "47.00" {
		t.Errorf("Unexpected IONOS plan 3: %+v", p3)
	}
}

func TestIONOSProviderRejectsMissingCards(t *testing.T) {
	if _, err := parseIONOSVPSPlans("<html><body></body></html>", "https://example.com"); err == nil {
		t.Fatal("Expected IONOS parser to reject missing VPS+ cards")
	}
}

func TestUpCloudProvider(t *testing.T) {
	fixture := getFixture(t, "upcloud.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewUpCloudProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("UpCloud Fetch error: %v", err)
	}

	if len(plans) != 6 {
		t.Fatalf("Expected 6 UpCloud plans, got %d", len(plans))
	}
}

func TestRackNerdProvider(t *testing.T) {
	fixture := getFixture(t, "racknerd.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewRackNerdProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("RackNerd Fetch error: %v", err)
	}

	if len(plans) != 7 {
		t.Fatalf("Expected 7 RackNerd plans, got %d", len(plans))
	}
}

func TestKamateraProvider(t *testing.T) {
	fixture := getFixture(t, "kamatera.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewKamateraProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Kamatera Fetch error: %v", err)
	}

	if len(plans) != 6 {
		t.Fatalf("Expected 6 Kamatera plans, got %d", len(plans))
	}
}

func TestVPSMartProvider(t *testing.T) {
	fixture := getFixture(t, "vpsmart.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewVPSMartProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("VPSMart Fetch error: %v", err)
	}

	if len(plans) != 8 {
		t.Fatalf("Expected 8 VPSMart plans, got %d", len(plans))
	}

	if plans[0].Provider != "VPSMart" || plans[0].Price != "5.88" {
		t.Errorf("Unexpected VPSMart plan 0: %+v", plans[0])
	}
}

func TestContaboProvider(t *testing.T) {
	fixture := getFixture(t, "contabo.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewContaboProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Contabo Fetch error: %v", err)
	}

	if len(plans) != 2 {
		t.Fatalf("Expected 2 Contabo Core VPS plans, got %d", len(plans))
	}

	p0 := plans[0]
	if p0.Provider != "Contabo" || p0.Memory != "8" || p0.CPU != "4" || p0.Disk != "100" || p0.Price != "5.50" || p0.Currency != "eur" {
		t.Errorf("Unexpected Contabo plan 0: %+v", p0)
	}

	p1 := plans[1]
	if p1.Memory != "12" || p1.CPU != "6" || p1.Disk != "200" || p1.Price != "7.50" {
		t.Errorf("Unexpected Contabo plan 1: %+v", p1)
	}
}

func TestRaffProvider(t *testing.T) {
	fixture := getFixture(t, "raff.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewRaffProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Raff Fetch error: %v", err)
	}

	if len(plans) != 3 {
		t.Fatalf("Expected 3 Raff plans, got %d", len(plans))
	}

	p0 := plans[0]
	if p0.Provider != "Raff Technologies" || p0.Memory != "2" || p0.CPU != "1" || p0.Disk != "25" || p0.Price != "4.99" {
		t.Errorf("Unexpected Raff plan 0: %+v", p0)
	}
}

func TestOVHProvider(t *testing.T) {
	fixture := getFixture(t, "ovh_vps.html")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	client := NewHTTPClient(5 * time.Second)
	provider := NewOVHProvider(client, server.URL)

	plans, err := provider.Fetch(context.Background())
	if err != nil {
		t.Fatalf("OVH Fetch error: %v", err)
	}

	if len(plans) != 4 {
		t.Fatalf("Expected 4 OVH plans, got %d", len(plans))
	}

	expectedPrices := map[string]string{
		"VPS-1": "3.31",
		"VPS-2": "6.29",
		"VPS-3": "9.01",
		"VPS-4": "17.34",
	}

	for _, p := range plans {
		expectedPrice, ok := expectedPrices[p.PlanID]
		if !ok {
			t.Errorf("Unexpected plan ID: %s", p.PlanID)
			continue
		}
		if p.Price != expectedPrice {
			t.Errorf("Plan %s expected price %s, got %s", p.PlanID, expectedPrice, p.Price)
		}
	}
}

func TestTovaHubProvider(t *testing.T) {
	fixture := string(getFixture(t, "tovahub.json"))
	client := NewHTTPClient(5 * time.Second)
	for _, tc := range []struct{ name, from, to string }{
		{"EU Core monthly", "", ""},
		{"wrong region", "EU", "US-central"},
		{"wrong currency", "USD", "EUR"},
		{"annual only", `"months": 1,`, `"months": 24,`},
		{"two monthly prices", `"months": 12,`, `"months": 1,`},
		{"non-integer cents", "990", "9.90"},
		{"zero price in second plan", "1490", "0"},
		{"no active Core plans", "core", "vds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fixture
			if tc.from != "" {
				data = strings.ReplaceAll(data, tc.from, tc.to)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(data))
			}))
			defer server.Close()

			plans, err := NewTovaHubProvider(client, server.URL).Fetch(t.Context())
			if tc.from != "" {
				if err == nil || len(plans) != 0 {
					t.Fatalf("wanted a catalog error with no partial results, got %v, %v", plans, err)
				}
				return
			}
			if err != nil || len(plans) != 2 {
				t.Fatalf("expected two Core plans, got %v, %v", plans, err)
			}
			p := plans[0]
			if p.Provider != "TovaHub" || p.PlanID != "V153" || p.CPU != "4" ||
				p.Memory != "8" || p.Disk != "100" || p.Currency != "usd" || p.Price != "9.90" ||
				p.OriginalPrice != 9.90 || p.USDPrice != 9.90 || plans[1].Price != "14.90" {
				t.Fatalf("unexpected monthly plans: %+v", plans)
			}
		})
	}
}
