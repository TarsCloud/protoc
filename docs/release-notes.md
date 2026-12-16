# tarsc 2.0.0-dev draft release notes

[中文](release-notes.zh.md) · [Migration and rollback](migration.md) · [Reproduction](../test/compat/README.md)

Local candidate tested on 2026-12-15. No published release, default switch version or legacy support end date yet. Installing the shared executable leaves project configuration intact. Retain the previous tools.

## Compatibility results

Old and new refer to the generator used for each endpoint. Runtime versions stayed fixed. Clients and servers ran in separate processes. Cross-language checks used candidate output, with a string Echo for new peers and the full matrix for the original four runtimes. Results cover the listed examples.

| Runtime | Old client → new server | New client → old server | Cross-language coverage and limits |
| --- | --- | --- | --- |
| C++ | Pass | Pass | Four-language matrix 16/16. All 22 headers differ with no missing declaration names. ABI unverified |
| Java 21 and Rust | Both pass | Both pass | Same matrix. 58 Java files and one Rust file matched embedded generator bytes |
| Go | Pass | Pass | Same matrix plus byte-vector Echo. Merging repeated modules may expose previously omitted definitions |
| Python 3.13 | Pass | Pass | Sync and async Hello. Both directions with Go passed. JSON float text may change. TUP v3 and JSON v5 passed over TCP |
| Node.js 24 and TypeScript 5.9.3 | Pass | Pass | JS and TS clients and servers exercised TARS and TUP. Both directions with Go passed for each. Legacy TS enabled esModuleInterop and disabled useUnknownInCatchVariables. Candidate compiled under strict checks |
| PHP 8.2 | Pass | Pass | Composer contracts, TARS v1 and TUP v3. Both directions with Go passed. TCP with TARSProtocol, without Swoole. Check signed char for the arm64 extension |

Kotlin has no independent mixed result. See [C#, Swift, Objective-C and independent tools](other-tools.md) for partial support. Three missing Web IDLs remain untested. Release requires clean checkouts, downstream SDK pins, platform CI, rollback records and linked runtime and documentation PRs. Retiring a generator requires observation after a stable release and a separate review.

## Executable SHA-256

Local source revision 4386fa4-dirty. These identify test logs only. Use a trusted matching lock for installation.

- macOS arm64 `a96828600566fa19d45d49faf8d74854c4553dec848017154fe9d926c207642a`
- Linux arm64 PHP `793c1360d0df628bb9f64d96e2da13b8aec9a7939b6daa3c41b70839ebc8f651`

The [offline rollback rehearsal](../test/compat/test_rollback.sh) restored the previous development build. The digest, hello.h and both mixed C++ calls passed. Stable release observation has yet to start.
