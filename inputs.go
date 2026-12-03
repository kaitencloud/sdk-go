// Copyright 2026 KAITEN INC
// SPDX-License-Identifier: Apache-2.0

package sdk

import "time"

// InstancesListOptions configures Instances.List.
type InstancesListOptions struct {
	// IncludeDeleted is sent as include_deleted, which the Core API no longer
	// declares: GET /instances now takes only cursor and limit, and huma
	// ignores a query parameter it has no field for. So this currently
	// changes nothing -- soft-deleted instances are excluded either way. Kept
	// and still sent rather than removed, because the alternative is a
	// breaking change to every caller for a field that costs nothing, and
	// re-adding the parameter to Core would make it work again untouched.
	IncludeDeleted bool
}

// includeVersions is the only value the family endpoint's include list accepts
// today. Named here so the wire value appears once, rather than at the call
// site and again in whatever test asserts it.
const includeVersions = "versions"

// LicenseFamilyOptions configures LicenseFamilies.Get. Nil, or a zero value,
// asks for the version the family currently serves.
type LicenseFamilyOptions struct {
	// Version resolves one version by number instead of the current one. The
	// version comes back whatever its lifecycle state, archived included --
	// addressing a version explicitly is how a caller reaches history.
	Version *int32

	// IncludeVersions fills LicenseFamilyView.Versions with every version of
	// the family, oldest first. Off by default: it is the lifecycle view, not
	// what a catalogue needs to render one product.
	IncludeVersions bool
}

// AuditTrailsOptions configures Instances.ListAuditTrails.
type AuditTrailsOptions struct {
	EventName string
	After     *time.Time
	Before    *time.Time

	// Limit caps how many entries are returned. Audit trails are the one list
	// in this package that takes a ceiling: the collection grows without
	// bound, so a caller's ceiling is honoured as one. Nil or zero sets none,
	// and the whole trail is then walked, like every other list.
	Limit *int32

	// Offset is dead and never sent. Audit trails moved from offset/limit to
	// cursor pagination, so the Core API no longer declares this parameter and
	// would ignore it -- an offset that used to skip entries now returns the newest
	// ones. Left in place so callers still compile. Use Limit instead: it
	// walks as many pages as it takes to reach the count asked for, which
	// covers what offset was reached for in practice, and only resuming from
	// where a previous call stopped is no longer expressible.
	//
	// Deprecated: Offset has no effect. Use Limit.
	Offset *int32
}

// ComponentInput is the input for creating or updating a component.
//
// PreviousComponentID names the component this one is the next version of, and is
// create-only. Update never sends it: the link is set once, at creation, and the API
// refuses an update that carries one, whatever its value, with a 422,
// UpdateComponent.PreviousComponentNotSettable.
type ComponentInput struct {
	Name                string
	Version             string
	Description         *string
	PreviousComponentID *string
	Slug                *string
}

// CustomerInput is the input for creating or updating a customer.
type CustomerInput struct {
	Name               string
	ExternalCustomerID *string

	// Slug is generated when nil on create. Update sends it for the API to check: the
	// current slug is accepted, and any other is refused with a 422,
	// UpdateCustomer.SlugNotRenameable.
	Slug *string
}

// DeploymentZoneInput is the input for creating or updating a deployment zone.
type DeploymentZoneInput struct {
	Name        string
	Type        string
	Description string
	Metadata    map[string]any
	ReleaseID   *string

	// Slug is generated when nil on create. Update sends it for the API to check: the
	// current slug is accepted, and any other is refused with a 422,
	// UpdateDeploymentZone.SlugNotRenameable.
	Slug *string
}

// EnsureOrganizationInput is the input for ensuring a platform organization exists.
type EnsureOrganizationInput struct {
	// ExternalID is the identity provider's id for the organization (e.g. "org_2abcDEF").
	// The organization's own id is derived from it, so this value is the identity.
	ExternalID string

	// Name is applied only when this call creates the organization; it never renames an
	// existing one. Omitted, a new organization is named after its external id.
	Name *string
}

// EntitlementGroupInput is the input for creating or updating an entitlement group.
type EntitlementGroupInput struct {
	Name        string
	Description *string

	// Slug is generated when nil on create. Update sends it for the API to check: the
	// current slug is accepted, and any other is refused with a 422,
	// UpdateEntitlementGroup.SlugNotRenameable.
	Slug *string
}

// EntitlementInput is the input for creating or updating an entitlement.
//
// The presentation fields -- Icon, the unit labels, UserFacing and DisplayOrder -- are
// what customer-facing components render: a pricing table shows the user-facing
// entitlements in DisplayOrder with their unit labels, and hides the rest. They are
// optional because most entitlements are internal counters that should stay hidden, which
// is exactly what leaving them nil produces.
//
// The API validates the unit labels as an all-or-none pair, so set both or neither.
//
// Update replaces the entitlement rather than patching it. The API resets an optional
// field the body leaves out instead of keeping the stored value, so an update built from
// scratch clears Description, Icon, the unit labels, UserFacing, DisplayOrder and
// WarningThresholdPercent -- and an update of a periodic entitlement that does not carry
// its ResetPeriod and ResetAnchor back is refused. Read the entitlement first and carry
// back what should stay: an Entitlement's fields have the same types as these. GroupSlugs
// is the exception, where nil leaves the groups as they are.
type EntitlementInput struct {
	Name              string
	Description       *string
	Type              *EntitlementType
	AggregationMethod *EntitlementAggregationMethod
	GroupSlugs        []string

	// Slug is generated when nil on create. Update sends it for the API to check: the
	// current slug is accepted, and any other is refused with a 422,
	// UpdateEntitlement.SlugNotRenameable.
	Slug *string

	// Icon is a provider-namespaced token such as "lucide:rocket", deliberately not tied
	// to any one icon library.
	Icon *string

	// UnitSingular and UnitPlural label the base unit a NUMBER entitlement is measured in
	// ("seat" / "seats"). Both or neither.
	UnitSingular *string
	UnitPlural   *string

	// SaleUnitSingular, SaleUnitPlural and SaleUnitFactor name the unit the entitlement
	// is sold in when it differs from the base unit: a "pack" of SaleUnitFactor seats.
	// All three or none, and only together with UnitSingular and UnitPlural -- anything
	// else is a 400, <Operation>.InvalidUnitsConfiguration.
	SaleUnitSingular *string
	SaleUnitPlural   *string
	SaleUnitFactor   *float64

	// UserFacing exposes the entitlement in customer-facing components. Defaults to false
	// server-side, which keeps raw counters out of a pricing page.
	UserFacing *bool

	// DisplayOrder sorts the entitlement within customer-facing components, ascending.
	DisplayOrder *int32

	// ResetPeriod makes a NUMBER entitlement periodic: its usage starts again from zero
	// every period, and a grant's value caps the usage of the current window rather than
	// a lifetime total. Nil keeps a lifetime counter. Only NUMBER and NUMBER_AI_CREDIT
	// entitlements take one, and not with the LATEST aggregation method, whose reports
	// already state a current count -- either is a 400,
	// <Operation>.InvalidResetConfiguration.
	//
	// It is a one-way door. Once an entitlement has a period, every Update has to carry
	// it back: nil, or a different period, is a 400, UpdateEntitlement.ImmutableResetPeriod,
	// because the API reads an omitted period as an attempt to remove it. An Update may
	// still give a period to an entitlement that has none, once.
	ResetPeriod *EntitlementResetPeriod

	// ResetAnchor is what the windows align on. It goes with ResetPeriod -- sent without
	// one it is a 400 -- and nil with a ResetPeriod is EntitlementResetAnchorCalendar.
	// Once set it is immutable the same way, refused with
	// UpdateEntitlement.ImmutableResetAnchor.
	ResetAnchor *EntitlementResetAnchor

	// WarningThresholdPercent is the share of a grant's value, from 0 to 100, at which
	// usage raises an early warning -- the INSTANCE_ENTITLEMENT_USAGE_WARNING_THRESHOLD_REACHED
	// event -- before it reaches the cap. Zero, the server's default, disables it. NUMBER
	// and NUMBER_AI_CREDIT only: on another type it is a 400,
	// <Operation>.InvalidEnforcementPolicyConfiguration. Update resets it like any
	// optional field, so nil there turns the warning off.
	WarningThresholdPercent *int32
}

