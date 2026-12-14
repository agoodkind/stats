# GitHub stats in Go

<p>
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/column_left.svg#gh-dark-mode-only" /><img align="top" width="415" alt="GitHub statistics and top repositories" src="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/column_left.svg" /></picture>
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/column_right.svg#gh-dark-mode-only" /><img align="top" width="415" alt="Languages used" src="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/column_right.svg" /></picture>
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/contributions_3d.svg#gh-dark-mode-only" /><img align="top" width="834" alt="3D contribution graph" src="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/contributions_3d.svg" /></picture>
<picture><source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/snake.svg#gh-dark-mode-only" /><img align="top" width="834" alt="Snake eating the contribution graph" src="https://raw.githubusercontent.com/agoodkind/agoodkind/main/generated/snake.svg" /></picture>
</p>

`stats-gh` is a Go CLI that collects GitHub profile statistics and writes four SVG images for your profile README. Every aggregation rule, scoring weight, and display option is driven by `config.toml`.

## Outputs

| File | Contents |
| ---- | -------- |
| `generated/column_left.svg` | Two stacked cards. The first shows totals for stars, forks, contributions, changed lines, views, and repositories. The second shows your top repos with their language, description, star count, and last push. |
| `generated/column_right.svg` | Language breakdown across your active owned repos, with outside repos as an option. Percentages are compressed to keep smaller languages visible. The card grows to match the height of the left column. |
| `generated/contributions_3d.svg` | One block for each day of the last year. Taller blocks mean more contributions, on a square-root scale. |
| `generated/snake.svg` | An animated snake that eats every day with contributions and then starts again. It stays still for visitors who reduce motion on their device. |
| `generated/views_history.json` | Persisted profile-view counter plus per-repo daily traffic counts; the bot commits this alongside the SVGs so the views number accumulates across runs. |
| `diagnose` subcommand stdout | One line per repository with the inclusion reason and recency weight. Not committed; for debugging. |

## Configuration knobs

Every section is optional; defaults below are applied to anything you omit.

### `[github]`

| Key | Default | Effect |
| --- | --- | --- |
| `token` | env `GH_TOKEN` then `GITHUB_TOKEN` | PAT used for every GitHub API call. `GH_TOKEN` takes priority so a personal token overrides the limited GitHub Actions default. |
| `actor` | env `GH_ACTOR` then `GITHUB_ACTOR` | GitHub login the stats are computed for. |

### `[logging]`

| Key | Default | Effect |
| --- | --- | --- |
| `level` | `"INFO"` | slog level: `DEBUG`, `INFO`, `WARN`, `ERROR`. |

### `[recency]`

Each commit you authored is weighted as `max(floor, 0.5 ^ (commit_age / half_life))`. The weighted sum drives the top-repos score and scales each repo's language-byte contribution. Language bytes are also multiplied by your share of the repo's default-branch commits, and a repo without commits that you authored does not count toward languages.

| Key | Default | Effect |
| --- | --- | --- |
| `half_life` | `"3y"` | How long a commit takes to count for half. Accepts `"<years>y"` or any `time.ParseDuration` string (`"180d"`, `"8760h"`). Larger = older commits count more. |
| `floor` | `0.05` | Per-commit weight floor: a commit can never count for less than this. Set to `1.0` to disable recency entirely; `0` to let old commits go to zero. |

### `[owned]`

Inclusion rules for the public repos you own. A repo that fails any rule gets dropped from the Stars / Forks / "Public repos I own" counts, the language stats, and the top-repos cards.

| Key | Default | Effect |
| --- | --- | --- |
| `exclude_archived` | `true` | Drop archived repos. |
| `exclude_disabled` | `true` | Drop disabled (suspended) repos. |
| `exclude_forks` | `true` | Drop repos you forked from someone else. |
| `require_languages` | `true` | Drop repos GitHub has no language data for (typically empty repos). |
| `excluded_repos` | `[]` | Full `owner/name` strings to drop. |
| `excluded_langs` | `[]` | Case-insensitive language names to drop from the language chart. |
| `excluded_repo_langs` | `[]` | Case-insensitive `owner/name:language` entries. Each one drops a single language of a single repo, such as generated code copied from another project. |

### `[contributed]`

External repos you've committed to but don't own (GitHub's `repositoriesContributedTo` set). External repo *names* never render in any SVG — only aggregate numbers and language bytes can flow through.

| Key | Default | Effect |
| --- | --- | --- |
| `include` | `"all"` | `"all"` includes private (SSO-gated) externals in the "Open-source repos I contribute to" tally. `"public-only"` filters them out. |
| `include_in_loc` | `true` | Sum external commit additions/deletions into "Lines of code changed". Requires the PAT to be SSO-authorized for the org for private externals. |
| `include_in_languages` | `true` | Roll external repos' language bytes into the Languages chart (e.g. a Ruby work repo lifts the displayed Ruby %). |

### `[top_repos]`

The card grid.

| Key | Default | Effect |
| --- | --- | --- |
| `limit` | `6` | Number of cards rendered. 2 columns wide, so an odd number leaves the last row half-empty. |
| `star_coefficient` | `2.0` | `score = log10(1 + weighted_commits) + star_coefficient * log10(1 + stars)`. Higher → popularity outliers dominate; `1.0` balances commits and stars; `0` ignores stars entirely. |

### `[languages]`

| Key | Default | Effect |
| --- | --- | --- |
| `compression` | `"sqrt"` | Curve applied to weighted byte totals before percentages are computed. `"linear"` shows raw ratios (one dominant language stays dominant). `"sqrt"` makes smaller languages visible. `"log"` is the most aggressive flattening. |

### Views Counter

The views number on the Overview is the current Komarev profile-view badge count plus every repository traffic daily count persisted in `generated/views_history.json`. GitHub's traffic API only exposes the trailing 14 days, so the bot still commits the history file after each run.

### Full example

```toml
[github]
actor = "agoodkind"

[logging]
level = "INFO"

[recency]
half_life = "3y"
floor = 0.05

[owned]
exclude_archived = true
exclude_disabled = true
exclude_forks = true
require_languages = true
excluded_repos = []
excluded_langs = []
excluded_repo_langs = []

[contributed]
include = "all"
include_in_loc = true
include_in_languages = true

[top_repos]
limit = 6
star_coefficient = 2.0

[languages]
compression = "sqrt"
```

## Commands

```bash
go run ./cmd/stats-gh -config ./config.toml generate    # write SVGs to generated/
go run ./cmd/stats-gh -config ./config.toml diagnose    # print per-repo inclusion decisions
go run ./cmd/stats-gh -config ./config.toml version     # print build version
make build                                               # lint + format gates, then compile
make generate                                            # shorthand for the generate command
```

## Daily updates

The [profile repository](https://github.com/agoodkind/agoodkind) runs `generate` every day and commits the SVGs and the views history to its own `generated/` folder.

## Attribution

This project derives from [`jstrieb/github-stats`](https://github.com/jstrieb/github-stats) by Jacob Strieb and keeps the project under the GNU General Public License v3.0.

Two other projects inspired the contribution images, which use original code here: [`Platane/snk`](https://github.com/Platane/snk) for the snake and [`yoshi389111/github-profile-3d-contrib`](https://github.com/yoshi389111/github-profile-3d-contrib) for the 3D graph.
