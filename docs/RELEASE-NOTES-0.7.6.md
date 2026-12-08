# OpenVDDK 0.7.6 release notes

**Released 2026-12-07.** The release files are built from the tag `v0.7.6` of
the public repository.

In short: 0.7.6 fixes one problem. A tool written in Go that loads
OpenVDDK could freeze soon after it started using the library. It no longer
does. Nothing else changes.

## Who needs 0.7.6

| Your tool | With 0.7.5 | Do you need 0.7.6? |
|---|---|---|
| Written in Go, and loads OpenVDDK as a C library | can freeze soon after `VixDiskLib_InitEx` | **Yes** |
| nbdkit, virt-v2v, or any tool written in C or C++ | works | **No.** Upgrading is safe: the same configuration file works, and the exported interface (ABI) is the same |

The problem was reported by @mappu in openvddk/openvddk#5, with a small
test program that showed it exactly.

## What was tested

| Situation | What ran | Outcome |
|---|---|---|
| A Go program, with 0.7.5 | loads the library, keeps some goroutines busy, then runs Go's garbage collector three times | freezes; the test stops it after 30 s |
| The same Go program, with 0.7.6 | the same | all three finish |
| C programs, with 0.7.6 | the full test suite (`make check`) | all pass, as with 0.7.5 |
| vSphere 8.0.3 through vCenter | whole reads of a 20 GiB test disk on NFS and one on VMFS, over HotAdd, NBDSSL and NBD | the same data as VMware's library (same SHA-256) |
| vSphere 8.0.3 through vCenter | virt-v2v over NBDSSL and NBD | all succeed |

We ran these checks on vSphere 8.0.3 only. 0.7.6 does not change the code
that connects to vSphere or reads disks, so the 0.7.5 results on vSphere
9.1.1, 7.0 and 6.7 still apply.

The full record is NBD-0036
(`docs/observations/NBD-0036-release-checks-0.7.6-rc1.md`). Everything in
the 0.7.5 release notes (`docs/RELEASE-NOTES-0.7.5.md`) still applies.

## Details

**What went wrong.** OpenVDDK is written in Go and built as a C library. A
Go tool that loads it has two Go runtimes in one process. Go pauses a
running goroutine (a light-weight Go thread) for a moment by sending it the
signal SIGURG, for example when the garbage collector needs every goroutine
to stop. In 0.7.5 the library's runtime took SIGURG over when it started and
did not pass it on. The tool's own runtime could then no longer pause its
goroutines, its garbage collector waited forever, and the tool froze.

**The fix.** If a SIGURG handler is already installed when the library's
runtime starts, the library now calls its own runtime's handler and then
the one that was there before. Each Go runtime ignores SIGURG on threads
where it is not running Go code, so each acts only on its own threads. A
program without a SIGURG handler of its own, which includes every C and C++
tool, takes exactly the same path as in 0.7.5.

**The new test.** `make gohost-test`, part of `make check`, is a Go program
built against the library and modelled on the program in #5: busy
goroutines, a call to `InitEx`, then three garbage collections under a 30 s
watchdog.

**The release candidate.** 0.7.6-rc1, commit `c1be78c`. Three builds gave
the identical library (SHA-256
`b04e3406ea7795eab0f87e1d3c0060f4861f6daad3ae60e9c4de0fc4bb1aa141`).
