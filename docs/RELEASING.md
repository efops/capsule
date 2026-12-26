# Versions and releases

What a version number of capsule promises, what a release candidate is, and
how a release is made and checked. The first half is for whoever runs
capsule; the second for whoever releases it.

## At a glance

| | Looks like | What it is | Where it is |
|---|---|---|---|
| **Release** | `0.22.0` | New features and changes. Tested on every supported distribution before it is published. | Package repositories, the one-line installer, GitHub Releases |
| **Patch release** | `0.22.1` | Fixes only, for the latest release. | The same places; the system's updates bring it |
| **Release candidate** | `0.22.0-rc.1` | The next release, for trying out before it is one. | GitHub Releases only, marked as a pre-release; installed when asked for by name |

`capsule version` says which one a host runs.

## What a version number promises

capsule's version has three numbers. While the first is 0:

- **The middle number changes with a release** (0.21.0, 0.22.0), and only
  for a reason: a new feature, a new format, or a change in how something
  behaves. Every change of behaviour is in the changelog under **Changed**,
  and whatever needs something done on a host is said at the top of that
  release's section.
- **The last number changes with a patch release** (0.22.1). A patch release
  fixes faults and does nothing else: no new features, no new formats, no
  change to a manifest that worked. It is safe to take without reading more
  than its few lines of changelog. A fix does not wait for the next release
  and is not given a middle number of its own.
- **Only the latest release gets patch releases.** When 0.23.0 is out, a
  fault in 0.22 is fixed in 0.23. Security fixes follow the same rule; see
  the [security policy](../SECURITY.md).

Each release's changelog section ends with what it was tested on and with its
known issues and limits.

From 1.0 on, the first number will change when something that worked stops
working, and the middle number will only add. That promise is not made yet.

## What stays compatible

**A capsule sealed by a release of capsule opens with every later 0.x
release, unless that release's changelog says otherwise under the heading
Breaking.** The same holds for a host's keys and the secrets it shares: a
host that updates keeps opening what was sealed for it.

- It has held since 0.12.0: capsules sealed under the first version of
  capsule's own cipher still open, and hosts made before the key levels
  changed keep the keys they have.
- It is held by a test, not by memory. Capsules sealed by released packages
  are kept in the repository (`testdata/compat`), and the unit tests of
  every pull request verify and open each of them. Each release adds its
  own. They start with 0.21.0.
- The other direction is not promised: an older release may refuse what a
  newer one sealed, and says why. Update the hosts before the sealers.
- **Breaking** is a heading of its own in a release's changelog section,
  above everything else. A release that has none breaks nothing that the
  promise covers. A patch release never has one.

What the promise does not cover: the wording of what commands print for
people (a script should use a `-json` form where a command has one), and
the unit files and paths inside the packages.

## When releases come

- **A release about every two weeks**, when there is something to release.
  main moves as fast as the work does in between; what is on main is not a
  release until it is tested and published as one.
- **A patch release whenever a fix is ready.** It does not wait for the
  rhythm.
- **Candidates and main are the edge.** Whoever wants what is coming takes
  the candidate (`CAPSULE_VERSION=0.22.0-rc.1`) or builds main. The package
  repositories and the plain one-line installer only ever give a release.
- **Each release has a changelog section** that says what was added, what
  changed, what was fixed, what it was tested on and what is known not to
  work.

## Freezes

Around a public launch (an announcement, a talk, anything that sends many
new people to the quick start at once) the release is frozen:

- one release is chosen for it at least a week ahead, and is the one whose
  quick start, guide and demos have been run from a clean host on every
  supported distribution;
- from then until a week after the launch, only patch releases are made,
  and only for faults that a new user would meet. Features wait on main;
- the package repositories keep the chosen release and its patches, so the
  line a newcomer copies gives the same thing all week.

A freeze is written into the milestone of the release it protects, with its
dates.

## Release candidates

A release that changes how capsules run (the runtime, the cryptography, the
helper, the formats on disk or on the wire) is published as a candidate
first, for about a week. A release that only changes packaging, the
installer or the documents has no candidate.

A candidate:

- is built by the same workflow as a release, from the source the release
  will be built from, and carries the same record of where it was built;
