// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestGetEntitlementResourceUsageReadsOneResource(t *testing.T) {
	t.Parallel()

	client, sent := givenClient(t, respondJSON(http.StatusOK, resourceUsage))
	usage, err := client.Instances.GetEntitlementResourceUsage(t.Context(), "acme-prod", "seats-per-workspace", "workspace:42")
	if err != nil {
		t.Fatalf("GetEntitlementResourceUsage() error = %v", err)
	}

	req := sent.only(t)
	if req.method != http.MethodGet || req.path != "/api/instances/acme-prod/entitlements/seats-per-workspace/resources/workspace:42/usage" {
		t.Errorf("request = %s %s", req.method, req.path)
	}
	value, err := usage.Value.AsNumberEntitlementValue()
	if err != nil || value.Value != 3 || stringValue(usage.ResourceKey) != "workspace:42" {
		t.Errorf("usage = %+v (%v), want the resource's counter of 3", usage, err)
	}
}

// TestEntitlementUsageCarriesItsResourcesAndSources decodes the two details 26.12.0
// added to an entitlement's usage: the summary of a per-resource entitlement's
// resources, and the breakdown of a combined entitlement by source.
func TestEntitlementUsageCarriesItsResourcesAndSources(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, respondJSON(http.StatusOK, `[`+
		`{"entitlementId":"e1","entitlementSlug":"seats-per-workspace","licenseId":"l","licenseSlug":"pro","source":"license","value":{"type":"number","value":8},"resources":{"count":6,"atLimit":2}},`+
		`{"entitlementId":"e2","entitlementSlug":"research-credits","licenseId":"l","licenseSlug":"pro","source":"license","value":{"type":"number","value":420},`+
		`"sources":[{"entitlementSlug":"scrape-credits","weight":"0.4","usage":300,"limit":1000},{"entitlementSlug":"crawl-credits","weight":"1","usage":300,"limit":-1}]}]`))

	usages, err := client.Instances.ListEntitlementUsageMetrics(t.Context(), "acme-prod")
	if err != nil {
		t.Fatalf("ListEntitlementUsageMetrics() error = %v", err)
	}
	if len(usages) != 2 {
		t.Fatalf("usages = %d, want 2", len(usages))
	}
	if resources := usages[0].Resources; resources == nil || resources.Count != 6 || resources.AtLimit != 2 {
		t.Errorf("Resources = %+v, want 6 resources, 2 at the limit", resources)
	}
	sources := usages[1].Sources
	if sources == nil || len(*sources) != 2 {
		t.Fatalf("Sources = %v, want two", sources)
	}
	if first := (*sources)[0]; first.EntitlementSlug != "scrape-credits" || first.Weight != "0.4" || first.Usage != 300 || first.Limit != 1000 {
		t.Errorf("Sources[0] = %+v", first)
	}
	if usages[0].Sources != nil || usages[1].Resources != nil {
		t.Errorf("a detail leaked onto the other entitlement: %+v", usages)
	}
}

func TestListEntitlementResourcesWalksEveryPage(t *testing.T) {
	t.Parallel()

	page := func(keys []string, next string) string {
		items := ""
		for i, key := range keys {
			if i > 0 {
				items += ","
			}
			items += fmt.Sprintf(`{"resourceKey":%q,"value":{"type":"number","value":%d}}`, key, i+1)
		}
		if next == "" {
			return fmt.Sprintf(`{"items":[%s],"hasMore":false}`, items)
		}
		return fmt.Sprintf(`{"items":[%s],"hasMore":true,"nextCursor":%q}`, items, next)
	}

	client, sent := givenClient(t, respondInTurn(
		respondJSON(http.StatusOK, page([]string{"workspace:1", "workspace:2"}, "c2")),
		respondJSON(http.StatusOK, page([]string{"workspace:3"}, "")),
	))

	resources, err := client.Instances.ListEntitlementResources(t.Context(), "acme-prod", "seats-per-workspace")
	if err != nil {
		t.Fatalf("ListEntitlementResources() error = %v", err)
	}
	if len(resources) != 3 || resources[2].ResourceKey != "workspace:3" {
		t.Fatalf("resources = %+v, want three", resources)
	}

	first, second := sent.at(t, 0), sent.at(t, 1)
	if first.path != "/api/instances/acme-prod/entitlements/seats-per-workspace/resources" {
		t.Errorf("path = %s", first.path)
	}
	if first.query.Get("limit") != "200" || first.query.Has("cursor") || second.query.Get("cursor") != "c2" {
		t.Errorf("queries = %v then %v, want 200 rows, then the cursor c2", first.query, second.query)
	}

	// A page that claims more without a new cursor would loop: it is an error.
	stuck, _ := givenClient(t, respondJSON(http.StatusOK, `{"items":[],"hasMore":true}`))
	if _, err := stuck.Instances.ListEntitlementResources(t.Context(), "acme-prod", "seats-per-workspace"); err == nil {
		t.Error("ListEntitlementResources() error = nil, want one for a page with no next cursor")
	}

	empty, _ := givenClient(t, respondJSON(http.StatusOK, `{"items":[],"hasMore":false}`))
	resources, err = empty.Instances.ListEntitlementResources(t.Context(), "acme-prod", "seats-per-workspace")
	if err != nil || resources == nil || len(resources) != 0 {
		t.Errorf("empty: resources = %v, error = %v, want an empty slice", resources, err)
	}
}

