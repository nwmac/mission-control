---
name: release-dates
description: Read and set the release dates of Mission Control software projects (the Rancher extension in this repository), such as release, code freeze, bug complete and feature complete for each GitHub milestone. Use when asked to put release schedules into Mission Control, for example from a web page, a document or a list of dates.
---

# Release dates in Mission Control

Mission Control keeps its software projects as `SoftwareProject` resources
(`softwareprojects.workbench.cattle.io`) in the Rancher `local` cluster. Each project's
`spec.releaseDates` lists dates for its GitHub milestones. The Mission Control UI shows them on
the project's Releases page and on the Schedule, and works out warnings and forecasts from them.

Change them only with `scripts/release_dates.py`. It changes nothing but the milestones you give
it. All changes to a project are saved together, and the save is retried if someone else changed
the project meanwhile. A hand-made `kubectl patch` or `kubectl apply` replaces the whole list and
can lose other people's dates.

## The dates of a milestone

| Field | Meaning |
|---|---|
| `milestone` | The milestone's title, exactly as on GitHub, such as `v2.16.1` |
| `date` | The release date. Leave it out to use the milestone's due date on GitHub |
| `codeFreeze` | Code Freeze |
| `bugComplete` | Bug Complete |
| `featureComplete` | Feature Complete |

- Dates are `YYYY-MM-DD` calendar dates, with no times or time zones.
- Every date is optional. Give only the ones the release has. Many releases have just a release date.
- Each key date must be on or before the release date.
- A `codeComplete` field also exists. The UI no longer offers it, so don't use it unless asked.

## What you need

- `kubectl`, pointed at Rancher's `local` cluster, with `get` and `update` on `softwareprojects` in
  the namespace. Reading milestones from GitHub also needs `get` on `services/proxy`.
- The namespace: `workbench` normally, `workbench-dev` for the development setup. Pass it with
  `-n`. Pass `--context` or `--kubeconfig` if needed.

## Steps

1. **Find the project.**

   ```sh
   python3 scripts/release_dates.py -n workbench projects
   ```

   This prints each project's resource name, display name, code repository and issue repository.
   Use the resource name (the first column) from now on. Match a release to a project by its
   repository or display name, and ask if you are not sure.

2. **See its milestones and the dates it has now.**

   ```sh
   python3 scripts/release_dates.py -n workbench milestones dashboard
   ```

   This lists every milestone on GitHub with its due date (`githubDueOn`), the release date in use
   (`releaseDate`, and `releaseDateFrom` = `github` or `workbench`) and its key dates. Only
   milestones in this list can have dates. If the page you read names a release that isn't here,
   report it instead of making up a milestone title. A title that is nearly the same, such as
   `2.16.1` against `v2.16.1`, is the same release: use the title from this list.

   `show dashboard` prints only what was set in Mission Control.

3. **Write the changes as JSON**, one entry per milestone:

   ```json
   [
     {"milestone": "v2.16.1", "date": "2026-12-15", "codeFreeze": "2026-12-01",
      "bugComplete": "2026-11-27", "featureComplete": "2026-11-06"},
     {"milestone": "v2.15.7", "codeFreeze": null},
     {"milestone": "v2.14.9", "remove": true}
   ]
   ```

   - **Fields not given** stay as they are.
   - **`null`** takes one date away.
   - **`"remove": true`** takes all of a milestone's dates away, so it uses GitHub's due date again.
   - **With `--replace`**, each milestone given gets exactly the dates given, and nothing else. Use it
     when the source lists a release's complete schedule, so that dates it dropped go away too.

4. **Check first with `--dry-run`**, then save:

   ```sh
   python3 scripts/release_dates.py -n workbench set dashboard --replace --dry-run < changes.json
   python3 scripts/release_dates.py -n workbench set dashboard --replace < changes.json
   ```

   Each milestone is printed as `added`, `set`, `removed` or `unchanged`, with its dates after the
   change. Nothing is saved if anything is wrong, and the errors say what. A run that changes
   nothing saves nothing, so running it again is safe.

5. **Report what you changed:** the project, each milestone and its dates. Also report what you
   left alone and why, such as releases that aren't milestones or dates you couldn't read clearly.
   The UI shows the changes within seconds.

## Reading a schedule from a web page

- Release schedules use other words for the same dates:

  | On the page | Field |
  |---|---|
  | GA, Release, Ship date | `date` |
  | Code freeze, Code lock | `codeFreeze` |
  | Bug complete, Bug freeze | `bugComplete` |
  | Feature complete, Feature freeze | `featureComplete` |

  If a date's meaning is unclear (for example "RC1", "Branch cut" or "Docs freeze"), leave it out
  and report it. Don't guess.
- **Keep every date as written.** Don't move a date to a working day, and don't work out missing
  dates from the others.
- **Pages give dates in many formats.** Read them carefully (`01/12/2026` can be 1 December or 12
  January) and write them as `YYYY-MM-DD`. If a page's format is ambiguous and nothing on the page
  settles it, ask.
- **No release date on the page:** leave `date` out, so GitHub's due date is used. Check with
  `milestones` that each key date is on or before that due date. The script can only check
  against a release date you give.
- **Dates already set in Mission Control:** if they differ from the page, say so in your report.
  Then update them only if you were asked to keep Mission Control in line with the page.
