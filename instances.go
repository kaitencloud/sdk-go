// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// List returns all instances, optionally including deleted ones per options.
func (s *Instances) List(ctx context.Context, options *InstancesListOptions) ([]Instance, error) {
	query := url.Values{}
	if options != nil && options.IncludeDeleted {
		query.Set("include_deleted", "true")
	}

	return listAll[Instance](ctx, s.client.list, listPath("instances"), query)
}

// Get returns the instance identified by instanceSlug.
func (s *Instances) Get(ctx context.Context, instanceSlug string) (Instance, error) {
	resp, err := s.client.raw.GetInstanceWithResponse(ctx, instanceSlug)
	if err != nil {
		var zero Instance
		return zero, fmt.Errorf("get instance: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// Create creates a new instance.
func (s *Instances) Create(ctx context.Context, input InstanceInput) (Instance, error) {
	body, err := jsonBody(input.createPayload())
	if err != nil {
		var zero Instance
		return zero, fmt.Errorf("encode instance request: %w", err)
	}

	resp, err := s.client.raw.CreateInstanceWithBodyWithResponse(ctx, contentTypeJSON, body)
	if err != nil {
		var zero Instance
		return zero, fmt.Errorf("create instance: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500, resp.ApplicationproblemJSON503), resp.JSON201)
}

// Update updates the instance identified by instanceSlug.
func (s *Instances) Update(ctx context.Context, instanceSlug string, input InstanceInput) error {
	body, err := jsonBody(input.updatePayload())
	if err != nil {
		return fmt.Errorf("encode instance request: %w", err)
	}

	resp, err := s.client.raw.UpdateInstanceWithBodyWithResponse(ctx, instanceSlug, contentTypeJSON, body)
	if err != nil {
		return fmt.Errorf("update instance: %w", err)
	}

	return expectNoContent(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500))
}

// UpdateStatus sets the health status of the instance identified by instanceSlug.
func (s *Instances) UpdateStatus(ctx context.Context, instanceSlug string, status InstanceStatus) error {
	body, err := jsonBody(instancePatchPayload{Status: &status})
	if err != nil {
		return fmt.Errorf("encode instance patch request: %w", err)
	}

	resp, err := s.client.raw.PatchInstanceWithBodyWithResponse(ctx, instanceSlug, contentTypeJSON, body)
	if err != nil {
		return fmt.Errorf("update instance status: %w", err)
	}

	return expectNoContent(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500))
}

// UpdateLifecycleStage sets the lifecycle stage of the instance identified by instanceSlug.
func (s *Instances) UpdateLifecycleStage(ctx context.Context, instanceSlug string, lifecycleStage string) error {
	body, err := jsonBody(instancePatchPayload{LifecycleStage: &lifecycleStage})
	if err != nil {
		return fmt.Errorf("encode instance patch request: %w", err)
	}

	resp, err := s.client.raw.PatchInstanceWithBodyWithResponse(ctx, instanceSlug, contentTypeJSON, body)
	if err != nil {
		return fmt.Errorf("update instance lifecycle stage: %w", err)
	}

	return expectNoContent(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500))
}

// PatchMetadata changes individual metadata keys of the instance identified by
// instanceSlug, without reading the instance first. Each key in metadata is set, its
// value replacing the stored one whole (lists and objects included); keys metadata does
// not name are kept. A key whose value encodes as JSON null is removed: nil, and also a
// nil slice, map or pointer, so send []string{} to store an empty list. Update, by
// contrast, replaces the whole metadata object, so changing one key through it means a
// Get first, and a concurrent change to another key is lost. A nil or empty metadata
// sends no metadata key and changes nothing.
//
// The merged result is validated as Update validates it: a declared metadata field that
// refuses it is a 422 whose *Error carries the code MetadataValidation.Failed, and
// nothing of the patch is written. It needs Kaiten 26.11.4 or later; an older Kaiten
// does not accept metadata on this operation and refuses the key with a 422 of its own.
func (s *Instances) PatchMetadata(ctx context.Context, instanceSlug string, metadata map[string]any) error {
	body, err := jsonBody(instancePatchPayload{Metadata: cloneMap(metadata)})
	if err != nil {
		return fmt.Errorf("encode instance patch request: %w", err)
	}

	resp, err := s.client.raw.PatchInstanceWithBodyWithResponse(ctx, instanceSlug, contentTypeJSON, body)
	if err != nil {
		return fmt.Errorf("patch instance metadata: %w", err)
	}

	return expectNoContent(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500))
}

// Delete deletes the instance identified by instanceSlug.
func (s *Instances) Delete(ctx context.Context, instanceSlug string) error {
	resp, err := s.client.raw.DeleteInstanceWithResponse(ctx, instanceSlug)
	if err != nil {
		return fmt.Errorf("delete instance: %w", err)
	}

	return expectNoContent(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON409, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500))
}

