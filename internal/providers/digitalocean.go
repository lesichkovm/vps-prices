package providers

import (
	"context"
	"fmt"
	htmlpkg "html"
	"regexp"
	"strconv"
	"strings"

	"github.com/lesichkovm/vps-prices/internal/model"
)

type DigitalOceanProvider struct {
	client *HTTPClient
	url    string
}

func NewDigitalOceanProvider(client *HTTPClient, customURL string) *DigitalOceanProvider {
	u := "https://www.digitalocean.com/pricing/droplets"
	if customURL != "" {
		u = customURL
	}
	return &DigitalOceanProvider{client: client, url: u}
}

func (p *DigitalOceanProvider) Name() string {
	return "DigitalOcean"
}

func (p *DigitalOceanProvider) Fetch(ctx context.Context) ([]model.Plan, error) {
	body, err := p.client.Get(ctx, p.url, nil)
	if err != nil {
		return nil, fmt.Errorf("DigitalOcean fetch failed: %w", err)
	}

	plans, err := parseDigitalOceanDropletPlans(string(body), p.url)
	if err != nil {
		return nil, fmt.Errorf("DigitalOcean parse failed: %w", err)
	}

	return plans, nil
}

func parseDigitalOceanDropletPlans(htmlContent, sourceURL string) ([]model.Plan, error) {
	basicIndex := strings.Index(htmlContent, `id="basic-droplets"`)
	if basicIndex < 0 {
		return nil, fmt.Errorf("Basic Droplets section not found")
	}

	remainder := htmlContent[basicIndex:]
	tableStart := strings.Index(remainder, "<table")
	if tableStart < 0 {
		return nil, fmt.Errorf("Basic Droplets pricing table not found")
	}
	tableEnd := strings.Index(remainder[tableStart:], "</table>")
	if tableEnd < 0 {
		return nil, fmt.Errorf("Basic Droplets pricing table not closed")
	}
	table := remainder[tableStart : tableStart+tableEnd+len("</table>")]

	tagRe := regexp.MustCompile(`(?s)<[^>]+>`)
	cleanCell := func(raw string) string {
		text := tagRe.ReplaceAllString(raw, "")
		text = htmlpkg.UnescapeString(text)
		return strings.Join(strings.Fields(text), " ")
	}

	theadRe := regexp.MustCompile(`(?s)<thead[^>]*>(.*?)</thead>`)
	headerCellRe := regexp.MustCompile(`(?s)<th[^>]*>(.*?)</th>`)
	theadMatch := theadRe.FindStringSubmatch(table)
	if len(theadMatch) != 2 {
		return nil, fmt.Errorf("Basic Droplets table header not found")
	}
	headerMatches := headerCellRe.FindAllStringSubmatch(theadMatch[1], -1)
	expectedHeaders := []string{"Memory", "vCPU", "Transfer", "SSD", "$/hr", "$/mo"}
	if len(headerMatches) != len(expectedHeaders) {
		return nil, fmt.Errorf("unexpected Basic Droplets header count %d", len(headerMatches))
	}
	for i, expected := range expectedHeaders {
		if cleanCell(headerMatches[i][1]) != expected {
			return nil, fmt.Errorf("unexpected Basic Droplets header %q", cleanCell(headerMatches[i][1]))
		}
	}

	tbodyRe := regexp.MustCompile(`(?s)<tbody[^>]*>(.*?)</tbody>`)
	tbodyMatch := tbodyRe.FindStringSubmatch(table)
	if len(tbodyMatch) != 2 {
		return nil, fmt.Errorf("Basic Droplets pricing table body not found")
	}

	rowRe := regexp.MustCompile(`(?s)<tr[^>]*>(.*?)</tr>`)
	cellRe := regexp.MustCompile(`(?s)<td[^>]*>(.*?)</td>`)
	slugRe := regexp.MustCompile(`(?i)(?:size%3d|[?&]size=)([^&"']+)`)
	memoryRe := regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*(MiB|GiB)$`)
	cpuRe := regexp.MustCompile(`^(\d+)\s+vCPUs?$`)
	diskRe := regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*GiB$`)
	priceRe := regexp.MustCompile(`^\$(\d+(?:\.\d+)?)$`)

	allowedSlugs := map[string]bool{
		"s-1vcpu-512mb-10gb": true,
		"s-1vcpu-1gb":        true,
		"s-1vcpu-2gb":        true,
		"s-2vcpu-2gb":        true,
		"s-2vcpu-4gb":        true,
		"s-4vcpu-8gb":        true,
		"s-8vcpu-16gb":       true,
	}

	rows := rowRe.FindAllStringSubmatch(tbodyMatch[1], -1)
	plans := make([]model.Plan, 0, len(rows))
	seen := make(map[string]bool)

	for _, rowMatch := range rows {
		row := rowMatch[1]
		slugMatch := slugRe.FindStringSubmatch(row)
		if len(slugMatch) != 2 {
			return nil, fmt.Errorf("Droplet row missing plan slug")
		}
		slug := slugMatch[1]
		if !allowedSlugs[slug] {
			return nil, fmt.Errorf("unexpected Droplet slug %s", slug)
		}
		if seen[slug] {
			return nil, fmt.Errorf("duplicate Droplet slug %s", slug)
		}

		cellMatches := cellRe.FindAllStringSubmatch(row, -1)
		if len(cellMatches) != len(expectedHeaders) {
			return nil, fmt.Errorf("incomplete Droplet row for %s", slug)
		}

		cells := make([]string, len(cellMatches))
		for i, cellMatch := range cellMatches {
			cells[i] = cleanCell(cellMatch[1])
		}

		memory, err := digitalOceanMemoryGB(memoryRe, cells[0])
		if err != nil {
			return nil, fmt.Errorf("memory not found for %s", slug)
		}

		cpuMatch := cpuRe.FindStringSubmatch(cells[1])
		transferMatch := diskRe.FindStringSubmatch(strings.ReplaceAll(cells[2], ",", ""))
		diskMatch := diskRe.FindStringSubmatch(cells[3])
		hourlyMatch := priceRe.FindStringSubmatch(cells[4])
		priceMatch := priceRe.FindStringSubmatch(cells[5])
		if len(cpuMatch) != 2 || len(transferMatch) != 2 || len(diskMatch) != 2 || len(hourlyMatch) != 2 || len(priceMatch) != 2 {
			return nil, fmt.Errorf("incomplete Droplet specifications for %s", slug)
		}

		hourly, err := strconv.ParseFloat(hourlyMatch[1], 64)
		if err != nil || hourly <= 0 {
			return nil, fmt.Errorf("invalid hourly price for %s", slug)
		}
		price, err := strconv.ParseFloat(priceMatch[1], 64)
		if err != nil || price <= 0 {
			return nil, fmt.Errorf("invalid monthly price for %s", slug)
		}
		if ratio := price / hourly; ratio < 660 || ratio > 690 {
			return nil, fmt.Errorf("inconsistent hourly and monthly prices for %s", slug)
		}

		seen[slug] = true
		plans = append(plans, model.Plan{
			Provider:      "DigitalOcean",
			Memory:        memory,
			CPU:           cpuMatch[1],
			Disk:          diskMatch[1],
			Price:         fmt.Sprintf("%.2f", price),
			Currency:      "usd",
			PlanID:        slug,
			OriginalPrice: price,
			USDPrice:      price,
			Region:        "Global list price",
			SourceURL:     sourceURL,
		})
	}

	if len(plans) != len(allowedSlugs) {
		return nil, fmt.Errorf("expected %d Basic Droplet pricing rows, got %d", len(allowedSlugs), len(plans))
	}

	return plans, nil
}

func digitalOceanMemoryGB(memoryRe *regexp.Regexp, value string) (string, error) {
	match := memoryRe.FindStringSubmatch(value)
	if len(match) != 3 {
		return "", fmt.Errorf("memory value %q not recognized", value)
	}

	amount, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(match[2], "MiB") {
		amount = amount / 1024.0
	}

	return strconv.FormatFloat(amount, 'f', -1, 64), nil
}