- reports itself as what it is: `capsule 0.22.0-rc.1`;
- is a **pre-release** on GitHub, so it is never "the latest release", and
  nothing installs it unless told to;
- is **not in the package repositories**. They carry releases only, so a
  host's updates never bring a candidate;
- has had the unit tests and a trial on a host, not the full matrix. The
  matrix is run on the release.

To try one, on a host that is not production:

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo CAPSULE_VERSION=0.22.0-rc.1 sh
```

It is installed from its archive, into `/usr/local/bin`. Where capsule is
already installed as a package, the installer says so and stops; take the
package off first (`... | sudo sh -s -- remove`, which keeps settings and
data). To go to the release when it is out, or back to the latest one, run
the installer again without `CAPSULE_VERSION`: it installs the package and
takes the archive's copy away.

What goes wrong with a candidate belongs in
[an issue](https://github.com/efops/capsule/issues), with the output of
`capsule version`. A fault found in a candidate is fixed and a second
candidate follows (`rc.2`). The release is made when a candidate has stood
for its week with nothing open against it.

The documentation on [runcapsule.io](https://runcapsule.io/docs/) describes
the latest release, not the candidate. A chapter that the next version
changes has a second page, linked at its top, that describes it as it will
be; that page says that it is not released yet. The commands of a candidate
are on that second page.

## Checking a download

Every file of a release and of a candidate has a build provenance
attestation: a signed statement of which workflow built it, from which
commit.

```sh
gh attestation verify capsule-0.22.0-linux-amd64.tar.gz --repo efops/capsule
```

Packages are also signed with capsule's repository keys, which the package
manager checks. Both come from the project's GitHub account, so neither
protects against that account being taken over.

## How a release is made

Nothing of a release is built on anybody's own machine.

1. **Plan.** The release is a milestone; what goes into it is agreed before
   it is built. Each piece is an issue, a branch and a pull request to main.
2. **Set the version.** One pull request sets the version (`scaffold.go`,
   `cipher/Cargo.toml`) and turns the changelog's *Unreleased* section into
   the release's. While the release is in candidate, the section says so in
   its first line, and the pages that name the latest release (the project
   page, the install guide) still name the one that is out.
3. **Candidate, if the release has one.** Run the Release workflow from main
   with `0.22.0-rc.1`. It builds and attests the archives and makes a draft
   pre-release. Try the draft's files on a host, then publish the draft.
   Fixes go to main by pull request; the next candidate is `rc.2`.
4. **Build the release.** A pull request takes the "in candidate" line out
   of the changelog and puts the new version into the pages that name the
   latest release. Then run the Release workflow from main with `0.22.0`.
   It makes a draft release.
5. **Test the draft's files.** The full matrix, as root and without root, on
   every supported distribution, with the very files of the draft. The
   release is a build of its own (the program reports its version), so a
   candidate's results do not stand in for this.
6. **Publish the draft.** That is the release. The packages are built from
   its archives, signed, attested and put into the repositories; the
   repositories are then checked by installing from them.
7. **Write down what it was tested on**, in the release's notes and, by pull
   request, in the changelog.

```sh
gh workflow run Release --ref main -f version=0.22.0-rc.1   # a candidate
gh workflow run Release --ref main -f version=0.22.0        # the release
```

## Patch releases

While main is still at the release being patched, a patch release is made
like any other: the fix by pull request, the version set to 0.22.1, the
workflow run from main.

Once main has moved on towards the next release:

1. A branch `release/0.22` is made from the tag of the latest 0.22 release.
   Branches of that name are protected as main is: changes by pull request
   only, no rewriting, no deleting.
2. The fix goes to main first, by pull request. The same commit is then
   brought to `release/0.22` by a second pull request, with the version set
   to 0.22.1 and the changelog section written.
3. The Release workflow is run from the branch. From `release/0.22` it
   builds 0.22.* and nothing else.
4. Testing and publishing are as for a release. The changelog section is
   brought to main too.

```sh
gh workflow run Release --ref release/0.22 -f version=0.22.1
```

A patch release has no candidate, unless the fix itself is large enough to
want one.
