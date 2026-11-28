# Changelog

All notable changes to Miniform are documented here.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and releases follow [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.4.0] - 2026-11-29

Existing SQLite data, attachments, and production sessions carry over without a migration.

### Changed

- Upgrade Cartridge to 1.9.1 and serve requests with Go's HTTP server.

## [0.3.5] - 2026-11-28

No database migration is required.

### Security

- Build and test Miniform with Go 1.27.4, which fixes [GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859)
- Update Go networking and cryptography dependencies, including the fix for [GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860)

### Changed

- Document SMTP acceptance, sender authentication and alignment, spam wrappers, and verification of inbox delivery and forwarding
- Update the CodeQL and Docker registry login actions

## [0.3.4] - 2026-11-05

No database migration or SMTP configuration change is required. Inbox placement still depends on the receiving mail system.

### Fixed

- Generate a unique `Message-ID` on outgoing notifications instead of relying on receiving mail servers to add the missing header

## [0.3.3] - 2026-10-22

No database migration is required. Invalid submitted Reply-To values are omitted; configured recipients remain strictly validated.

### Fixed

- Preserve notifications when a field-derived Reply-To is absent or invalid by omitting that optional header; recipient validation remains strict
- Normalize whitespace and control characters in rendered subjects into a single header value instead of dropping notifications for multiline submitted names

## [0.3.2] - 2026-10-22

No database migration is required. Clients must send uncompressed HTTP request bodies. Upload field names and filenames are limited to 200 bytes each and count toward the submission payload budget.

### Changed

- Updated Go to 1.27.3 across source requirements, CI, and pinned container builders
- Updated Cartridge to v0.17.0 within its Fiber-based API series; removed its unused Inertia dependency
- Updated compatible Go dependencies, Playwright to 1.64.1, pinned GitHub Actions, and container image digests; refreshed bundled dependency licenses

### Security

- Updated fasthttp to v1.76.0 for HTTP framing, multipart parsing, and connection-handling fixes
- Updated Matcha to v0.17.0 to drop the NET_RAW capability from managed application containers
- Reject compressed request bodies before parsing; clients must send uncompressed bodies with no `Content-Encoding` header or `identity`
- Limit upload field names to 200 bytes and include upload field names and filenames in the submission payload budget
- Recheck authenticated credentials atomically when registering sessions so a concurrent password or email change invalidates an in-progress login

## [0.3.1] - 2026-10-05

No database migration is required. Previously rounded JSON numbers cannot be recovered without their original input.

### Changed

- Updated Go to 1.27.1 across source requirements, CI, and pinned container builders
- Updated compatible Go modules, Playwright, Tailwind 3.4, pinned GitHub Actions, container digests, and analysis tools; refreshed the bundled dependency licenses

### Fixed

- Preserved JSON integers and decimals without floating-point rounding through HTTP and CLI submission creation, CLI output, email templates, and webhook delivery
- Retried Turnstile client timeouts, including response-body timeouts, and reported exhausted attempts as service unavailability while preserving caller cancellation
- Preserved explicit image-update behavior with the new Matcha version: reload and database restore use local images, and update pulls images before stopping the application
- Restored local lint checks with Go 1.27 by updating golangci-lint and deadcode
- Excluded local tool caches from the container build context
- Aligned the security support table with the current 0.3 release series

### Security

- Updated the E2E toolchain's transitive `undici` dependency to resolve its outstanding security advisories

## [0.3.0] - 2026-07-31

### Added

- Added a supported Docker Compose deployment with loopback-only publishing, persistent storage, a pinned image, and a required stable session secret
- Added authenticated, filter-aware CSV exports for up to 10,000 inbox entries with deterministic field columns and spreadsheet-formula protection
- Added automatic honeypot injection to generated and custom Starter HTML without duplicating an existing field

### Changed

- Updated the Go networking and cryptography modules, Playwright E2E runner, and pinned GitHub Actions to their current compatible releases