// ListAuditTrails returns the audit trail entries for the instance identified by instanceSlug.
func (s *Instances) ListAuditTrails(ctx context.Context, instanceSlug string, options *AuditTrailsOptions) ([]AuditTrail, error) {
	query := url.Values{}
	var limit int32
	if options != nil {
		if options.EventName != "" {
			query.Set("event_name", options.EventName)
		}
		if after := timeStringPtr(options.After); after != nil {
			query.Set("after", *after)
		}
		if before := timeStringPtr(options.Before); before != nil {
			query.Set("before", *before)
		}
		if options.Limit != nil {
			limit = *options.Limit
		}
	}

	return listAtMost[AuditTrail](ctx, s.client.list, listPath("instances", instanceSlug, "audit-trails"), query, limit)
}

// ListEntitlementUsageMetrics returns usage metrics for all entitlements of the instance identified by instanceSlug.
func (s *Instances) ListEntitlementUsageMetrics(ctx context.Context, instanceSlug string) ([]EntitlementUsage, error) {
	resp, err := s.client.raw.GetEntitlementsUsageMetricsWithResponse(ctx, instanceSlug)
	if err != nil {
		return nil, fmt.Errorf("list entitlement usage metrics: %w", err)
	}

	return expectSlice(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// GetEntitlementUsageMetric returns the usage metric for the entitlement identified by entitlementSlug on the instance identified by instanceSlug.
func (s *Instances) GetEntitlementUsageMetric(ctx context.Context, instanceSlug, entitlementSlug string) (EntitlementUsage, error) {
	resp, err := s.client.raw.GetEntitlementUsageMetricsWithResponse(ctx, instanceSlug, entitlementSlug)
	if err != nil {
		var zero EntitlementUsage
		return zero, fmt.Errorf("get entitlement usage metric: %w", err)
	}

	return expectJSON(newAPIResponse(resp, resp.Body, resp.ApplicationproblemJSON400, resp.ApplicationproblemJSON401, resp.ApplicationproblemJSON403, resp.ApplicationproblemJSON404, resp.ApplicationproblemJSON422, resp.ApplicationproblemJSON500), resp.JSON200)
}

// ReportEntitlementUsageMetric reports usage of the entitlement identified by entitlementSlug for the
// instance identified by instanceSlug, and returns the resulting usage. It is ReportEntitlementUsage
// without what Kaiten said about the report: whether it was a replay, and whether its metadata was kept.
func (s *Instances) ReportEntitlementUsageMetric(ctx context.Context, instanceSlug, entitlementSlug string, input UsageReportInput) (EntitlementUsage, error) {
	result, err := s.ReportEntitlementUsage(ctx, instanceSlug, entitlementSlug, input)
	return result.Usage, err
}

// ReportUsage reports an incremental usage delta for the entitlement identified by entitlementSlug
// on the instance identified by instanceSlug, returning ErrThresholdExceeded if the limit is reached.
func (s *Instances) ReportUsage(ctx context.Context, instanceSlug, entitlementSlug string, value float64) error {
	_, err := s.ReportEntitlementUsageMetric(ctx, instanceSlug, entitlementSlug, UsageReportInput{
		Value:    value,
		Behavior: Append,
	})
	if err == nil {
		return nil
	}

	if errors.Is(err, ErrThresholdExceeded) || errors.Is(err, ErrTransactionIDReused) {
		return err
	}

	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusConflict {
		// A conflict without the code that names it: the only conflict a report
		// without a key can meet is the limit. Wrap both so callers keep the
		// sentinel and the problem details: errors.Is finds ErrThresholdExceeded
		// and errors.As still reaches the *Error, as everywhere else.
		return fmt.Errorf("report usage failed: %w: %w", ErrThresholdExceeded, apiErr)
	}

	return err
}