// FeatureInput is the input for creating or updating a Feature.
//
// Update replaces the Feature rather than patching it: a Description, Target or Tags
// left nil is removed, not kept, and the API records a removed target in the Feature's
// history. Read the Feature with Features.Get and carry back what should stay: a
// Feature's Target and Stage have the types these do, and its Tags are a *[]string.
type FeatureInput struct {
	// Slug identifies the Feature: unique in the organization, chosen on create and
	// never changed. Create requires it -- the API generates none. Update sends it for
	// the API to check against the path, and sends the path's slug when it is empty:
	// the current slug is accepted, and any other is refused with a 422,
	// UpdateFeature.ImmutableSlug.
	Slug string

	// Name is what a person recognises the Feature by, 1 to 100 characters.
	Name string

	// Description says what the Feature does, at most 2000 characters. Nil sets none
	// on create and removes it on update.
	Description *string

	// Stage is the stage a Feature is created at; nil is FeatureStagePlanned, and any
	// of the six is accepted. It is create-only: afterwards the stage moves through
	// Features.ChangeStage, which records each move. Update sends it only when it is
	// set, for the API to check: the stored stage is accepted, so a Feature read back
	// can be written back, and any other is refused with a 422,
	// UpdateFeature.StageNotSettable.
	Stage *FeatureStage

	// Target is the stage the Feature aims at next and when. Nil sets none on create
	// and removes the target on update. Reaching the stage does not clear it.
	Target *FeatureTarget

	// Tags are flat labels: at most 20, each 1 to 50 lowercase letters and digits in
	// words joined by single hyphens. The API removes duplicates and sorts them. Nil
	// sends an empty list, never a null, which on update removes them all.
	Tags []string
}

// FeatureStageChangeInput is the input for Features.ChangeStage.
type FeatureStageChangeInput struct {
	// Stage is the stage the Feature moves to: any stage but the one it is at, which
	// is a 409, ChangeFeatureStage.AlreadyInStage. No move is refused for a business
	// reason; the answer's warnings say what the move noticed.
	Stage FeatureStage

	// ReleaseSlug names the Release of the organization the Feature came with, or
	// none when nil. An unknown one is a 404, ChangeFeatureStage.ReleaseNotFound. The
	// history entry keeps the Release's slug and version, so the Release can still be
	// deleted.
	ReleaseSlug *string

	// Note says why, in 1 to 500 characters and not blank, in the Feature's history;
	// nil records none.
	Note *string
}

// InstanceInput is the input for creating or updating an instance.
type InstanceInput struct {
	Name             string
	Description      string
	CustomerID       string
	LicenseID        string
	DeploymentZoneID *string

	// Metadata is the instance's org-defined data, and the only such field.
	//
	// It absorbed `platform`, which was the same thing twice: two free-form
	// JSONB blobs on one row, both org-defined, both surfaced to feature-flag
	// targeting, with nothing to say which key belonged in which. The API stopped
	// accepting `platform` in kaiten's "replace platform with typed metadata",
	// and its request bodies refuse unknown properties -- so a client still
	// sending it gets a 422 on every create and every update, not a field
	// quietly ignored.
	Metadata         map[string]any
	StartLicenseDate time.Time
	EndLicenseDate   time.Time

	// Slug is the instance's URL-friendly identity, auto-generated when nil on create and
	// a rename on update -- nil there keeps the current slug, and a slug another instance
	// already holds is a 409.
	Slug *string
}