### Fixed

- Preserved SMTP usernames and passwords byte-for-byte so valid credentials containing leading or trailing whitespace continue to authenticate
- Kept email notifications deliverable when a public submission omits an optional field referenced by its subject or body template
- Prevented confirmed SMTP deliveries from being retried when only the final `QUIT` reply is lost
- Reloaded each claimed email and webhook configuration immediately before delivery so a batch cannot use an earlier recipient, route, or credential snapshot

### Security

- Bounded CSV export payload data and distinct columns so attacker-controlled submissions cannot make an administrator exhaust application memory during export
- Preserved webhook HMAC keys byte-for-byte so whitespace cannot alter a signature or silently disable signing
- Updated `node-tar` to `v7.5.22` to resolve its unbounded-recursion advisory in the E2E toolchain

## [0.2.3] - 2026-07-24

### Changed

- Redesigned the administrative interface around an open paper-and-ink layout with restrained moss accents, flatter sections, and a simplified navigation shell
- Simplified sign-in, endpoint, inbox, workspace, delivery, and safeguard screens by removing decorative status copy, nested cards, duplicate dividers, and sidebar route markers
- Moved Starter HTML to the end of endpoint create, edit, and detail workflows and stacked webhook and email configuration into one readable column
- Added the Impeccable product and design references used to keep future interface work aligned with the Field Notebook direction

### Fixed

- Standardized text fields and selects at a readable 44-pixel height with consistent padding, line height, focus treatment, and room for native select indicators
- Allowed the local Impeccable preview connection in development CSP without relaxing production security headers

### Security

- Updated `golang.org/x/text` to `v0.39.0` to resolve `GO-2026-5970`

## [0.2.2] - 2026-07-21

### Added

- Opt-in file uploads with signature-based MIME validation, random storage names, scalar/body/concurrency bounds, and a configurable persistent upload quota
- Nonce-based CSP, HSTS, no-store administrative responses, browser security headers, global abuse limits, and Railway-aware client IP resolution
- Server-tracked session hashes with logout revocation and account-wide invalidation after password or email changes

### Changed

- Reduced public upload scope to one 5 MiB JPG, PNG, GIF, WebP, PDF, TXT, or CSV file per submission
- Required Turnstile before a field-derived email recipient can be enabled; unsafe legacy delivery rows are disabled during migration
- Restricted wildcard origin policies from authorizing absolute redirect destinations

### Security

- Bounded anonymous request memory and storage growth, removed dangerous active-document upload types, and prevented public recipient fields from becoming an SMTP relay primitive

## [0.2.1] - 2026-07-21

### Fixed

- Redirected legacy `/favicon.ico` requests to the bundled SVG mark instead of logging a browser-generated 404

## [0.2.0] - 2026-07-21

### Added

- Data-backed email previews for unsaved notification templates, addresses, subjects, HTML, and text fallbacks without SMTP delivery

### Changed

- Reused one domain renderer for both preview and background SMTP delivery

### Security

- Isolated rendered email HTML in a sandboxed iframe and prevented preview responses from being cached

## [0.1.0] - 2026-07-21

### Added

- Open-source governance, contribution, support, security, and release policies
- Reproducible quality, security, and release automation
- Apple Container development workflow
- Repository-scoped skills for architecture, testing, and maintenance conventions
- Deterministic administrative CLI for accounts, forms, submissions, files, delivery events, mailers, captcha profiles, and effective configuration
- Managed database backup, update, reload, and interactive restore workflows with serialized deployment operations and compensating rollback
- Explicit application, database, logger, request, and background-job lifecycle ownership with graceful shutdown and WAL checkpoints
- Crash-recoverable upload staging and deletion quarantine, including startup reconciliation against committed database state
- Browser acceptance coverage for onboarding, form management, native submissions, settings, error recovery, and logout history
- A complete submission guide for native HTML, `fetch`, JSON, file uploads, and `curl`
- An opt-in stress suite for HTTP ingestion, SQLite contention, uploads, webhook and SMTP delivery, transient email retries, graceful restart, and idle/load resource budgets
- A Railway deployment manifest and persistent-volume installation guidance
- Per-form plain-text or escaped HTML email notifications with text fallback and multiple SMTP recipients
- Multiple independent email notifications per form with static or field-derived recipients and Reply-To, configurable subjects and text/HTML templates, and per-notification delivery events

