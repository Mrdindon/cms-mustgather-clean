# About this fork

This is a fork of [openshift/must-gather-clean](https://github.com/openshift/must-gather-clean), based on
`main` at `fa29971` (19 commits after `v0.0.5`). The work lives on the `cms` branch. The command line, the
configuration format and the report format are those of upstream; `README.md` and `DEV.md` are unchanged.

The goal is to make cleaning large must-gathers faster without changing what is obfuscated.

## Results

Measured on the three real must-gathers shipped in `test/files` (vSphere, GCP, bare metal: 290 MB, 10 792 files,
3 million lines), with a rule set of IP, MAC, Domain (6 domains), Keywords, 12 Regex and 19 omissions, on an
8-core machine:

| | upstream `main` / `v0.0.5` | this fork |
|---|---|---|
| 1 worker | 117 s | 13 s |
| 8 workers | 30 s | 4.3 s |

Memory use is unchanged (below 65 MB in both cases).

The cleaned tree is identical to the one upstream produces, file by file, and so are the replacements, their
counters and the omissions of `report.yaml`. This was checked with one worker on the rule set above and on
`examples/openshift_default.yaml`.

## Where the time went

Go's `regexp` package has no DFA: a pattern that does not start with a literal is tried at every byte of the
input. Almost every line of a must-gather contains nothing to obfuscate, yet each line went through every
pattern. Time per stage over the same lines, each stage measured alone:

| Stage | upstream |
|---|---|
| Domain (6 domains) | 71.6 s |
| IP | 35.3 s |
| 3 Regex rules without a literal prefix | 20.4 s |
| MAC | 6.7 s |
| Parsing YAML/JSON files as Kubernetes resources | 3.6 s, done twice |

## What changed

- **Prefilters** (`pkg/obfuscator/prefilter.go`). The regexp engine only runs where a match is possible:
  - IP and MAC patterns only run on the runs of characters they can match (digits and separators, hex digits
    and colons) that are long enough to hold an address.
  - A Domain pattern only runs on lines that contain the domain name.
  - A Regex rule only runs on lines that contain a literal every match must contain; the literal is derived
    from the syntax tree of the pattern.

  These never change what is matched. `prefilter_test.go` compares them against the plain patterns on random
  inputs.
- **Prescan pass.** It read (and decompressed) the whole input even when no obfuscator needs it, which is the
  case unless an `AzureResources` obfuscator is configured. It is now skipped in that case.
- **Kubernetes resource parsing.** A YAML or JSON file is only parsed when it can contain a resource of a kind
  that a `Kubernetes` omission names, i.e. when the name of that kind appears in it as a word. Files using a
  notation that can spell a string differently from its value (escape sequences, tags) are always parsed.
- **Sorted report.** Omissions, replacements and occurrences are sorted in `report.yaml`, so that the reports of
  two runs can be compared. With one worker two runs give the same file. With several workers the numbers given
  to consistent replacements still depend on which worker sees a value first.
- **I/O.** 64 KiB buffers, and lines are written without going through `fmt`.

## New: the `PEM` obfuscator

Obfuscation works one line at a time, so a `Regex` rule can't match a certificate that spans several lines, which
is how they appear in YAML. The `PEM` type masks the content of PEM blocks (certificates, keys, certificate
requests, ...) with `x` and keeps their BEGIN and END lines. The length of every line is preserved.

```yaml
config:
  obfuscate:
    - type: PEM
```

It finds blocks in three shapes:

- spanning several lines of a file, as in a YAML block scalar;
- on a single line, as in JSON and in logs (`-----BEGIN CERTIFICATE-----\nMIID...\n-----END CERTIFICATE-----`);
- base64 encoded, as in the `caBundle` of a webhook (`LS0tLS1CRUdJTi...`).

A block is only followed across lines as long as the lines look like a PEM body, so a BEGIN line quoted in a
description or cut in a log does not mask what comes after it. The report counts the blocks by label
(`CERTIFICATE`, `RSA PRIVATE KEY`, ...). It applies to file contents only, and it should come first in the list,
before obfuscators that could alter the lines of a block.

Without a `PEM` entry in the configuration the output does not change.

## New: `--progress`

With `--progress`, a line is written to stderr every second, and a last one when the input has been processed:

```
progress files=1109/10792 bytes=42344658/278445751
```

Both counters are about the input: files and bytes processed so far, out of those to process. Omitted files count
as processed, so the last line always reaches the totals, whatever is omitted. Bytes are counted as they are
read, so a large file moves the counter while it is being processed. Everything which is not a directory is a
file; only regular files have bytes.

## Leaks closed

These change the output on purpose; everything else is still byte-identical to upstream.

- **Domains are matched in any case.** With `example.com` configured, `API.EXAMPLE.COM` (a Kerberos realm, an
  Active Directory domain) and `api.Example.com` were left as they were. The configured name now matches however
  it is spelled, and all spellings share one replacement. The subdomain part is kept, as before.
- **`URLUserinfo` obfuscator** (new type, same name and output as upstream PR #126): masks the password of URLs
  that carry credentials, such as the proxy URLs of a `Proxy` resource. `http://user:secret@proxy:3128` becomes
  `http://user:****@proxy:3128`. The passwords are not written to the report.
- **`Regex` can keep its context.** When the pattern has a capture group named `obfuscate`, only that group is
  replaced: `client_secret: (?P<obfuscate>\S+)` turns `client_secret: abc` into `client_secret: xxx`, where a
  plain pattern replaces the key as well and leaves a line that is no longer valid YAML. Patterns without that
  group behave as before, whatever other groups they have.
- **Percent-encoded MAC addresses** (`52%3A54%3A00%3Aaa%3Abb%3Acc`, in query strings) are replaced, and share
  their replacement with the plain spelling.

```yaml
config:
  obfuscate:
  - type: URLUserinfo
  - type: Regex
    regex: 'clusterID"?: ?"?(?P<obfuscate>[0-9a-f-]{36})'
```

Not addressed: upper case IPv6 addresses and IPv6 addresses right after a `label:` are still missed (see
upstream PR #137).

## Fixes

- **Keywords were applied in random order.** The keywords of a `Keywords` obfuscator were applied in the
  iteration order of a Go map, which changes on every line. With two keywords where one contains the other
  (`mycluster-x7k2p` and `mycluster`), some lines had only the shorter one replaced and kept the rest of the
  longer one (`cluster-a-x7k2p`). Keywords are now applied from the longest to the shortest.
- **Unobfuscated lines on stdout.** A line with invalid UTF-8 was printed as-is, before obfuscation. Only its
  length is logged now, at verbosity 1.
- **Files left open.** The input and output files of `.gz` and `.tgz` files were never closed.
- **Data race** in `NoopOmitter`, which is shared by the prescan workers.

## Building

Go 1.26 or later; dependencies are vendored.

```sh
GOFLAGS=-mod=vendor go test -race ./pkg/... ./cmd/...
GOFLAGS=-mod=vendor go build ./cmd/must-gather-clean
```

## License

Apache License 2.0, as upstream (see `LICENSE`). The files changed by this fork are those listed by
`git diff upstream/main...cms --stat`.
