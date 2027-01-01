---
title: With the latency profile, the sandbox costs nothing you can measure
description: The worst-case delay of a program in a capsule with the latency profile beside the same program directly on the host, how it was measured, and what has not been measured yet.
---

# With the latency profile, the sandbox costs nothing you can measure

With the latency profile a program gets dedicated cores, locked memory, huge pages and its own network card. Worst-case delay over 120 seconds, on a bare-metal Xeon E3-1245 v5 with every other core kept busy:

| Where the program ran | Busy polling | Wake-up |
|---|---|---|
| Directly on the host, isolated core | 23 µs | 20 µs |
| In a capsule, latency profile | 20 µs | 14 µs |
| On the host, shared core | 11,686 µs | 1,930 µs |
| In a capsule, shared cores | 8,001 µs | 2,376 µs |

Measured with `oslat` and `cyclictest`; `test/bench-latency.sh` repeats it on your hardware. DPDK also runs in a capsule, with the kernel out of the network path. One machine and one network card so far, and nothing yet measured across a wire: the [release notes](https://github.com/efops/capsule/blob/main/CHANGELOG.md) list every limit.
