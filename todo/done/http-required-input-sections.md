# HTTP required input sections

- [*] Fix required-field validation rejecting flat JSON request bodies
  - **Context:** `POST /api/system/apikeys/key/create` (and other registrations
    whose input DTO declares `required=true` fields under `payload`/`arguments`)
    failed with `Required field 'payload' is missing` even though the HTTP body
    was valid and mapped into `input.payload`.
  - **Cause:** `validateRequiredFields` in `core/interface/http/doc.go` validated
    the strict container view (`doc.AsContainer()`), which did not surface the
    flattened section descendants populated by `BuildInputDocument`; the later
    loose `dispatch.ValidateInputDocument` passed the same document. Introduced
    with the direct-document-write rewrite in commit `61a5dc63`.
  - **Fix:** Validate required fields through `definition.DocumentValidator` on
    `doc.Data()` (the same envelope shape the HTTP layer supplies) and keep
    filtering to `REQUIRED_FIELD_MISSING`. Added
    `TestBuildDoc_RequiredPayloadFields` covering flat payload success, missing
    required leaf, and missing payload.
  - **Files:** `core/interface/http/doc.go`,
    `core/interface/http/register_test.go`, `core/interface/http/register.go`.