// LicenseInput is the input for creating or updating a license.
//
// A license is one version of a family, and the family is the product -- see
// LicenseFamilies.Get. Create opens a new family unless FamilySlug or FamilyID names
// an existing one, in which case the license becomes that family's next version.
// Update never moves a version between families.
//
// Several fields are not symmetric between the two operations, because the API's two
// bodies are not either:
//
//   - Version is read-only. A family's first version is 1 and the server assigns the
//     next number from there, so Create never sends it and a value set there is lost.
//     Update sends it only as an echo of what was read, since a version's slug is
//     built from its number.
//   - Slug is chosen on create and never changed. Update sends it for the API to check
//     against the path: the current slug is accepted, and any other is a 422,
//     UpdateLicense.SlugNotRenameable.
//   - FamilySlug is accepted on create and refused on update, so updatePayload never
//     renders it. FamilyID is accepted on both, but on update only as the license's
//     own family.
//   - LifecycleState is create-only, and DRAFT or PUBLISHED there. After that the
//     state moves through Licenses.Publish, Archive and Unarchive, so updatePayload
//     never renders it.
//   - The commercial terms -- PricingType, TrialPeriodDays, RequiresPaymentMethod and
//     SelfServeCtaURL -- are sent by both, and nil leaves a term out of the body:
//     create then takes the server's default, and update keeps the stored value. Only
//     an update removes a term: TrialPeriodDays 0 ends the trial and an empty
//     SelfServeCtaURL drops the URL.
//
// There is no IsActive: no request body publishes one, and both bodies are
// additionalProperties:false, so sending it was a 422 on every call.
type LicenseInput struct {
	Name        string
	Description string
	Type        LicenseType

	// Version is the license's version within its family, assigned by the server
	// and never changed. It cannot be chosen. Create never sends it, so a value set
	// there is dropped without an error: the API would refuse it with a 422,
	// CreateLicense.VersionNotSettable. Update sends it, and the API accepts it
	// empty or equal to the stored number -- so a License read back can be written
	// back as it is -- and refuses any other value with a 422,
	// UpdateLicense.VersionNotSettable.
	Version string

	VersionName *string
	IsDefault   bool

	// Slug is the license's URL-friendly identity, auto-generated when nil on create.
	// Update sends it for the API to check against the path: the current slug is
	// accepted, so a License read back can be written back, and any other is a 422,
	// UpdateLicense.SlugNotRenameable.
	Slug *string

	// FamilySlug names, by slug, the family this license becomes the next version of
	// -- create only. Nil, with FamilyID also nil, opens a new family of which the
	// license is version 1. It is the handle an integrator holds for a product it
	// published: a family's slug is served by the family endpoints, never on a
	// License.
	//
	// An unknown family is a 404, code CreateLicense.FamilyNotFound. Sent together
	// with FamilyID the two must name the same family, or the create is a 422,
	// CreateLicense.FamilyMismatch -- the server refuses to guess which was meant.
	// Update refuses the field outright (422 UpdateLicense.FamilyNotReassignable),
	// which is why updatePayload drops it rather than let an input filled once for
	// both calls fail every update.
	FamilySlug *string

	// FamilyID names the same family by identifier: the handle a caller holding a
	// License already has, since every License carries its FamilyId. On create it is
	// the alternative to FamilySlug, under the same rules -- an unknown family is
	// CreateLicense.FamilyNotFound, and one that disagrees with FamilySlug is
	// CreateLicense.FamilyMismatch. On update it is optional and must be the
	// license's own family: it is accepted there so that a caller writing back what
	// it read is not refused, and any other value is a 422,
	// UpdateLicense.FamilyNotReassignable, because a version cannot move between
	// families.
	FamilyID *string

	// LifecycleState says whether the version may be served -- create only. Nil is
	// PUBLISHED, the server's default: a license is usable the moment it exists, and
	// a vendor preparing a version says LicenseLifecycleDraft explicitly. Those are
	// the only two states a version is created in. LicenseLifecycleArchived is a
	// 422, CreateLicense.LifecycleStateNotSettable, because a version is archived by
	// withdrawing it from sale: create it, then call Licenses.Archive. Only a
	// published version can be its family's default, so IsDefault with a draft is
	// a 409, CreateLicense.DefaultMustBePublished.
	//
	// Update never sends it. A version's state then moves through Licenses.Publish
	// (DRAFT to PUBLISHED), Archive (PUBLISHED to ARCHIVED) and Unarchive (ARCHIVED
	// to PUBLISHED), which apply the lifecycle rules and record their own events.
	LifecycleState *LicenseLifecycleState

	// PricingType is how the version is sold: LicensePricingTypeFREE and
	// LicensePricingTypePAID can be bought self-serve, and LicensePricingTypeCUSTOM
	// sends the buyer to SelfServeCtaURL or a conversation. Nil is CUSTOM on create
	// and keeps the stored pricing type on update.
	//
	// The API checks it against the version's prices and its family. A FREE version
	// holds no price above 0 (422 UpdateLicense.FreePriceNotZero). A family falls back
	// only to a family whose every version is FREE -- LicenseFamilies.Update refuses
	// any other with 422 UpdateLicenseFamily.InvalidFallback -- and that family then
	// stays FREE: a version of it created or updated with another pricing type is a
	// 422, CreateLicense.FallbackMustBeFree or UpdateLicense.FallbackMustBeFree.
	PricingType *LicensePricingType

	// TrialPeriodDays is the trial, from 1 to 365 days, that a subscription to the
	// version starts with when it names none. Nil is no trial on create and keeps the
	// stored trial on update, where 0 removes it. Any other value outside 1 to 365 --
	// 0 on create included -- is a 422, CreateLicense.InvalidTrialDays or
	// UpdateLicense.InvalidTrialDays.
	TrialPeriodDays *int32

	// RequiresPaymentMethod makes a self-serve sign-up capture a payment method before
	// the version activates, even with nothing due. Nil is false on create and keeps
	// the stored value on update, so turning it off there takes an explicit false.
	RequiresPaymentMethod *bool

	// SelfServeCtaURL is where a buyer is sent when the version cannot be bought
	// self-serve: an http or https URL of at most 2048 characters, or a 422 whose code
	// ends in .InvalidSelfServeCtaUrl. Nil, like "", is no URL on create. On update
	// nil keeps the stored URL and "" removes it. A License reads it back as
	// SelfServeCtaUrl, nil when there is none.
	SelfServeCtaURL *string
}

// MetadataFieldInput is the input for creating a metadata field.
type MetadataFieldInput struct {
	ResourceType MetadataFieldResourceType
	Key          string
	Label        string
	JSONSchema   map[string]any
	DisplayOrder int32
}

// MetadataFieldUpdateInput is the input for updating a metadata field.
type MetadataFieldUpdateInput struct {
	Label      string
	JSONSchema map[string]any
}

// ReleaseInput is the input for creating a release.
type ReleaseInput struct {
	Version      string
	Description  *string
	ComponentIDs []string
	Slug         *string
}

// ServiceAccountInput is the input for creating or updating a service account.
type ServiceAccountInput struct {
	Name string

	// Slug is generated when nil on create. Update sends it for the API to check: the
	// current slug is accepted, and any other is refused with a 422,
	// UpdateServiceAccount.SlugNotRenameable.
	Slug *string
}

// TokenInput is the input for creating a service account token.
type TokenInput struct {
	Name      string
	Slug      *string
	Scopes    []string
	ExpiresAt *time.Time
}

// MintTokenInput is the input for minting an organization-scoped token over the Platform
// API.
type MintTokenInput struct {
	// Name is a human-readable label, unique among an organization's active tokens.
	Name string

	// Scopes must be a subset of the minting platform credential's scopes. Nil inherits
	// all of them, which is rarely what a machine consumer should hold.
	Scopes []string

	// TTL bounds the token's lifetime. Nil mints a non-expiring token, whose only bound
	// is revocation -- including the cascade from the platform credential that minted it.
	TTL *time.Duration
}

