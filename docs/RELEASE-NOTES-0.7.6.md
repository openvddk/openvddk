# OpenVDDK 0.7.6 release notes

The release files are built from the tag `v0.7.6` of the public
repository, after the release checks of 0.7.6-rc1 (NBD-0036).

In short: a tool written in Go that loads OpenVDDK no longer freezes after
`VixDiskLib_InitEx`. Nothing else changes.

0.7.6 comes from `main`. Everything in docs/RELEASE-NOTES-0.7.5.md still
applies. Anyone with 0.7.5 can move to 0.7.6 with the same configuration
file. The exported interface (ABI) is unchanged.

## Why it matters

OpenVDDK is written in Go and built as a C library. A tool that is also
written in Go, and loads OpenVDDK through cgo, then has two Go runtimes in
one process. Go pauses a running goroutine by sending the signal SIGURG to
its thread ("preemption"), for example when the garbage collector needs
every goroutine to stop for a moment. When the library's runtime started at
the first call, it took SIGURG over and never passed it on. The tool's own
runtime then lost its pause requests: a goroutine in a loop without function
calls could not be stopped, the tool's garbage collector waited for it
forever, and the tool hung. The reporter of openvddk/openvddk#5 (@mappu)
described this exactly, with a small test program.

Tools written in C or C++, such as nbdkit, virt-v2v and most backup and
migration tools, have no SIGURG handler of their own and were never
affected.

## Changed in 0.7.6

- **SIGURG shared with a Go program** (openvddk/openvddk#5). When a SIGURG
  handler was already installed before the library's runtime starts, the
  library installs a small handler that calls its own runtime's handler and
  then the one that was there before. Each Go runtime ignores SIGURG on
  threads where it is not running Go code, so each acts only on its own
  threads. A program without a SIGURG handler is left exactly as before.
- **A new test** (`make gohost-test`, part of `make check`): a Go program
  built against the library, modelled on the program in #5. It starts
  goroutines in loops without function calls, calls `InitEx`, and runs three
  garbage collections under a 30 s watchdog.

| Situation | What ran | Outcome |
|---|---|---|
| Go program, 0.7.5 | 3 garbage collections after `InitEx`, goroutines in loops without function calls | hangs; the test's 30 s watchdog stops it |
| Go program, 0.7.6 | the same | all 3 finish |
| C programs (the existing tests) | the full `make check` | unchanged, all pass |

## Unchanged

- The exported interface (ABI); every default; every transport and read
  path.
- Programs without their own SIGURG handler: no change at all.

## Not covered

- A program that installs a new SIGURG handler after `InitEx`. The change
  shares the handlers that exist when the library's runtime starts. A Go
  program installs its handler at its own start-up, before any cgo call.
- Importing OpenVDDK's Go packages directly from a Go program (the second
  question in #5). That is a separate question.
- SAN, local VMDK files and writing, as before.
- The release checks on vSphere 9.1.1, 7.0 and 6.7 were not repeated for
  0.7.6, which changes no transport or read code (NBD-0036).

## Verified

Release checks of 0.7.6-rc1 (`c1be78c`, library `b04e3406…`, three
identical builds) passed (NBD-0036):

- **A Go program** that loads the library: three garbage collections after
  `InitEx` finish, in the build and on a Linux reader VM; against 0.7.5 the
  same program stops making progress.
- **C programs:** the full `make check` passes; on physical vSphere 8.0.3
  through vCenter the whole reads of the NFS and VMFS fixtures over HotAdd,
  NBDSSL and NBD returned VMware's hash, and virt-v2v succeeded over NBDSSL
  and NBD.
- **One read stopped** on an I/O error of the host's datastore, which also
  stopped VMware's library in a re-run; rc1 read the same disk correctly
  three times after it. OpenVDDK reported it as 14009 with a protocol error,
  VMware's library as 1 with the host's text (NBD-0036); 0.7.5 does the
  same, and 0.7.6 does not change it.
