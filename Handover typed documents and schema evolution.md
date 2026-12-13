# Handover: typed documents and schema evolution

Prepared by Claude for the anansi / hestia maintainer · 6 December 2026 · baseline: go-anansi v8.13.0, hestia main e339265

## 1. Summary

- **Problem.** Hestia's generated structs force a bytes → document → struct → document → bytes round trip on every request. In go-anansi core the chain costs about 2× the decode+encode floor (27.8 µs vs 13.6 µs) and about 3× the allocations (259 vs 88).
- **Direction.** Generate typed documents (`type OrderDoc struct{ *document.Document }` with accessors), selected by a `target` property in schema metadata (`'structs' | 'documents' | Array<...>`). Generate DTO schemas from projections as Go files. Replace `ModelCollection` with a thin typed collection.
- **Findings that shaped the plan.**
  1. Struct → document is the expensive hop (11.3 µs, 126 allocs), and most of that cost is implementation (an eager checksum, uncompiled paths), not the struct model.
  2. A container can be re-addressed by rewriting its key index in about 0.25 µs, so projections can be their own schemas and no field mask is needed.
  3. Addresses are deterministic for a given schema but positional, so they shift when a schema evolves.
  4. Generated code does not need a stable layout if it resolves keys from field ids at init.
- **Status.** Nothing in the typed-document design is implemented. What exists: measurements, experiments, three devnotes and a characterization test (one bundle), plus an adjacent tooling change (section 9).
- **Biggest open decision.** Must mixed schema versions run side by side (rolling upgrades)? It decides how much of the schema-evolution work is needed.

## 2. How data flows today

Request path for a persisted create (hestia `dispatch.HandleDocument`):