// RegisterConnectorInput is the input for registering a connector's manifest over the
// Platform API.
//
// Registration is deployment-wide, not per organization: it declares that a connector
// exists here and what its settings look like. Which organizations may use it is a
// separate, organization-scoped decision -- see EntitlementSlug, and the activation
// endpoints on the Core API.
type RegisterConnectorInput struct {
	// Name is the connector's stable identifier, e.g. "kaiten.integration.crm.attio".
	// It is the primary key of the registration: registering the same name again
	// updates the manifest rather than adding a second connector.
	Name string

	// Version is what an operator reads to tell which build of the connector a
	// deployment is running. It carries no behaviour of its own.
	Version string

	// SettingsSchema is the JSON schema an organization's settings are validated
	// against, and what a console renders the settings form from. A `writeOnly`
	// property is a secret: the API accepts it and never reads it back out.
	SettingsSchema map[string]any

	// EntitlementSlug names the BOOLEAN entitlement a licence must grant before an
	// organization may activate this connector. Nil leaves the connector ungated,
	// which is the open-source default -- a deployment that licenses nothing must
	// still be able to use its connectors.
	EntitlementSlug *string
}

// UsageReportInput is the input for reporting entitlement usage.
type UsageReportInput struct {
	Value    float64
	Behavior EntitlementUsageBehavior
	// Metadata is stored with the report in the usage history when its compact
	// JSON encoding is at most 4 KiB; above that the report still counts and
	// UsageReportResult.MetadataDropped is set. It must contain no personal data.
	Metadata map[string]any
	// TransactionID makes the report idempotent: Kaiten applies a report at
	// most once per key, instance and entitlement within its idempotency window
	// (35 days by default), and answers a repeat with the original result. Use a
	// UUID, or a business event ID plus the meter ("llm-call:9f2c:tokens").
	// Sent as the Idempotency-Key header. A keyed report is retried on transient
	// failures once the server has shown it honours keys; one without is never
	// retried. 1 to 128 characters of letters, digits, '.', '_', ':' and '-'.
	TransactionID string
}

// LicenseEntitlementOption sets an optional field of the grant that
// Licenses.AssociateEntitlement or Licenses.UpdateEntitlement writes.
type LicenseEntitlementOption func(*licenseEntitlementOptions)

// licenseEntitlementOptions accumulates what a LicenseEntitlementOption sets.
type licenseEntitlementOptions struct {
	overagePercent *int32
}

// WithOveragePercent sets how far usage may exceed a numeric grant's value before the
// API refuses a report. It is sent as limitCapExceededOveragePercent and read back on
// LicenseEntitlement.LimitCapExceededOveragePercent. 0 is a hard limit. A positive
// percentage is a soft one: 20 on a value of 1000 accepts usage up to 1200. -1 is
// unlimited, and is required exactly when the value is the unlimited sentinel -1.
//
// Without it the server derives the allowance from the value: -1 for an unlimited
// value, 0 for any other. Licenses.UpdateEntitlement replaces the grant, so leaving the
// option out there turns a soft limit back into a hard one -- pass the grant's current
// percentage to keep it.
//
// Only a numeric grant has an allowance. Set on a BOOLEAN or CONFIG value, or out of
// range, it is a 400 whose code ends in .InvalidLimitCapExceededOveragePercent.
func WithOveragePercent(percent int32) LicenseEntitlementOption {
	return func(o *licenseEntitlementOptions) {
		o.overagePercent = &percent
	}
}

func newLicenseEntitlementOptions(opts []LicenseEntitlementOption) licenseEntitlementOptions {
	var options licenseEntitlementOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	return options
}

type componentCreatePayload struct {
	Name                string  `json:"name"`
	Version             string  `json:"version"`
	Description         *string `json:"description,omitempty"`
	PreviousComponentID *string `json:"previousComponentId,omitempty"`
	Slug                *string `json:"slug,omitempty"`
}

func (in ComponentInput) createPayload() componentCreatePayload {
	return componentCreatePayload(in)
}

// componentUpdatePayload drops PreviousComponentID: the predecessor link is established
// when a component is created, and the update refuses the field rather than ignore it.
type componentUpdatePayload struct {
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	Description *string `json:"description,omitempty"`
	Slug        *string `json:"slug,omitempty"`
}

func (in ComponentInput) updatePayload() componentUpdatePayload {
	return componentUpdatePayload{
		Name:        in.Name,
		Version:     in.Version,
		Description: in.Description,
		Slug:        in.Slug,
	}
}

type customerCreatePayload struct {
	Name               string  `json:"name"`
	ExternalCustomerID *string `json:"externalCustomerId,omitempty"`
	Slug               *string `json:"slug,omitempty"`
}

func (in CustomerInput) createPayload() customerCreatePayload {
	return customerCreatePayload(in)
}

type customerUpdatePayload struct {
	Name               string  `json:"name"`
	ExternalCustomerID *string `json:"externalCustomerId,omitempty"`
	Slug               *string `json:"slug,omitempty"`
}

func (in CustomerInput) updatePayload() customerUpdatePayload {
	return customerUpdatePayload(in)
}

type deploymentZoneCreatePayload struct {
	Name        string         `json:"name"`
	Type        string         `json:"type"`
	Description string         `json:"description"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	ReleaseID   *string        `json:"releaseId,omitempty"`
	Slug        *string        `json:"slug,omitempty"`
}

func (in DeploymentZoneInput) createPayload() deploymentZoneCreatePayload {
	return deploymentZoneCreatePayload{
		Name:        in.Name,
		Type:        in.Type,
		Description: in.Description,
		Metadata:    cloneMap(in.Metadata),
		ReleaseID:   in.ReleaseID,
		Slug:        in.Slug,
	}
}

type deploymentZoneUpdatePayload struct {
	Name        string         `json:"name"`
	Type        string         `json:"type"`
	Description string         `json:"description"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	ReleaseID   *string        `json:"releaseId,omitempty"`
	Slug        *string        `json:"slug,omitempty"`
}

func (in DeploymentZoneInput) updatePayload() deploymentZoneUpdatePayload {
	return deploymentZoneUpdatePayload{
		Name:        in.Name,
		Type:        in.Type,
		Description: in.Description,
		Metadata:    cloneMap(in.Metadata),
		ReleaseID:   in.ReleaseID,
		Slug:        in.Slug,
	}
}

// The description key is rendered even when nil, as JSON null. Both entitlement-group
// bodies declare description required and nullable, so omitting the key is a 422 while
// sending null is the sanctioned "no description" -- the one place where omitempty is
// wrong. The same is true of entitlementPayload below.
type entitlementGroupCreatePayload struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Slug        *string `json:"slug,omitempty"`
}

func (in EntitlementGroupInput) createPayload() entitlementGroupCreatePayload {
	return entitlementGroupCreatePayload(in)
}

type entitlementGroupUpdatePayload struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Slug        *string `json:"slug,omitempty"`
}

func (in EntitlementGroupInput) updatePayload() entitlementGroupUpdatePayload {
	return entitlementGroupUpdatePayload(in)
}

