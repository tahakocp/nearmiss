## 0.1.0 (2026-12-13)

First release.

- All-vs-all screening of GP/OMM CSV element sets: Hermite-interpolated SGP4 knots, sorted uniform grid, straight-line closest-approach test, golden-section TCA.
- SGP4/SDP4 from go-satellite with exact fractional epochs and a per-call record copy (safe across goroutines).
- Checks: python-sgp4 parity (0.27 m worst), all-pairs 1 s brute force (633/633), SOCRATES matched-element events (769/781).
- CLI binaries for Linux, macOS and Windows; WebAssembly build behind the browser demo.
