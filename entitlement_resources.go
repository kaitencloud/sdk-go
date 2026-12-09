// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"context"
	"fmt"
)

// An entitlement whose limit applies per resource (EntitlementLimitScopeResource) keeps
// one counter per resource of an instance -- a workspace, a project, a repository --
// each measured against the entitlement's limit. Its usage is reported with
// UsageReportInput.ResourceKey; the methods below read and forget those counters. On an
// entitlement whose limit applies per instance they answer a 422 that errors.Is matches
// with ErrNotPerResource, and a malformed resource key is refused before any request
// with ErrInvalidResourceKey.

// GetEntitlementResourceUsage returns one resource's usage of the entitlement identified
// by entitlementSlug on the instance identified by instanceSlug: the usage's value is the
// resource's counter in its current window, its limit the entitlement's, and its
// ResourceKey names the resource. A resource nothing was reported for reads 0, so the
// check before creating one works. The entitlement must be granted to the instance, as
// for GetEntitlementUsageMetric, which reads the entitlement's own usage: its highest
// counter.
func (s *Instances) GetEntitlementResourceUsage(ctx context.Context, instanceSlug, entitlementSlug, resourceKey string) (EntitlementUsage, error) {
	var zero EntitlementUsage
	if err := checkResourceKey(resourceKey); err != nil {
		return zero, err
	}

	resp, err := s.client.raw.GetEntitlementResourceUsageMetricsWithResponse(ctx, instanceSlug, entitlementSlug, resourceKey)
	if err != nil {
		return zero, fmt.Errorf("get entitlement resource usage: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// ListEntitlementResourcesPage returns one page of what ListEntitlementResources
// returns: pass the page's NextCursor as params.Cursor for the next one.
func (s *Instances) ListEntitlementResourcesPage(ctx context.Context, instanceSlug, entitlementSlug string, params *ListEntitlementResourcesParams) (PageEntitlementResource, error) {
	resp, err := s.client.raw.ListEntitlementResourcesWithResponse(ctx, instanceSlug, entitlementSlug, params)
	if err != nil {
		var zero PageEntitlementResource
		return zero, fmt.Errorf("list entitlement resources: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// ListEntitlementResources returns every resource that holds a counter of the
// entitlement identified by entitlementSlug on the instance identified by
// instanceSlug, in resource key order (bytewise), each with its counter in its current
// window. It walks every page. A resource deleted, or that no report created, is not
// listed. The limit every counter is measured against is the entitlement's own, which
// GetEntitlementUsageMetric reads with how many resources there are and how many have
// reached it. The entitlement need not be granted to the instance any more: resources
// outlive a License change.
func (s *Instances) ListEntitlementResources(ctx context.Context, instanceSlug, entitlementSlug string) ([]EntitlementResource, error) {
	limit := int32(maxPageLimit)
	params := ListEntitlementResourcesParams{Limit: &limit}

	resources := []EntitlementResource{}
	for {
		page, err := s.ListEntitlementResourcesPage(ctx, instanceSlug, entitlementSlug, &params)
		if err != nil {
			return nil, err
		}
		resources = append(resources, page.Items...)
		if !page.HasMore {
			return resources, nil
		}

		var current string
		if params.Cursor != nil {
			current = *params.Cursor
		}
		next, err := advanceCursor(page.NextCursor, current, listPath("instances", instanceSlug, "entitlements", entitlementSlug, "resources"))
		if err != nil {
			return nil, err
		}
		params.Cursor = &next
	}
}

// DeleteEntitlementResource forgets the counter of one resource of the entitlement
// identified by entitlementSlug on the instance identified by instanceSlug, once the
// object it counted for is gone from the vendor's product: the resource no longer
// counts toward the number of resources the instance may hold, and the entitlement's
// usage becomes the highest counter among those left. Its past reports stay in the
// usage history. It succeeds whether or not the resource held a counter, so deleting
// twice is safe; only a deletion that forgot a counter publishes the
// INSTANCE_ENTITLEMENT_RESOURCE_DELETED event. A later report for the same key starts
// a new counter at zero.
func (s *Instances) DeleteEntitlementResource(ctx context.Context, instanceSlug, entitlementSlug, resourceKey string) error {
	if err := checkResourceKey(resourceKey); err != nil {
		return err
	}

	resp, err := s.client.raw.DeleteEntitlementResourceWithResponse(ctx, instanceSlug, entitlementSlug, resourceKey)
	if err != nil {
		return fmt.Errorf("delete entitlement resource: %w", err)
	}

	return expectNoContent(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500))
}