// The usage window and the warning threshold are omitempty like the presentation fields,
// and absence means the same thing on both bodies: no period is a lifetime counter, no
// anchor is CALENDAR, no threshold is 0. A nil pointer must render no key rather than a
// null -- none of the three is nullable. A zero WarningThresholdPercent still renders,
// since omitempty only drops a nil pointer, so a caller can send 0 on purpose.
type entitlementPayload struct {
	Name                    string                        `json:"name"`
	Description             *string                       `json:"description"`
	Type                    *EntitlementType              `json:"type,omitempty"`
	AggregationMethod       *EntitlementAggregationMethod `json:"aggregationMethod,omitempty"`
	GroupSlugs              *[]string                     `json:"groupSlugs,omitempty"`
	Slug                    *string                       `json:"slug,omitempty"`
	Icon                    *string                       `json:"icon,omitempty"`
	UnitSingular            *string                       `json:"unitSingular,omitempty"`
	UnitPlural              *string                       `json:"unitPlural,omitempty"`
	SaleUnitSingular        *string                       `json:"saleUnitSingular,omitempty"`
	SaleUnitPlural          *string                       `json:"saleUnitPlural,omitempty"`
	SaleUnitFactor          *float64                      `json:"saleUnitFactor,omitempty"`
	UserFacing              *bool                         `json:"userFacing,omitempty"`
	DisplayOrder            *int32                        `json:"displayOrder,omitempty"`
	ResetPeriod             *EntitlementResetPeriod       `json:"resetPeriod,omitempty"`
	ResetAnchor             *EntitlementResetAnchor       `json:"resetAnchor,omitempty"`
	WarningThresholdPercent *int32                        `json:"warningThresholdPercent,omitempty"`
}

func (in EntitlementInput) createPayload() entitlementPayload {
	return entitlementPayload{
		Name:                    in.Name,
		Description:             in.Description,
		Type:                    in.Type,
		AggregationMethod:       in.AggregationMethod,
		GroupSlugs:              cloneStringSlice(in.GroupSlugs),
		Slug:                    in.Slug,
		Icon:                    in.Icon,
		UnitSingular:            in.UnitSingular,
		UnitPlural:              in.UnitPlural,
		SaleUnitSingular:        in.SaleUnitSingular,
		SaleUnitPlural:          in.SaleUnitPlural,
		SaleUnitFactor:          in.SaleUnitFactor,
		UserFacing:              in.UserFacing,
		DisplayOrder:            in.DisplayOrder,
		ResetPeriod:             in.ResetPeriod,
		ResetAnchor:             in.ResetAnchor,
		WarningThresholdPercent: in.WarningThresholdPercent,
	}
}

// entitlementUpdatePayload renders the usage window whenever it is set, not only the
// first time: once an entitlement has a period, the API refuses an update that does not
// carry it back, so dropping it here would fail every update of a periodic entitlement.
type entitlementUpdatePayload struct {
	Name                    string                        `json:"name"`
	Description             *string                       `json:"description"`
	Type                    *EntitlementType              `json:"type,omitempty"`
	AggregationMethod       *EntitlementAggregationMethod `json:"aggregationMethod,omitempty"`
	GroupSlugs              *[]string                     `json:"groupSlugs,omitempty"`
	Slug                    *string                       `json:"slug,omitempty"`
	Icon                    *string                       `json:"icon,omitempty"`
	UnitSingular            *string                       `json:"unitSingular,omitempty"`
	UnitPlural              *string                       `json:"unitPlural,omitempty"`
	SaleUnitSingular        *string                       `json:"saleUnitSingular,omitempty"`
	SaleUnitPlural          *string                       `json:"saleUnitPlural,omitempty"`
	SaleUnitFactor          *float64                      `json:"saleUnitFactor,omitempty"`
	UserFacing              *bool                         `json:"userFacing,omitempty"`
	DisplayOrder            *int32                        `json:"displayOrder,omitempty"`
	ResetPeriod             *EntitlementResetPeriod       `json:"resetPeriod,omitempty"`
	ResetAnchor             *EntitlementResetAnchor       `json:"resetAnchor,omitempty"`
	WarningThresholdPercent *int32                        `json:"warningThresholdPercent,omitempty"`
}

func (in EntitlementInput) updatePayload() entitlementUpdatePayload {
	return entitlementUpdatePayload{
		Name:                    in.Name,
		Description:             in.Description,
		Type:                    in.Type,
		AggregationMethod:       in.AggregationMethod,
		GroupSlugs:              cloneStringSlice(in.GroupSlugs),
		Slug:                    in.Slug,
		Icon:                    in.Icon,
		UnitSingular:            in.UnitSingular,
		UnitPlural:              in.UnitPlural,
		SaleUnitSingular:        in.SaleUnitSingular,
		SaleUnitPlural:          in.SaleUnitPlural,
		SaleUnitFactor:          in.SaleUnitFactor,
		UserFacing:              in.UserFacing,
		DisplayOrder:            in.DisplayOrder,
		ResetPeriod:             in.ResetPeriod,
		ResetAnchor:             in.ResetAnchor,
		WarningThresholdPercent: in.WarningThresholdPercent,
	}
}

// featurePayload is the Feature schema both createFeature and updateFeature take, less
// its read-only members.
//
// slug and name always render: both are required. description, stage and target are
// omitempty because none of the three is nullable -- a null is a 422 -- and absence is
// how the body spells "none", which on update removes a description or a target. tags
// is not nullable either, and absence would mean the same as an empty list, but it
// renders as [] rather than being left out, so a body never depends on that equivalence
// and never carries a null.
type featurePayload struct {
	Slug        string         `json:"slug"`
	Name        string         `json:"name"`
	Description *string        `json:"description,omitempty"`
	Stage       *FeatureStage  `json:"stage,omitempty"`
	Target      *FeatureTarget `json:"target,omitempty"`
	Tags        []string       `json:"tags"`
}

func (in FeatureInput) createPayload() featurePayload {
	return featurePayload{
		Slug:        in.Slug,
		Name:        in.Name,
		Description: in.Description,
		Stage:       in.Stage,
		Target:      in.Target,
		Tags:        append([]string{}, in.Tags...),
	}
}

// updatePayload renders the slug the API checks: the input's, or the path's when the
// input has none, because the body requires one and the path's is the only value it
// accepts. Stage renders only when set, like on create: the API accepts the stored stage
// and refuses another with UpdateFeature.StageNotSettable rather than ignore it, so a
// caller asking Update for a move is told to use ChangeStage instead of losing it.
func (in FeatureInput) updatePayload(featureSlug string) featurePayload {
	payload := in.createPayload()
	if payload.Slug == "" {
		payload.Slug = featureSlug
	}

	return payload
}

type featureStageChangePayload struct {
	Stage       FeatureStage `json:"stage"`
	ReleaseSlug *string      `json:"releaseSlug,omitempty"`
	Note        *string      `json:"note,omitempty"`
}