### Changed

- Rebranded the application and source tree as Miniform
- Removed commercial licensing gates while preserving self-hosted functionality
- Standardized transactional email delivery on SMTP
- Simplified configuration, email recipients, and Turnstile profiles while preserving supported legacy schemas and stored values through compatibility migrations
- Required replacement of the generated first-run password before the rest of the operator workspace becomes available
- Removed the first-party browser SDK and its stored preference, CLI flags, admin controls, asset route, and duplicate lifecycle; native HTML and direct HTTP are the only public submission contract
- Made the Apple Container development lifecycle use a writable persistent volume, migrate legacy project storage on first use, and fail health checks when the container is absent or stopped
- Removed the CLI form-list N+1 query by reusing the delivery records loaded by the domain list operation
- Removed client-side syntax highlighting, excluded Tailwind source from production binaries, and dropped unused container timezone data
- Restricted releases to stable `vMAJOR.MINOR.PATCH` tags whose commits belong to `main`; unattended deployment updates are disabled

### Fixed

- Preserved legacy users, forms, settings, mailers, captcha profiles, delivery references, origins, and canonical timestamps during migration
- Prevented multiple application processes, background workers, or deployment replacements from sharing one SQLite database during lifecycle transitions
- Added delivery claims with expiring leases and compare-and-set completion so webhook and SMTP work can be retried without stale workers overwriting state
- Made upload creation and deletion atomic with database outcomes and recoverable after interruption
- Rejected empty submissions while retaining honeypot-only spam handling and file-only submissions
- Re-rendered actionable admin validation and reference conflicts instead of returning plaintext or leaving dormant error branches
- Prevented HTMX from retaining authenticated pages after logout and made browser-visible `4xx` and `5xx` recovery deterministic
- Restored attachment downloads, repeated settings navigation, and Turnstile verification
- Hardened installer, backup, restore, release binary, SBOM, and image-tag lifecycles against partial or ambiguous completion
- Preserved SMTP cancellation as `context.Canceled` when connection teardown races with deadline or protocol I/O
- Made public rate-limit failures follow the same `{ok:false,error}` JSON contract as submission errors

### Security

- Prepared private vulnerability reporting, dependency scanning, secret scanning, and least-privilege workflows
- Enforced token, origin, captcha, honeypot, input-count, body-size, file, rate-limit, and trusted-proxy boundaries on public submissions and login
- Stopped secret form values and legacy HTMX history from being reflected or retained in browser state
- Rejected symlinked or non-normalized container storage paths before privileged ownership changes and restored safe ownership without following links
- Required an operator-installed, running Docker Engine instead of executing a mutable remote installer as root
- Added signed local release tags, release-source ancestry checks, checksums, SBOMs, provenance, and architecture-specific binary execution tests

[Unreleased]: https://github.com/matteodante/miniform/compare/v0.4.0...HEAD
[0.4.0]: https://github.com/matteodante/miniform/compare/v0.3.5...v0.4.0
[0.3.5]: https://github.com/matteodante/miniform/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/matteodante/miniform/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/matteodante/miniform/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/matteodante/miniform/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/matteodante/miniform/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/matteodante/miniform/compare/v0.2.3...v0.3.0
[0.2.3]: https://github.com/matteodante/miniform/compare/v0.2.2...v0.2.3
[0.2.2]: https://github.com/matteodante/miniform/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/matteodante/miniform/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/matteodante/miniform/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/matteodante/miniform/releases/tag/v0.1.0
