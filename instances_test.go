// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import (
	"errors"
	"net/http"
	"testing"
	"time"
)

// TestUpdateRendersTheSlugOnlyWhenSet pins both halves of the optional rename.
//
// PUT /instances/{instanceSlug} takes slug as an ordinary optional field, so the omitted
// half carries as much weight as the sent one: absence is the only way the body can say
// "keep the current slug", and a key rendered from an unset field would ask every update
// that never mentioned a slug to rename its instance to the empty string. Whole bodies are
// compared rather than key sets, because "unchanged for callers who set no slug" is a claim
// about the bytes on the wire.
func TestUpdateRendersTheSlugOnlyWhenSet(t *testing.T) {
	t.Parallel()

	start := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2028, time.January, 1, 0, 0, 0, 0, time.UTC)
	renamed := "renamed"

	unchanged := InstanceInput{
		Name:             "pinned",
		Description:      "d",
		CustomerID:       "cus_1",
		LicenseID:        "lic_1",
		StartLicenseDate: start,
		EndLicenseDate:   end,
	}

	renaming := unchanged
	renaming.Slug = &renamed

	tests := []struct {
		name     string
		input    InstanceInput
		expected string
	}{
		{
			name:     "slug set renames the instance",
			input:    renaming,
			expected: `{"name":"pinned","description":"d","customerId":"cus_1","licenseId":"lic_1","metadata":null,"startLicenseDate":"2027-01-01T00:00:00Z","endLicenseDate":"2028-01-01T00:00:00Z","slug":"renamed"}`,
		},
		{
			name:     "slug unset keeps the current one",
			input:    unchanged,
			expected: `{"name":"pinned","description":"d","customerId":"cus_1","licenseId":"lic_1","metadata":null,"startLicenseDate":"2027-01-01T00:00:00Z","endLicenseDate":"2028-01-01T00:00:00Z"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client, sent := givenClient(t, respondNoContent())

			if err := client.Instances.Update(t.Context(), "instance-slug", test.input); err != nil {
				t.Fatalf("Update() error = %v", err)
			}

			if got := string(sent.only(t).body); got != test.expected {
				t.Errorf("request body = %s, want %s", got, test.expected)
			}
		})
	}
}

func TestReportUsageOnConflictPreservesSentinelAndAPIError(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, respondJSON(http.StatusConflict, `{"title":"Conflict","detail":"threshold reached"}`))

	err := client.Instances.ReportUsage(t.Context(), "instance-slug", "entitlement-slug", 1)
	if err == nil {
		t.Fatal("ReportUsage() error = nil, want an error")
	}

	// Both, not either: a caller decides what to do from the sentinel and reports what
	// happened from the problem details, and the wrapping has to keep serving both.
	if !errors.Is(err, ErrThresholdExceeded) {
		t.Errorf("errors.Is(err, ErrThresholdExceeded) = false for %v", err)
	}

	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("errors.As(err, *Error) = false for %T: %v", err, err)
	}

	if apiErr.StatusCode != http.StatusConflict {
		t.Errorf("StatusCode = %d, want %d", apiErr.StatusCode, http.StatusConflict)
	}

	if apiErr.Problem == nil || stringValue(apiErr.Problem.Detail) != "threshold reached" {
		t.Errorf("problem details lost: %+v", apiErr.Problem)
	}
}

// Only a 409 means "the limit stopped this". Tagging any other failure with
// ErrThresholdExceeded would have a caller report a quota problem for what is really an
// expired credential or an outage.
func TestReportUsageLeavesNonConflictFailuresUntagged(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, respondJSON(http.StatusInternalServerError, `{"title":"Internal Server Error"}`))

	err := client.Instances.ReportUsage(t.Context(), "instance-slug", "entitlement-slug", 1)
	if err == nil {
		t.Fatal("ReportUsage() error = nil, want an error")
	}

	if errors.Is(err, ErrThresholdExceeded) {
		t.Errorf("a 500 was reported as %v, want it untagged", ErrThresholdExceeded)
	}

	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("errors.As(err, *Error) = false for %T: %v", err, err)
	}

	if apiErr.StatusCode != http.StatusInternalServerError {
		t.Errorf("StatusCode = %d, want %d", apiErr.StatusCode, http.StatusInternalServerError)
	}
}

// TestPatchMetadataSendsOnlyTheKeysItNames pins the bytes PATCH /instances/{instanceSlug}
// receives. The endpoint merges at the first level, so the body is the whole contract:
// a key sent is set, a key sent as null is removed, and a key not sent is kept. A nil
// value dropped on the way would turn a removal into nothing, and a status or
// lifecycleStage rendered from their zero values would overwrite what the instance has.
func TestPatchMetadataSendsOnlyTheKeysItNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		metadata map[string]any
		expected string
	}{
		{
			name:     "a key set",
			metadata: map[string]any{"region": "eu"},
			expected: `{"metadata":{"region":"eu"}}`,
		},
		{
			name:     "a list replaced whole",
			metadata: map[string]any{"tags": []string{"a", "b"}},
			expected: `{"metadata":{"tags":["a","b"]}}`,
		},
		{
			name:     "a key removed is sent as null",
			metadata: map[string]any{"region": nil},
			expected: `{"metadata":{"region":null}}`,
		},
		{
			name:     "a nil slice is sent as null too, and removes the key",
			metadata: map[string]any{"tags": []string(nil)},
			expected: `{"metadata":{"tags":null}}`,
		},
		{
			name:     "an empty list is sent as a list",
			metadata: map[string]any{"tags": []string{}},
			expected: `{"metadata":{"tags":[]}}`,
		},
		{
			name:     "a key set and another removed",
			metadata: map[string]any{"region": "eu", "legacy": nil},
			expected: `{"metadata":{"legacy":null,"region":"eu"}}`,
		},
		{
			name:     "a nil map sends no metadata",
			metadata: nil,
			expected: `{}`,
		},
		{
			name:     "an empty map sends no metadata",
			metadata: map[string]any{},
			expected: `{}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			client, sent := givenClient(t, respondNoContent())

			if err := client.Instances.PatchMetadata(t.Context(), "instance-slug", test.metadata); err != nil {
				t.Fatalf("PatchMetadata() error = %v", err)
			}

			req := sent.only(t)
			if req.method != http.MethodPatch || req.path != "/api/instances/instance-slug" {
				t.Errorf("request = %s %s, want PATCH /api/instances/instance-slug", req.method, req.path)
			}

			if got := string(req.body); got != test.expected {
				t.Errorf("request body = %s, want %s", got, test.expected)
			}
		})
	}
}

