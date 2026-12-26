# Security

Please report vulnerabilities privately through
[GitHub security advisories](https://github.com/petrosxen12/spotui/security/advisories/new)
rather than a public issue. Fixes are made against the latest release.

spotui stores your Spotify tokens in `~/.config/spotui/token.json` (mode `0600`). If you think they
were exposed, remove spotui's access at <https://www.spotify.com/account/apps/> and log in again.
