# Third-party notices

## OpenSpy

renwspy is a Go port of [OpenSpy](https://github.com/openspy) by its
maintainer and contributors: openspy-core (C++), openspy-web-backend (C#),
qr.service and natneg-helper (Go), webservices (Python),
bf2142-stella_stats, os-gamestats-web and gsa-motd-web (JavaScript) and
bf2142-snapshot-processor (C#). The wire formats, GameSpy crypto, service
behavior and the game catalog (converted from OpenSpy's Gamemaster
database) were ported from them. [What was ported](docs/upstream.md) lists
the correspondence and the deliberate differences.

The OpenSpy repositories carry no license file. Their maintainer, CHC,
gave permission in December 2026 for renwspy, including the code and data
ported from OpenSpy, to be licensed under the GNU General Public License,
version 3 (see [LICENSE](LICENSE)).

## Go modules in the image

The container image contains the `renwspy` binary, built from this repository
and these modules:

| Module | License |
| --- | --- |
| Go standard library and toolchain | BSD-3-Clause (`/licenses/Go-LICENSE.txt` in the image) |
| github.com/jackc/pgx/v5 | MIT |
| github.com/jackc/pgpassfile | MIT |
| github.com/jackc/pgservicefile | MIT |
| github.com/jackc/puddle/v2 | MIT |
| golang.org/x/sync | BSD-3-Clause |
| golang.org/x/text | BSD-3-Clause |

Tests also use github.com/stretchr/testify (MIT) and
github.com/santhosh-tekuri/jsonschema/v6 (Apache-2.0) and their
dependencies, which are not in the image.
