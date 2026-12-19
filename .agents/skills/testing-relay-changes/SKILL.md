---
name: testing-relay-changes
description: Tests MEV-Boost relay and Builder API changes using the repository's HTTP mock relays and fork fixtures. Use for relay selection, registration, payloads, timing deadlines, mux routing, JSON/SSZ, or Gloas authentication changes, not prose-only or unrelated CLI-help edits.
---

# Testing relay changes

Use the existing local harness, without live relays or an external devnet. Read the root AGENTS.md for toolchain, Make targets, and CI checks.

## Choose the existing scenario

- `server/service_test.go`: `newTestBackend`, router requests, best-bid selection, slot deadlines, timing games, payload V1/V2 behavior, and fork fixtures.
- `server/register_validator_test.go`: registration validation, forwarding, and JSON/SSZ cases.
- `server/gloas_test.go` and `server/types/gloas/*_test.go`: request authentication, single-builder routing, signing, encoding, and deadline behavior.
- `server/mux_test.go` and `cli/config_test.go`: validator-specific relay configuration, parsing, and live reload.
- `server/mock/mock_relay.go`: existing handler overrides, response delays, and JSON/SSZ response controls. Extend these only when the test needs behavior they cannot express.

## Preserve the protocol boundary

- Exercise the affected HTTP request through the existing router helpers where available. Assert status, response headers, and decoded response content or forwarded data relevant to the change.
- Choose inputs that distinguish the intended behavior from the likely regression: different bid values for selection; a delayed relay on the other side of the deadline; valid and invalid authentication; or distinct default and mux relays.
- `newTestBackend` places slot 1 near the current time. Keep slot and genesis time consistent; otherwise a bid test can exercise late-request rejection instead of relay selection.
- Legacy getHeader queries relays and selects a bid. Gloas authenticates requests and forwards them to the matching builder. Do not apply one path's routing or signature rules to the other.
- For encoding or fork changes, reuse `testdata/signed-blinded-beacon-block-*.json` and existing JSON/SSZ cases; run the affected fork and an unchanged fork as a compatibility control.
- For a bug fix, run the focused regression against the unchanged behavior and then the fix. Keep assertions on observable behavior rather than private helper call order.

## Run and report

Run the affected package test first, for example `CGO_ENABLED=0 go test ./server -run '^TestGetPayloadForks$' -count=1`. Follow the root guidance for broader checks and race testing. Report which protocol cases were exercised and any unverified cases; do not describe a mock-relay test as full client integration.
