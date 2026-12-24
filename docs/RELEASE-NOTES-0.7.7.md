# OpenVDDK 0.7.7 release notes

**Released 2026-12-24.** The release files are built from the tag `v0.7.7` of
the public repository. 0.7.7 contains one fix; openvddk/openvddk#11 moves
to 0.7.8.

In short: 0.7.7 makes `VixDiskLib_QueryAllocatedBlocks` safe when OpenVDDK
cannot obtain a disk's allocation map from the ESXi host. It then reports
the whole requested range as allocated. Before, it used a map from changed
block tracking, which could be too small (openvddk/openvddk#14).

## Who needs 0.7.7

Some copy tools read only the parts of a disk that are in use ("allocated
blocks"). nbdkit's VDDK plugin under virt-v2v does this, and so do many
backup tools. They ask the library which parts are in use.

| Your setup | With 0.7.6 | Do you need 0.7.7? |
|---|---|---|
| Your tool copies only allocated blocks, and OpenVDDK cannot obtain the map from the ESXi host: no route to the host's port 902 (or its vSphere Backup NFC address), no "Allow virtual machine download" privilege, no NFC ticket from vCenter, or a failed NFC query | If vCenter has a changed block tracking map for the disk, OpenVDDK uses it. If that tracking is wrong for the disk, real data can be skipped, without any error | **Yes** |
| Your tool copies only allocated blocks, and OpenVDDK obtains the map from the ESXi host | OpenVDDK answers from the host's own map, as VMware's library does | Not for this fix. The answer is the same. Upgrading is safe |
| Your tool reads whole disks | not affected | Not for this fix |

**How to check.** OpenVDDK 0.7.4 to 0.7.6 write this line the first time
the host's map fails on an open disk:

```
<disk path>: the ESXi host's allocation map is not available over NFC (<reason>); using vCenter's map
```

A later line for the same disk path shows which map OpenVDDK used, if any
(a line about the snapshot point can come in between):

- `<disk path>: allocation map from vCenter: …` means that open was
  answered from vCenter's map. Copies made through it may be affected.
- A line that ends with `every range is reported as allocated` means
  vCenter gave no map, and that open was not affected. Each open counts on
  its own: other opens or copies of the same disk may still have used
  vCenter's map.

These are information messages. Some tools write the library's
information messages only in a verbose or debug mode. If your logs do not
have them, that does not show you were unaffected. In that case, verify
the copies that may be affected against their source, or make them again.

"Changed block tracking" (CBT) is the ESXi feature that records which parts
of a disk changed. ESXi has had defects that lose such records. Broadcom
documents several, for example KB 313038: on ESXi 8.0 U2, changes could be
lost after a disk was extended while the VM ran (fixed in 8.0 U2b).

## What changes

- When OpenVDDK cannot obtain the host's map, every query on that open disk
  reports the whole requested range as allocated. A copier may then read
  more and take longer; this answer can no longer be smaller than the data.
- The first failure on an open disk is logged once, with the reason:

  ```
  <disk path>: the ESXi host's allocation map is not available over NFC (<reason>); every query on this disk reports the whole requested range as allocated
  ```

  As before, OpenVDDK does not ask the host again until the disk is
  reopened. What changes is the answer: the whole requested range instead
  of vCenter's map.
- vCenter's map is never used for this answer. OpenVDDK no longer needs
  the "Allow read-only disk access" privilege, which was needed only for
  that map. Keep it if your tool calls `QueryChangedDiskAreas` itself, for
  copies based on changed block tracking such as warm migration.
- This applies over HotAdd, NBDSSL and NBD. Over HotAdd, each query opens
  its own NFC session to the host. Over NBDSSL and NBD, the disk's own NFC
  session answers.
- Nothing changes when the host answers: OpenVDDK returns the host's map,
  as VMware's library does.

**What 0.7.7 does not do.** It does not fix defects in changed block
tracking. A tool that asks vCenter for changed areas itself
(`QueryChangedDiskAreas`, for incremental copies) still depends on it. Over
NBDSSL and NBD, reading the disk still needs the connection to the host.

**Coming in 0.7.8.** When the ESXi host's allocation map cannot be obtained,
`VixDiskLib_QueryAllocatedBlocks` will fail with an error, as VMware's
library does, instead of reporting the whole requested range. The reason:
the whole-range answer is safe but almost invisible. A copy then reads more
data than it needs, and, more importantly, the tool and its operator never
learn that the environment has a problem (no route to the host's port 902,
or a missing privilege). Tools that handle this error, for example by
copying the whole disk, keep working; tools that do not will stop with an
error, as they do with VMware's library today.

## What was tested

| Situation | What ran | Outcome |
|---|---|---|
| OpenVDDK cannot obtain the host's map (no NFC ticket), with 0.7.6's code | a unit test with a simulated vCenter that gives no NFC ticket and whose tracking map shows only the first MiB of a 16 MiB disk in use; the real ticket request fails while getting the ticket, and the test checks that the request's first call (`RetrieveInternalContent`) reached vCenter | 0.7.6 reported 1 MiB in use: the rest of the disk would have been skipped |
| The same, with 0.7.7 | the same unit test | every query returned the whole range. OpenVDDK never requested vCenter's map |
| A failed host query over HotAdd and over NBDSSL, with 0.7.7 | a unit test that replaces the host query with a failure (no network) | the whole range for each of three queries; the host query ran once per open disk; one log line with the reason |
| The host answers, with 0.7.7 | a unit test that replaces the host query with a fixed map | that map, unchanged; the host query ran on every call, as before |
| vSphere 7.0 lab, the host answers | a build of the fix branch (before the release candidate), 0.7.6 and VMware's library list the allocated blocks of two VMFS disks, at two chunk sizes | the same block lists from all three |
| vSphere 7.0 lab, port 902 refused after the disk was opened | the same queries | VMware's library fails the call with error 1 (once 16017). 0.7.6 used vCenter's map on the disk with tracking on. The fix reports the whole range and does not ask vCenter |

## Tested for 0.7.7

The release candidate 0.7.7-rc1 was built twice from the same source: from
the development tree (NBD-0037) and from the public tree as it is exported
(NBD-0038, with the runtime kit used as it is downloaded). The two
libraries differ at the byte level because they include the Go module path
and build data. Both use the same code as this release. Results, in nested
test labs:

| vSphere | What ran | Outcome |
|---|---|---|
| 7.0 | whole 20 GiB disks on NFS and on VMFS, read over HotAdd, NBDSSL and NBD, against VMware's library (which read them over NBDSSL, and the VMFS disk also over HotAdd) | the same data (same SHA-256) |
| 7.0 | allocated blocks with port 902 open, over HotAdd, NBDSSL and NBD | the same block lists as VMware's library |
| 7.0 | port 902 silently dropped after the disk was opened, over HotAdd | the first query waited for the 10-second connection timeout, then reported the whole range; later queries on the same open disk answered at once |
| 7.0 | virt-v2v over NBDSSL and over NBD, with the runtime kit, from the NFS disk to virt-v2v's null output (no boot test) | both conversions succeeded, with virt-v2v's Grub2 warning that 0.7.5 also showed |
| 8.0.3 | whole 20 GiB disk on VMFS, read over HotAdd, NBDSSL and NBD, against VMware's library (over HotAdd and NBDSSL) | the same data (same SHA-256) |
| 8.0.3 | allocated blocks with port 902 open, over HotAdd, NBDSSL and NBD | the same block list as VMware's library |
| 9.1.1 | not re-tested for 0.7.7 | the changed code does not depend on the vSphere version |

For each candidate, the full test suite (`make check`) passed, and three
builds gave the same library.

**How OpenVDDK differs from VMware's library.** When the host refuses NFC,
VMware's library fails `VixDiskLib_QueryAllocatedBlocks` with an error (in
our tests error 1, once 16017), and a copier that does not handle that
error stops. OpenVDDK reports the whole requested range instead, without an
error.

Not tested: vSphere 9.1.1 and 6.7; NFS disks and virt-v2v on vSphere 8.0.3
(that lab has neither); port 902 refused or silently dropped over NBDSSL
and NBD in a lab (only over HotAdd; over NBDSSL and NBD the reads use the
same connection); and a real changed block tracking defect. The lab records
are HOTADD-0060 (`docs/observations/HOTADD-0060-allocated-blocks-without-nfc.md`),
NBD-0037 and NBD-0038.

## Details

- Affected releases: 0.7.4, 0.7.5 and 0.7.6 (every public release); the
  code came in 0.6.22 (D-0035) and stayed as a fallback in 0.6.23 (D-0036).
- Records: D-0056, which withdraws D-0035 and the fallback part of D-0036;
  contract 0.44, §35; qualification row Q-QAB-4; lab record HOTADD-0060;
  release checks NBD-0037 and NBD-0038.
- Code: `internal/core/allocation.go` and `QueryAllocated` in
  `internal/core/core.go`; the vCenter query (`internal/vsphere/allocation.go`)
  is removed.
- Tests: `TestQueryAllocatedNoHostMapReportsWholeRange`,
  `TestQueryAllocatedHostUnreachableReportsWholeRange` and
  `TestQueryAllocatedHostMapUnchanged` in `internal/core/allocation_test.go`.
  The first runs the real ticket request against a simulated vCenter that
  gives no NFC ticket, so the request fails while getting the ticket; it
  checks that the request's first call (`RetrieveInternalContent`) reached
  vCenter. The other two replace the host query and open no network
  connection.