func (in FeatureStageChangeInput) payload() featureStageChangePayload {
	return featureStageChangePayload(in)
}

type instancePayload struct {
	Name             string         `json:"name"`
	Description      string         `json:"description"`
	CustomerID       string         `json:"customerId"`
	LicenseID        string         `json:"licenseId"`
	DeploymentZoneID *string        `json:"deploymentZoneId,omitempty"`
	Metadata         map[string]any `json:"metadata"`
	StartLicenseDate time.Time      `json:"startLicenseDate"`
	EndLicenseDate   time.Time      `json:"endLicenseDate"`
	Slug             *string        `json:"slug,omitempty"`
}

func (in InstanceInput) createPayload() instancePayload {
	return instancePayload{
		Name:             in.Name,
		Description:      in.Description,
		CustomerID:       in.CustomerID,
		LicenseID:        in.LicenseID,
		DeploymentZoneID: in.DeploymentZoneID,
		Metadata:         cloneMap(in.Metadata),
		StartLicenseDate: in.StartLicenseDate,
		EndLicenseDate:   in.EndLicenseDate,
		Slug:             in.Slug,
	}
}

// instanceUpdatePayload carries the slug like instancePayload does, because
// UpdateInstanceBody now publishes one: the same optional field as on create, read as a
// rename. It is omitempty because absence is how the body spells "leave the slug alone",
// so a nil pointer must render no key at all rather than an empty rename.
type instanceUpdatePayload struct {
	Name             string         `json:"name"`
	Description      string         `json:"description"`
	CustomerID       string         `json:"customerId"`
	LicenseID        string         `json:"licenseId"`
	DeploymentZoneID *string        `json:"deploymentZoneId,omitempty"`
	Metadata         map[string]any `json:"metadata"`
	StartLicenseDate time.Time      `json:"startLicenseDate"`
	EndLicenseDate   time.Time      `json:"endLicenseDate"`
	Slug             *string        `json:"slug,omitempty"`
}

func (in InstanceInput) updatePayload() instanceUpdatePayload {
	return instanceUpdatePayload{
		Name:             in.Name,
		Description:      in.Description,
		CustomerID:       in.CustomerID,
		LicenseID:        in.LicenseID,
		DeploymentZoneID: in.DeploymentZoneID,
		Metadata:         cloneMap(in.Metadata),
		StartLicenseDate: in.StartLicenseDate,
		EndLicenseDate:   in.EndLicenseDate,
		Slug:             in.Slug,
	}
}

// instancePatchPayload is the PATCH /instances/{instanceSlug} body.
//
// Rendered by hand rather than through internal/gen's PatchInstanceBody, whose
// generated field renders `lifecycle_stage` where the spec names the key
// `lifecycleStage`. Every Core request body is additionalProperties:false, so a
// key the spec does not declare is a 422 rather than a field the API ignores,
// and no type error catches it -- which is why every PATCH write renders this
// type and is pinned by TestRequestBodiesMatchTheirSpecBodies.
//
// Every field is omitempty because absence is the only "leave this alone"
// signal the endpoint has -- sending a null status or lifecycleStage clears
// nothing and fails validation, so a nil pointer must render no key at all.
// Metadata is omitted when nil or empty, either of which the endpoint reads as
// no change; inside it, a nil value renders as JSON null, which removes that
// key.
type instancePatchPayload struct {
	Status         *InstanceStatus `json:"status,omitempty"`
	LifecycleStage *string         `json:"lifecycleStage,omitempty"`
	Metadata       map[string]any  `json:"metadata,omitempty"`
}

// The three family-era fields are omitempty because absence is what each one's nil
// means on the wire: no family named opens a new one, and no lifecycleState is the
// server's PUBLISHED. A nil pointer has to render no key at all rather than a null --
// none of the three is nullable, so a null is a 422 like any other wrong value.
//
// The four commercial terms are omitempty too, and their absence is the server's
// default: CUSTOM, no trial, no payment method, no URL. They are nullable, and a null
// would mean the same, but rendering no key keeps a create that sets no term byte for
// byte what it was. omitempty drops only a nil pointer, so false, 0 and "" still render.
type licenseCreatePayload struct {
	Name                  string                 `json:"name"`
	Description           string                 `json:"description"`
	Type                  LicenseType            `json:"type"`
	VersionName           *string                `json:"versionName,omitempty"`
	IsDefault             bool                   `json:"isDefault"`
	Slug                  *string                `json:"slug,omitempty"`
	FamilySlug            *string                `json:"familySlug,omitempty"`
	FamilyID              *string                `json:"familyId,omitempty"`
	LifecycleState        *LicenseLifecycleState `json:"lifecycleState,omitempty"`
	PricingType           *LicensePricingType    `json:"pricingType,omitempty"`
	TrialPeriodDays       *int32                 `json:"trialPeriodDays,omitempty"`
	RequiresPaymentMethod *bool                  `json:"requiresPaymentMethod,omitempty"`
	SelfServeCtaURL       *string                `json:"selfServeCtaUrl,omitempty"`
}

func (in LicenseInput) createPayload() licenseCreatePayload {
	return licenseCreatePayload{
		Name:                  in.Name,
		Description:           in.Description,
		Type:                  in.Type,
		VersionName:           in.VersionName,
		IsDefault:             in.IsDefault,
		Slug:                  in.Slug,
		FamilySlug:            in.FamilySlug,
		FamilyID:              in.FamilyID,
		LifecycleState:        in.LifecycleState,
		PricingType:           in.PricingType,
		TrialPeriodDays:       in.TrialPeriodDays,
		RequiresPaymentMethod: in.RequiresPaymentMethod,
		SelfServeCtaURL:       in.SelfServeCtaURL,
	}
}

// licenseUpdatePayload drops FamilySlug and LifecycleState. familySlug is create-only:
// PUT refuses it with UpdateLicense.FamilyNotReassignable rather than ignore it, so
// rendering it from an input filled once for both calls would fail every update.
// lifecycleState moves through Licenses.Publish, Archive and Unarchive: PUT accepts the
// stored state and refuses any other with UpdateLicense.LifecycleStateNotSettable, so the
// state an input was created with would fail every update once the version has moved on.
// Slug and FamilyID stay, as the values a read-modify-write caller carries back.
//
// The commercial terms render only when set, as on create. The body restates the
// version, but the terms follow a rule of their own: one left out keeps its stored
// value. A set term renders whatever its value, because 0 and "" are how a trial and a
// URL are removed, and false is how a payment method stops being required.
type licenseUpdatePayload struct {
	Name                  string              `json:"name"`
	Description           string              `json:"description"`
	Type                  LicenseType         `json:"type"`
	Version               string              `json:"version"`
	VersionName           *string             `json:"versionName,omitempty"`
	IsDefault             bool                `json:"isDefault"`
	Slug                  *string             `json:"slug,omitempty"`
	FamilyID              *string             `json:"familyId,omitempty"`
	PricingType           *LicensePricingType `json:"pricingType,omitempty"`
	TrialPeriodDays       *int32              `json:"trialPeriodDays,omitempty"`
	RequiresPaymentMethod *bool               `json:"requiresPaymentMethod,omitempty"`
	SelfServeCtaURL       *string             `json:"selfServeCtaUrl,omitempty"`
}