1. Request bytes → input envelope Document (schema derived from the input DTO's tags).
2. Envelope → input DTO struct (`Document.BindTo`, reflection with cached plans).
3. Service logic builds the domain struct. `ModelCollection.Create` does struct → Document (`FromStruct`), persists, reads the row back and binds it to a struct again.
4. The projection struct (for example `UserPublic`) is filled by copy.
5. `model.Document()` turns that struct into a Document again (`FromStruct`).
6. Document → bytes.

So a create crosses two binds and two `FromStruct` calls. Hestia's own notes perf-20261129-001 to -004 already describe parts of this (envelope and validation copies).

Relevant types:

- **`core/document.Document`**: schema-addressed and container-backed. Values live in typed slices. Accessors take a string path that is resolved through the compiled schema on every call.
- **`DocumentModel`**: embedded in generated structs; `FromStruct` builds a Document from a struct.
- **`ModelCollection[P]`**: typed CRUD; an optional cache of model instances with `AutoLoad`; shape operations (`ReadAs`, `CreateFrom`, `UpdateFrom`); partial-update documents; pool plumbing.
- **Projections**: declared under `metadata.projections` in the schema JSON. The Go generator already emits a struct per projection. Input projections carry `input` tags (`payload.{name}`, `arguments.user_id`) that bind each field to a location in the request envelope.
- **Pooling**: `Release()` returns the container to the pool and nils it. The document package states no concurrency contract.

## 3. Measurements

Median of six runs, Go 1.27.4, linux/amd64, a ten-field model with a nested object and a string slice, shaped like generator output. go-anansi core only: no HTTP, validation, sanitization or sqlite. Run in a shared sandbox, so treat the numbers as relative and rerun on your hardware (section 10).

### 3.1 The hops

| Step | Time | Allocs |
| --- | --- | --- |
| bytes → document (`UnmarshalJSON`) | 9.9 µs | 87 |
| document → struct (`BindTo`) | 3.1 µs | 45 |
| **struct → document (`FromStruct`)** | **11.3 µs** | **126** |
| document → bytes (`MarshalJSON`) | 2.3 µs | 1 |
| full chain through a struct | 27.8 µs | 259 (7.6 KB) |
| same chain on the document only (path getters + setter) | \~16 µs | 92 (2.7 KB) |
| floor: decode + encode only | 13.6 µs | 88 |

Reading three fields costs 246 ns through path getters and 3.2 µs through a struct bind.

A persisted create makes two binds and two `FromStruct` calls. Summing the measured hops gives about 41 µs, against about 12 µs for decode and encode alone. This is arithmetic from the individual hops, **not an end-to-end measurement**.

### 3.2 Why `FromStruct` is slow

Two profiles of that hop (percentages approximate):

- **CPU:** about 33% is `finalizeMetadata` → `Hash`, a canonical JSON serialization of the whole document to compute the checksum, run on every `FromStruct`. About 27% is struct walking and reflection, 18% `populateMetadata`, 15% `resolvePath`.
- **Allocations:** about 28% is `strings.Split` inside `resolvePath` (paths re-resolved per field), about 24% is `MetadataFieldPath` building the same metadata paths with `fmt.Sprintf` for every document, about 25% is reflection boxing.

The reflect-based binder has the same design and costs 3.1 µs, so a compiled write plan and precomputed metadata paths could plausibly bring `FromStruct` close to it. The string path getters have the same weakness: about 82 ns per call from the split, schema lookup and key computation.

### 3.3 Re-addressing a container

`DataContainer` separates values (dense typed slices, `data[DataType]`) from addressing (a `positions` map from the 64-bit key to a slice index). Moving a document between two layouts is a rewrite of its keys. Ten fields, different ordinals and descriptors in the two layouts:

| Method | Time | Allocs |
| --- | --- | --- |
| new key index, reuse value slices and backing buffer | 233 ns | 3 |
| same, in place (per remap) | \~290 ns | 0 |
| copy value by value into a fresh container | 929 ns | 16 |
| for scale: the struct round trip (bind + `FromStruct`) | \~14,400 ns | \~170 |

Caveats: excluded values stay in the shared slices and backing buffer until release, so a field that must not escape (a password hash in a public projection) needs a copy by value or an explicit clear. The descriptor half of the key must be rewritten with the address, the `DataType` of each pair must match, and ownership moves (the source must not be used afterwards). Arrays of objects hold child containers with their own layouts, so any translation table must recurse. Validation against the destination schema and the metadata checksum must run after the translation. Measured on a synthetic container, not through a real request.

## 4. Schema evolution findings

### 4.1 How addresses are built

- A key is `descriptor << 32 | datapoint`. The 32-bit descriptor holds a 4-bit type, **6-bit schema index (max 64 schemas)**, **7-bit field index (max 128 fields per schema)**, a 6-bit child schema index, a 2-bit kind and the flags `required`, `hasDefault`, `deprecated`, `unique`, `terminal`, `nullable`, `recursive`. The datapoint holds a null flag, the type and a 27-bit address.
- Fields are **sorted by id**. `_id_` and `_metadata_` must sort first. Because fields are keyed by UUIDv7 ids, a later id means a later field.
- Root-level addresses are `FieldStart + FieldIdx` (range 1 to 2^14). Nested paths live in \[2^14, 2^27): every non-terminal field gets its own sub-block sized exactly to its subtree footprint, interleaved in field order.
- Because the **flags are part of the key**, changing a field's `required` or `nullable` changes its key even when its position does not.
- The binary wire format stamps a schema version in each packet header (8 bits plus 2 epoch bits, 1024 versions), with dense and sparse packets. A decoder is expected to pick the layout by version. Persistence in sqlite marshals JSON, so addresses are not stored there.

### 4.2 Stability experiment

Same compiled schema, then controlled changes (test: `core/document/address_stability_test.go`, in the bundle):

| Change | Existing addresses |
| --- | --- |
| recompile ×200; shuffle JSON key order ×200 | no change |
| rename a field (same id) | no change |
| append a root field with a later id | no change |
| append a nested field to the last nested object | no change |
| grow a nested object that precedes another object | **later sibling shifts** (16396 → 16397) |
| insert a field whose id sorts earlier | **everything after shifts** |
| remove a field | **everything after shifts** |
| projection as its own subset schema | **fields after the removed ones shift** |

### 4.3 The maintainer's assessment

The maintainer's view is that address calculations are **not deterministic** and the algorithm needs checking. That is recorded as devnote `addr-20261206-001`. The experiment above found **no run-to-run variation for a given schema**, so the two may refer to different things: the same schema giving the same addresses twice, or the same field keeping its address across schema versions. The second does not hold today. If the maintainer saw a real run-to-run variation, the exact case is needed. Not covered: other Go versions and platforms, concurrent compilation, schemas assembled by composition or linking, and the multi-step footprint rules.

### 4.4 Related existing pieces

- A `deprecated` flag exists on fields and in the descriptor (a bit only, no slot semantics).
- `definition.Diff` yields `FieldAdded`, `FieldRemoved` and `FieldModified` and feeds a semver `VersionBump`. A compatibility classification could extend it.
- `binding.ComputeLeafKey` and `binding.DescriptorForStep` are exported, so key computation from generated code is possible without new internals.

### 4.5 What other systems do (and what transfers)

| System | Mechanism | Relevance |
| --- | --- | --- |
| Protobuf / Thrift | explicit field numbers, `reserved` for numbers and names, never reuse, breaking-change checker (`buf breaking`) | ids already play the number role; add reserved, ordering rules and a checker |
| FlatBuffers / Cap'n Proto | append only, deprecate instead of remove, layout derived from ordinals | matches anansi's sorted-UUIDv7 layout for appends |
| Iceberg / PostgreSQL | recorded high-water mark; dropped columns stay as tombstones until an explicit rewrite | recorded state, plus a re-layout operation for tight budgets |
| Avro / schema registries | fingerprint, writer-schema resolution, compatibility modes | fingerprint and a compatibility classification at diff time |

## 5. Decisions

### 5.1 Maintainer's direction

- Add a `target` property to schema metadata: `'structs' | 'documents' | Array<'structs' | 'documents'>`.
- Typed documents (`type UserDocument struct { *document.Document }` with accessor methods) eliminate the need for `ModelCollection`; a similar collection can be implemented.
- Emit Go files containing DTO schemas generated from projections.
- A translation layer between the request envelope and the db shape is needed anyway: same bits, different addresses.
- Schemas and nested schemas gain an optional top-level `reserved` of type `Record<'field' | 'schema', Array<string>>`.
- Record that address calculation needs to be checked (done: `addr-20261206-001`).

### 5.2 Claude's proposals (not yet agreed)

- `target` at schema level with a per-projection override; default `'structs'` so existing schemas are unchanged; the array form emits both for incremental migration.
- Projections as **their own schemas** with generated key-translation tables; **no field masks**. A projection that excludes sensitive fields copies by value.
- **Generated accessors resolve keys from field ids at init** and keep them in package variables: no baked addresses, no per-call cost. This **revises** an earlier claim that a stable layout blocks typed documents.
- `reserved` entries are plain ids for removed terminal fields. If flat footprint packing is kept, entries for removed object fields need a size (`string | {id, size}`). With local addressing, ids alone would suffice.
- New ids must sort after every existing and reserved id (enforced in normalize and diff); removal is two steps (deprecate, then reserve).
- Nested growth: record a `capacity` per nested schema when first assigned, so growth within it does not shift siblings; exceeding it is flagged as layout-shifting. Local addressing is the cleaner alternative but means redesigning the address scheme and wire format.
- An explicit re-layout operation (new layout epoch, version bump, migration), because never-reused slots will exhaust 128 fields per schema.
- A layout fingerprint (ids, types, kinds, flags, indexes, capacities, reserved ids) and a compatibility classifier in `Diff` run in CI.
- Drop the 'lazy checksum' idea (see section 8).

## 6. Open questions

1. **Mixed versions.** Do older clients run against newer servers (rolling upgrades), or are deployments single-version and regenerated on every change? If single-version, stop after the id-resolved accessors, the classifier and the fingerprint, and defer reserved, capacity and re-layout.
2. **Nondeterminism.** What exactly was observed (section 4.3)?
3. **Nested growth.** Capacity or local addressing? Count how often nested schemas grow in hestia's schemas before deciding.
4. **Checksum.** Who consumes `_metadata_.checksum`, including clients? Compute it once when content is final rather than on every `FromStruct`.
5. **Concurrency contract** for documents (is read-only sharing safe?) and the cache design: immutable, unpooled documents are the leading idea.
6. **Envelope schema.** Where does the layout of the request envelope (`arguments`, `payload`, `context`, `modifiers`) live once DTO schemas are generated from projections?
7. **Typed API shape.** Presence versus zero values (`Has…` methods), setters without errors and validation at the boundaries, nested views, arrays of objects.
8. **Sensitive fields.** How does codegen know that a projection excludes a field that must not survive a remap (an attribute, or a copy-by-value rule for any exclusion)?

## 7. Plan

Each step is gated by a measurement. Structs stay the default until the end.

| Step | Work | Gate |
| --- | --- | --- |
| 0 | Answer open questions 1 and 2. | decisions recorded |
| 1 | Prototype typed documents on `orders` and `users` behind `target`, with keys resolved by id at init. Benchmark end to end through real persistence. | clearly faster than the struct path; no lifetime bugs in the test suite |
| 2 | Compatibility classifier in `Diff`, a CI check, the layout fingerprint. If mixed versions are needed: `reserved`, ordering rules, deprecate-then-reserve. | append-stability proven by property tests over random evolution sequences |
| 3 | Projections as own schemas with generated remap tables; envelope DTO schemas generated from `input` tags. | request → collection is a remap; sensitive exclusions copy by value |
| 4 | Typed collection replacing `ModelCollection`: cache of frozen documents, projections as shape reads, patch documents for partial updates. | feature parity with the cache and shape operations |
| 5 | Migrate hestia system services one at a time using `['structs','documents']`; flip the default for new schemas. | no struct output paths left |
| 6 | Only if needed: nested capacity or local addressing, and the re-layout operation. | decided from the growth count in question 3 |

Independent and small: precompute the metadata paths and memoise path resolution (about half of `FromStruct`'s allocations). They also speed the path getters. A compiled struct write plan is not worth building if structs become the minority path.

Projected, **not measured**: the typed path should bring the chain from about 28 µs to about 16 µs and cut allocations from 259 to roughly a hundred, based on the hops above.

## 8. Risks and corrections

Risks:

- **Lifetime.** Pooled documents are released and nilled, so a wrapper that outlives its owner breaks; structs are GC-safe.
- **Cache and concurrency.** `ModelCollection` caches model instances with `AutoLoad`. Pooled, mutable documents cannot be shared there as they are.
- **Ergonomics.** No struct literals, `==` or `json.Marshal`; accessor-heavy code in handlers and tests.
- **Budgets.** 128 fields per schema, 64 schemas, 1024 wire versions, and 2^14 / 2^27 address space; tombstones never give slots back.
- **Sensitive data** can survive in remapped containers (section 3.3).
- **Two code paths** during the migration.

Corrections to earlier statements:

- I said the result document pays for a checksum the response never uses. **That is unverified.** I found no internal consumer (only an accessor and the `required` rule), but `_metadata_` may reach clients. Typed documents avoid the redundant recompute anyway.
- I said a stable layout blocks typed documents. With keys resolved by id at init, it does not.
- The maintainer's nondeterminism assessment and my finding of determinism per schema are both recorded and unresolved.

## 9. Repositories and artifacts

**go-anansi v8.13.0** already contains the earlier tooling commits (exported `cli` package, `LoadConfigOver`, `ErrNoSchemas`, the header-order fix, and `--check` / `--dry-run` writing nothing).

**`go-anansi-address-notes.bundle`** (branch `docs/address-notes`, one commit, 861efdd on 631a2ca = v8.13.0). Comment-only changes plus a test:

- `addr-20261206-001` (issue, high): review address assignment before generating addresses into code.
- `addr-20261206-002` (todo, high): the `reserved` field, with its open points.
- `addr-20261206-003` (context): a container can be re-addressed without moving values.
- `core/document/address_stability_test.go`: characterization tests; flipping an expectation makes it fail.

**`analysis/`** holds the experiments behind sections 3 and 4: `roundtrip_bench_test.go` with `bench_runs.txt`, `address_stability_experiment_test.go` with `address_stability_results.txt`, and `container_remap_experiment_test.go` with `container_remap_runs.txt`.

**Adjacent, not part of this topic:** `hestia.bundle` (branch `feat/embed-anansi-cli`, base e339265) adds built-in anansi commands and `hestia sync` to hestia. It still needs the go-anansi bump: `go get github.com/asaidimu/go-anansi/v8@v8.13.0 && go mod tidy`. `go-anansi.bundle` is now redundant (merged). `superseded/` holds older material.

Key code locations:

- go-anansi: `core/document/` (`document.go`, `pool.go`, `bind*.go`, `model.go`, `getters.go`); `core/persistence/collection/model_collection.go`; `core/container/` (`data_container.go`, `data_point.go`); `core/schema/definition/` (`address.go`, `compiled.go`, `diff.go`); `core/schema/binding/address.go`; `core/encoding/anansi` and `todo/anansi_encoding.md`; `codegen/golang` (projection parsing).
- hestia: `core/runtime/dispatch/` (`HandleDocument`, `bind.go`); `core/system/users/` (a real service with projections in `model/users.schema.json`).

## 10. Reproducing the measurements

With Go 1.27 and a normal module proxy:

1. Copy `roundtrip_bench_test.go` into `core/document/` and run `go test -run '^$' -bench 'Hop_|Access_|Chain_' -benchtime=1s -count=6 ./core/document/`.
2. Copy `container_remap_experiment_test.go` into `core/container/` (it is an in-package test) and run `go test -run TestRemapPreservesValues -bench 'Remap_' -count=6 ./core/container/`.
3. Run the address tests from the bundle: `go test -run TestAddressStability -v ./core/document/`.
4. For the `FromStruct` profile, add `-cpuprofile` or `-memprofile -memprofilerate=1` to step 1 and inspect with `go tool pprof -top`.

In the sandbox where this was produced the module proxy was unreachable, so builds used a throwaway modfile with GitHub mirrors; none of that is needed on a normal machine.
