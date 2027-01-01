# About

capsule is a runtime for Linux servers. It starts a program only when the program is sealed, signed by a key the host trusts and allowed by the host's rules, and it keeps a signed record of every run and every refusal. This page says who makes it, why, where it is going and how to work with its author.

## Who makes it

capsule is written by Afgan Isazade, its one author, who is based in Portugal, in the European Union. Whoever opens an issue or writes an email is answered by the person who wrote the code.

## Why capsule exists

On most servers the decision about what may run is taken somewhere else: in a build pipeline, in a store of releases, in a service that admits or refuses. The server itself runs what reaches it, and a program that reaches it another way runs all the same.

capsule puts the decision where the program starts. A release is a plain directory with a signature over all of it. The host checks that signature against the keys it trusts, checks the conditions signed with it, and only then starts the program in a kernel sandbox. There is nothing in between to operate or to break into: one small program on each host does the checking, and everything else is files. The signatures pair a classical scheme with a post-quantum one, so a record signed today still holds when the classical one no longer does.

## Where it is going

The aim is that an organization can show, for any program on any of its hosts, who approved it, under which rules it ran and what it was given, without trusting anything central. The releases planned next, in this order:

- **The first hour.** A capsule from one program, and a command that says what a host can run.
- **Proof and the wider view.** The evidence of a run as one file that is checked offline, and the whole fleet in the dashboard.
- **Small devices.** capsule on devices in the field: less memory, poor links, updates that can be put back.

What is planned is public, release by release, in the project's [milestones](https://github.com/efops/capsule/milestones).

## So far

- **24 November 2026:** the first release, 0.1.0, with sealed capsules, the kernel sandbox, hybrid post-quantum signatures, fleets and signed orders in place of SSH.
- **4 December 2026:** version 2 of capsule's own cipher, with a [specification](docs/CIPHER.md) and an open challenge. It is only an outer layer over AES-256-GCM.
- **24 December 2026:** 0.23.0, with NVIDIA GPUs for a capsule and the site in nine languages.
- **31 December 2026:** 0.24.0, with a tool server that runs each call of an AI agent in a sealed capsule, models sealed apart from the programs that use them, and capsules that run only while they are used. Two vulnerabilities reported from outside were fixed in it and published as advisories.

Every release, with its date and what it changed, is on the [versions](https://runcapsule.io/versions/) page.

## NVIDIA Inception

capsule is a member of the NVIDIA Inception program. A capsule can compute on a host's NVIDIA GPUs when its signed manifest asks for them; the [GPU chapter](docs/GPU.md) says how.

## What it has not had

capsule has not had an independent security audit, and it has one author. Both are said wherever they matter, and an audit is the first thing a [sponsor](COMPANIES.md#sponsorship) can pay for. The [security policy](SECURITY.md) says how a vulnerability is reported and what happens next.

## Working together

- **Design partners.** An organization that wants to test capsule against its own requirements can ask for a [private pilot](COMPANIES.md#a-pilot-as-a-design-partner).
- **Companies.** A commercial licence, paid support and sponsorship are described on the page [for companies](COMPANIES.md).
- **Investors and the press.** Write to [info@runcapsule.io](mailto:info@runcapsule.io).
- **Everyone else.** [Contact](CONTACT.md) says where each kind of question goes.

© 2025 NVIDIA and the NVIDIA logo are trademarks and/or registered trademarks of NVIDIA Corporation in the U.S. and other countries.