// The SDK encodes a copy of the patch, as it does for every metadata it sends: the
// caller's map, its nil values included, is the same after the call.
func TestPatchMetadataLeavesTheCallersMapAlone(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, respondNoContent())
	metadata := map[string]any{"region": "eu", "legacy": nil}

	if err := client.Instances.PatchMetadata(t.Context(), "instance-slug", metadata); err != nil {
		t.Fatalf("PatchMetadata() error = %v", err)
	}

	if len(metadata) != 2 || metadata["region"] != "eu" {
		t.Errorf("metadata = %v, want it unchanged", metadata)
	}
	if value, ok := metadata["legacy"]; !ok || value != nil {
		t.Errorf("metadata[legacy] = %v, %t, want nil, true", value, ok)
	}
}

// A declared metadata field validates the merged result, as on Update, and its refusal
// reaches the caller as every other refusal does: an *Error with the code to branch on.
func TestPatchMetadataRefusedByADeclaredFieldReturnsItsCode(t *testing.T) {
	t.Parallel()

	client, _ := givenClient(t, respondJSON(http.StatusUnprocessableEntity,
		`{"title":"Unprocessable Entity","status":422,"code":"MetadataValidation.Failed","detail":"metadata.regions: items must be unique"}`))

	err := client.Instances.PatchMetadata(t.Context(), "instance-slug", map[string]any{"regions": []string{"eu", "eu"}})
	if err == nil {
		t.Fatal("PatchMetadata() error = nil, want an error")
	}

	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("errors.As(err, *Error) = false for %T: %v", err, err)
	}

	if apiErr.StatusCode != http.StatusUnprocessableEntity || apiErr.Code != "MetadataValidation.Failed" {
		t.Errorf("StatusCode, Code = %d, %q, want %d, %q", apiErr.StatusCode, apiErr.Code, http.StatusUnprocessableEntity, "MetadataValidation.Failed")
	}

	if apiErr.Problem == nil || stringValue(apiErr.Problem.Detail) != "metadata.regions: items must be unique" {
		t.Errorf("problem details lost: %+v", apiErr.Problem)
	}
}