func TestListEntitlementResourcesPageSendsItsParams(t *testing.T) {
	t.Parallel()

	client, sent := givenClient(t, respondJSON(http.StatusOK, `{"items":[],"hasMore":false}`))
	cursor, limit := "c2", int32(10)
	if _, err := client.Instances.ListEntitlementResourcesPage(t.Context(), "acme-prod", "seats-per-workspace", &ListEntitlementResourcesParams{Cursor: &cursor, Limit: &limit}); err != nil {
		t.Fatalf("ListEntitlementResourcesPage() error = %v", err)
	}
	if query := sent.only(t).query; query.Get("cursor") != "c2" || query.Get("limit") != "10" {
		t.Errorf("query = %v", query)
	}
}

func TestDeleteEntitlementResourceSendsABodilessDelete(t *testing.T) {
	t.Parallel()

	client, sent := givenClient(t, respondNoContent())
	if err := client.Instances.DeleteEntitlementResource(t.Context(), "acme-prod", "seats-per-workspace", "workspace:42"); err != nil {
		t.Fatalf("DeleteEntitlementResource() error = %v", err)
	}
	req := sent.only(t)
	if req.method != http.MethodDelete || req.path != "/api/instances/acme-prod/entitlements/seats-per-workspace/resources/workspace:42" || len(req.body) != 0 {
		t.Errorf("request = %s %s %q", req.method, req.path, req.body)
	}
}

// TestResourceOperationsNameTheirRefusals: a resource key Kaiten would refuse never
// leaves the process, and an entitlement that counts per instance is matched by
// ErrNotPerResource on all three operations.
func TestResourceOperationsNameTheirRefusals(t *testing.T) {
	t.Parallel()

	operations := map[string]func(*Client, string) error{
		"GetEntitlementResourceUsage": func(c *Client, key string) error {
			_, err := c.Instances.GetEntitlementResourceUsage(t.Context(), "acme-prod", "seats", key)
			return err
		},
		"ListEntitlementResources": func(c *Client, _ string) error {
			_, err := c.Instances.ListEntitlementResources(t.Context(), "acme-prod", "seats")
			return err
		},
		"DeleteEntitlementResource": func(c *Client, key string) error {
			return c.Instances.DeleteEntitlementResource(t.Context(), "acme-prod", "seats", key)
		},
	}

	for name, call := range operations {
		code := name + ".NotPerResource"
		client, _ := givenClient(t, respondJSON(http.StatusUnprocessableEntity, problem(http.StatusUnprocessableEntity, code)))
		err := call(client, "workspace:42")
		var apiErr *Error
		if !errors.Is(err, ErrNotPerResource) || !errors.As(err, &apiErr) || apiErr.Code != code {
			t.Errorf("%s: error = %v, want ErrNotPerResource and the *Error", name, err)
		}

		if name == "ListEntitlementResources" {
			continue
		}
		for _, key := range []string{"", ".", "..", "a/b"} {
			client, sent := givenClient(t, respondNoContent())
			if err := call(client, key); !errors.Is(err, ErrInvalidResourceKey) || sent.count() != 0 {
				t.Errorf("%s(%q): error = %v, requests = %d, want ErrInvalidResourceKey before any request", name, key, err, sent.count())
			}
		}
	}
}