func (in LicenseInput) updatePayload() licenseUpdatePayload {
	return licenseUpdatePayload{
		Name:                  in.Name,
		Description:           in.Description,
		Type:                  in.Type,
		Version:               in.Version,
		VersionName:           in.VersionName,
		IsDefault:             in.IsDefault,
		Slug:                  in.Slug,
		FamilyID:              in.FamilyID,
		PricingType:           in.PricingType,
		TrialPeriodDays:       in.TrialPeriodDays,
		RequiresPaymentMethod: in.RequiresPaymentMethod,
		SelfServeCtaURL:       in.SelfServeCtaURL,
	}
}

// limitCapExceededOveragePercent is omitempty on both grant bodies: absence is how a body
// asks for the allowance the server derives from the value, and the field is not
// nullable. So a grant written without WithOveragePercent sends the bytes it sent before
// the option existed, while WithOveragePercent(0) still renders its zero.
type licenseEntitlementCreatePayload struct {
	EntitlementSlug                string                  `json:"entitlementSlug"`
	Value                          LicenseEntitlementValue `json:"value"`
	LimitCapExceededOveragePercent *int32                  `json:"limitCapExceededOveragePercent,omitempty"`
}

// licenseEntitlementUpdatePayload carries no entitlementSlug: the path names the grant,
// and the body accepts the slug only as a repeat of the path's.
type licenseEntitlementUpdatePayload struct {
	Value                          LicenseEntitlementValue `json:"value"`
	LimitCapExceededOveragePercent *int32                  `json:"limitCapExceededOveragePercent,omitempty"`
}

type metadataFieldPayload struct {
	ResourceType MetadataFieldResourceType `json:"resourceType"`
	Key          string                    `json:"key"`
	Label        string                    `json:"label"`
	JSONSchema   map[string]any            `json:"jsonSchema"`
	DisplayOrder int32                     `json:"displayOrder"`
}

func (in MetadataFieldInput) payload() metadataFieldPayload {
	return metadataFieldPayload{
		ResourceType: in.ResourceType,
		Key:          in.Key,
		Label:        in.Label,
		JSONSchema:   cloneMap(in.JSONSchema),
		DisplayOrder: in.DisplayOrder,
	}
}

type metadataFieldUpdatePayload struct {
	Label      string         `json:"label"`
	JSONSchema map[string]any `json:"jsonSchema"`
}

func (in MetadataFieldUpdateInput) payload() metadataFieldUpdatePayload {
	return metadataFieldUpdatePayload{
		Label:      in.Label,
		JSONSchema: cloneMap(in.JSONSchema),
	}
}

type metadataFieldsReorderPayload struct {
	IDs []string `json:"ids"`
}

type releasePayload struct {
	Version      string    `json:"version"`
	Description  *string   `json:"description,omitempty"`
	ComponentIDs *[]string `json:"componentIds,omitempty"`
	Slug         *string   `json:"slug,omitempty"`
}

func (in ReleaseInput) payload() releasePayload {
	return releasePayload{
		Version:      in.Version,
		Description:  in.Description,
		ComponentIDs: cloneStringSlice(in.ComponentIDs),
		Slug:         in.Slug,
	}
}

type serviceAccountCreatePayload struct {
	Name string  `json:"name"`
	Slug *string `json:"slug,omitempty"`
}

func (in ServiceAccountInput) createPayload() serviceAccountCreatePayload {
	return serviceAccountCreatePayload(in)
}

type serviceAccountUpdatePayload struct {
	Name string  `json:"name"`
	Slug *string `json:"slug,omitempty"`
}

func (in ServiceAccountInput) updatePayload() serviceAccountUpdatePayload {
	return serviceAccountUpdatePayload(in)
}

