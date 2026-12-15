# Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/).

Local Eml has applied to the SignPath Foundation program to sign its Windows programs, `local-eml-windows-amd64.exe` and `local-eml-windows-arm64.exe`. Releases made before signing starts are not signed.

## How releases are signed

- Every Windows program is built from this repository's source by [GitHub Actions](https://github.com/hwhang0917/local-eml/actions/workflows/release.yml), on GitHub's own machines, when a signed version tag is pushed.
- Only programs built that way from Local Eml's own source are signed. Nothing built elsewhere is signed.
- Every signing request is approved by hand before the release is published.

## Team roles

Local Eml has one maintainer, who holds every role:

| Role | Who |
|---|---|
| Committers and reviewers | [hwhang0917](https://github.com/hwhang0917) |
| Approvers | [hwhang0917](https://github.com/hwhang0917) |

Changes from outside contributors arrive as pull requests and are reviewed before they are merged.

## Privacy policy

This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it.

Local Eml only connects to places you set up or ask for, such as your mail servers, your buckets and remote images you choose to load, and to GitHub to check for updates, which you can turn off. [Network connections](./network) lists every connection it can make, and **Offline mode** blocks them all. See [Privacy and your data](./privacy) for what is stored and where.