// Scopes renders even when nil, as JSON null: CreateServiceAccountTokenBody declares it
// required and nullable, and null is how a token inherits its service account's scopes.
type tokenPayload struct {
	Name      string     `json:"name"`
	Slug      *string    `json:"slug,omitempty"`
	Scopes    *[]string  `json:"scopes"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

func (in TokenInput) payload() tokenPayload {
	return tokenPayload{
		Name:      in.Name,
		Slug:      in.Slug,
		Scopes:    cloneStringSlice(in.Scopes),
		ExpiresAt: in.ExpiresAt,
	}
}

type ensureOrganizationPayload struct {
	ExternalID string  `json:"externalId"`
	Name       *string `json:"name,omitempty"`
}

func (in EnsureOrganizationInput) payload() ensureOrganizationPayload {
	return ensureOrganizationPayload(in)
}

type mintTokenPayload struct {
	Name   string    `json:"name"`
	Scopes *[]string `json:"scopes,omitempty"`
	TTL    *string   `json:"ttl,omitempty"`
}

func (in MintTokenInput) payload() mintTokenPayload {
	payload := mintTokenPayload{
		Name:   in.Name,
		Scopes: cloneStringSlice(in.Scopes),
	}

	if in.TTL != nil {
		// The API parses this with time.ParseDuration, the same grammar String() emits.
		formatted := in.TTL.String()
		payload.TTL = &formatted
	}

	return payload
}

type registerConnectorPayload struct {
	Name            string         `json:"name"`
	Version         string         `json:"version"`
	SettingsSchema  map[string]any `json:"settings_schema"`
	EntitlementSlug *string        `json:"entitlement_slug,omitempty"`
}

func (in RegisterConnectorInput) payload() registerConnectorPayload {
	payload := registerConnectorPayload(in)

	// The body declares settings_schema required, so an unset schema has to render as
	// an empty object rather than null: a connector with no settings is a real thing,
	// and null is a 422.
	if payload.SettingsSchema == nil {
		payload.SettingsSchema = map[string]any{}
	}

	return payload
}

// AIUsage is what a provider call consumed, or is estimated to consume. Every field is
// optional and a zero field is not sent, which the API reads as nothing of that kind.
//
// The token fields are disjoint: total input is InputTokens + CacheReadInputTokens +
// CacheWriteInputTokens. Providers do not all count that way -- OpenAI's prompt tokens
// include the cached ones -- which is what the normaliser modules under ai/ are for.
type AIUsage struct {
	// InputTokens are the input tokens neither read from nor written to a cache.
	InputTokens int64
	// CacheReadInputTokens are the input tokens served from the provider's cache.
	CacheReadInputTokens int64
	// CacheWriteInputTokens are the input tokens written to the provider's cache.
	CacheWriteInputTokens int64
	// OutputTokens are the output tokens, reasoning included.
	OutputTokens int64
	// Units is a count of generated units -- images, seconds, frames -- as a decimal
	// string, with UnitType saying which.
	Units    string
	UnitType AIUnitType
	// Duration is the billable duration. It is sent in milliseconds and priced per second.
	Duration time.Duration
}

// AIReserveInput is the input for AI.Reserve.
type AIReserveInput struct {
	// TransactionID pairs the reservation with its commit. Empty generates a UUIDv7;
	// read it back from AIReport.Outcome.TransactionID to commit. A caller-chosen id
	// must match ^[A-Za-z0-9._:-]{1,128}$.
	TransactionID string

	// Model is the model's catalogue slug or one of its provider ids, e.g. "gpt-4o".
	Model string

	// RequestType is the kind of call being reserved for.
	RequestType AIRequestType

	// Estimate is the usage the reservation is priced on. The commit settles the
	// difference, so an over-estimate only holds credits for the call's duration.
	Estimate AIUsage

	// TTL is how long the reservation holds when no commit closes it. It is sent in
	// whole seconds, rounded up. Zero or less leaves the server's default, ten minutes
	// unless the deployment changed it; the server refuses more than its maximum.
	TTL time.Duration

	// Metadata is accepted and not stored.
	Metadata map[string]any
}

// AICommitInput is the input for AI.Commit.
type AICommitInput struct {
	// TransactionID is the reservation's. Empty generates a UUIDv7: a commit no
	// reservation precedes, which then needs Model and RequestType.
	TransactionID string

	// RequestStatus is how the provider call ended. Empty sends SUCCESS.
	RequestStatus AIRequestStatus

	// Model and RequestType are inherited from the reservation when empty. Set, they
	// win: the model a call actually used is what gets priced.
	Model       string
	RequestType AIRequestType

	// Usage is what the call consumed. Zero still commits: the rule's minimum is
	// charged and the answer carries CONVERSION_INPUT_MISSING.
	Usage AIUsage

	// VendorCost is what the provider charged for the call, in USD, as an exact
	// decimal string of at most 12 integer and 12 fractional digits: "0.0123". It is
	// recorded as evidence beside the cost the API computes from the model catalogue
	// and never changes the credits charged. Empty sends none.
	//
	// It is part of the commit's identity, sent as written: a retried commit must
	// carry the byte-identical string, and "0.01" is not "0.010" -- the API answers
	// another string under the same transaction id with 409 TransactionIdReused. Format
	// a computed cost once, with VendorCostFromRat, and keep the string. Commit only: it
	// is refused before any request on a NOT_SENT commit, which charges nothing.
	VendorCost string

	// Metadata is accepted and not stored.
	Metadata map[string]any
}

// AICall is what the function given to AI.Run reports about the provider call it made.
type AICall struct {
	// Status is how the call ended. Empty is SUCCESS when the function returned no
	// error and PROVIDER_ERROR when it did; set AIRequestStatusNotSent when the provider
	// was never reached, so nothing is charged.
	Status AIRequestStatus

	// Usage is what the call consumed, as far as it is known.
	Usage AIUsage

	// Model is the model the call actually used, when it differs from the reserved one.
	Model string

	// VendorCost is what the provider charged, as AICommitInput.VendorCost says. Run
	// leaves it out of a NOT_SENT commit, which charges nothing and would refuse it.
	VendorCost string
}

// aiReportPayload is ReportEntitlementUsageBody with an AiUsageValue. behavior is left
// out: the AI variant is append by definition, and the API refuses set on it.
type aiReportPayload struct {
	Metadata *map[string]any     `json:"metadata,omitempty"`
	Value    aiUsageValuePayload `json:"value"`
}

type aiUsageValuePayload struct {
	Type          string          `json:"type"`
	Phase         AIPhase         `json:"phase"`
	TransactionID string          `json:"transactionId"`
	Model         string          `json:"model,omitempty"`
	RequestType   AIRequestType   `json:"requestType,omitempty"`
	RequestStatus AIRequestStatus `json:"requestStatus,omitempty"`
	Usage         *aiUsagePayload `json:"usage,omitempty"`
	TTLSeconds    *int64          `json:"ttlSeconds,omitempty"`
	VendorCost    string          `json:"vendorCost,omitempty"`
}

type aiUsagePayload struct {
	InputTokens           int64      `json:"inputTokens,omitempty"`
	CacheReadInputTokens  int64      `json:"cacheReadInputTokens,omitempty"`
	CacheWriteInputTokens int64      `json:"cacheWriteInputTokens,omitempty"`
	OutputTokens          int64      `json:"outputTokens,omitempty"`
	Units                 string     `json:"units,omitempty"`
	UnitType              AIUnitType `json:"unitType,omitempty"`
	DurationMs            int64      `json:"durationMs,omitempty"`
}

// aiUsageValueType is the discriminator of the write-only AiUsageValue arm.
const aiUsageValueType = "ai_usage"

func (in AIUsage) payload() *aiUsagePayload {
	if in == (AIUsage{}) {
		return nil
	}

	return &aiUsagePayload{
		InputTokens:           in.InputTokens,
		CacheReadInputTokens:  in.CacheReadInputTokens,
		CacheWriteInputTokens: in.CacheWriteInputTokens,
		OutputTokens:          in.OutputTokens,
		Units:                 in.Units,
		UnitType:              in.UnitType,
		DurationMs:            in.Duration.Milliseconds(),
	}
}

func (in AIReserveInput) payload() aiReportPayload {
	value := aiUsageValuePayload{
		Type:          aiUsageValueType,
		Phase:         AIPhaseReserve,
		TransactionID: in.TransactionID,
		Model:         in.Model,
		RequestType:   in.RequestType,
		Usage:         in.Estimate.payload(),
	}

	if in.TTL > 0 {
		seconds := int64((in.TTL + time.Second - 1) / time.Second)
		value.TTLSeconds = &seconds
	}

	return aiReportPayload{Metadata: cloneMapPtr(in.Metadata), Value: value}
}

func (in AICommitInput) payload() aiReportPayload {
	status := in.RequestStatus
	if status == "" {
		status = AIRequestStatusSuccess
	}

	return aiReportPayload{
		Metadata: cloneMapPtr(in.Metadata),
		Value: aiUsageValuePayload{
			Type:          aiUsageValueType,
			Phase:         AIPhaseCommit,
			TransactionID: in.TransactionID,
			Model:         in.Model,
			RequestType:   in.RequestType,
			RequestStatus: status,
			Usage:         in.Usage.payload(),
			VendorCost:    in.VendorCost,
		},
	}
}
