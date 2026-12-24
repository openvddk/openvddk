# D-0056 — QueryAllocatedBlocks never answers from vCenter's changed block map

- Date: 2026-12-23
- Contract: §35 (amended in 0.44)
- Status: accepted (2026-12-23, for openvddk/openvddk#14). Supersedes
  D-0035 and point 3 of D-0036 (the fallback to vCenter's map). Evidence:
  the tests in `internal/core/allocation_test.go`; HOTADD-0060 (lab,
  vSphere 7.0).

In short: when OpenVDDK cannot get a disk's allocation map from the ESXi
host over NFC, it now reports the whole requested range as allocated. It no
longer uses vCenter's map, which comes from changed block tracking and can
be too small when that tracking is wrong.

## Context

- D-0035 (0.6.22) answered `VixDiskLib_QueryAllocatedBlocks` from vCenter's
  map of a disk's areas in use: `QueryChangedDiskAreas` with change ID
  `"*"`. D-0036 (0.6.23) asked the host over NFC first, as VMware's library
  does, and kept vCenter's map as the first fallback when NFC failed (no
  route to port 902, no NFC ticket, a protocol error).
- vCenter's map comes from changed block tracking (CBT). ESXi has had CBT
  defects that lose changed areas; Broadcom documents several, for example
  KB 313038 (ESXi 8.0 U2: changes lost after a disk is extended while the VM
  runs; fixed in 8.0 U2b). With such a defect the map can be smaller than
  the data. A copier that copies only allocated areas then skips real data,
  without any error.
- The fallback applied over every transport. Over NBDSSL and NBD the disk's
  own NFC session answers the query; when that query failed, the disk fell
  back to vCenter's map too. The public issue names HotAdd only.
- Affected: every release since 0.6.22, including the public releases
  0.7.4, 0.7.5 and 0.7.6. Found in a review of how wrong CBT data could
  affect a copy; not seen in a real migration.
- VMware's library asks the host on every query. What it answers when
  that fails was not recorded before this decision (NET-0002 and
  HOTADD-0040 captured only successful queries; HOTADD-0042 and HOTADD-0031
  ran only OpenVDDK). HOTADD-0060 measured it: with the host's port 902
  refused, it fails the call with `VIX_E_FAIL` (1), once with 16017, and
  returns no blocks.

## Decision

1. Over every transport, `QueryAllocatedBlocks` asks the disk's host over
   NFC, as before (D-0036 points 1, 2, 4 and 5 are unchanged).
2. When the host's map cannot be obtained, the requested range, clipped to the
   disk, is reported as one allocated block. vCenter is not asked, and no
   changed block tracking data is used.
3. The first failure on a handle is logged once, with its reason:
   `<path>: the ESXi host's allocation map is not available over NFC
   (<reason>); every query on this disk reports the whole requested range
   as allocated`. The handle then reports the whole range for every later
   query without trying NFC again, as before: a host out of reach can take
   minutes per attempt.
4. The code that only served the fallback is removed: the vCenter query
   (`vsphere.Session.AllocatedAreas`), the map's rounding to chunks
   (`clipToChunks`, `mergeBlocks`) and the disk fields that located the disk
   for it (snapshot, device key, whether the path is the snapshot point's
   file). `tools/cbtquery`, a lab tool with its own query, is not part of
   the library and stays.
5. The library no longer uses the privilege "Virtual machine >
   Provisioning > Allow read-only disk access". The kit's privilege list
   drops it, with a note: tools that call `QueryChangedDiskAreas`
   themselves (copies based on changed block tracking, such as warm
   migration) still need it for that call.

## Decisions made during coding

Made while coding; listed for review.

- **The per-handle switch-off stays.** After the first NFC failure a handle
  does not try NFC again. Trying on every query would cost a copier with
  many queries a connection timeout each when port 902 is silently
  dropped. The answer (the whole range) is the same either way.
- **NBDSSL and NBD are included.** The fix is in the shared code path, so it
  covers them too. The public issue's "Who is affected" names HotAdd only;
  correcting that text is the maintainer's call.
- **The per-query line is reworded.** It said "(HotAdd reports the range as
  allocated)", which read like a property of the transport. It now says
  "(the whole range: no map from the ESXi host)".
- **A test seam.** `hostMap` (the host's query) is a package variable that
  the tests replace, like `checkHotAddProxy` and `onVMwareVM`. The test
  where the simulated vCenter gives no NFC ticket runs the real ticket
  request without the seam: the request fails while getting the ticket,
  and the test checks that its first call (`RetrieveInternalContent`)
  reached vCenter.
- **Dead code and tests removed** (point 4), with the tests of the removed
  rounding (`TestClipToChunks`, `TestClipToChunksEdges`, `TestMergeBlocks`)
  and of the vCenter query's refusal (`TestAllocatedAreasNoPermission`).

## Relation to §35

§35 already forbade answering with changed-block data, and contract 0.26
allowed vCenter's map of areas in use as an exception (D-0035). Contract
0.44 withdraws the exception: when the host cannot be asked, the range is
reported as allocated, and no changed block tracking data is used.

## Consequences

- Through this allocation answer, no copier skips data because vCenter's
  CBT data for the disk is wrong: without the host's map the answer is the
  whole range.
- When OpenVDDK cannot obtain the host's map over NFC, a copier that uses
  allocation results may read the whole requested range, also on VMFS,
  provided its read transport is available (NBDSSL and NBD read through
  the host too). That may read more and take longer; the data is the same.
  On NFS nothing changes (the host reports the whole disk there anyway).
- Only "Allow virtual machine download" and the route to the host's port
  902 (or its vSphere Backup NFC address) give the host's map.
- Consumers that use changed block tracking themselves (`QueryChangedDiskAreas`
  with a real change ID, for incremental copies) still depend on CBT being
  right. No library can close that.
- A known difference to VMware's library, which fails the call when the
  host refuses NFC (HOTADD-0060): an error stops a copier that does not
  handle it; the whole range cannot be smaller than the data. KNOWN-DIFFERENCES lists it.
- Tests: `TestQueryAllocatedNoHostMapReportsWholeRange`,
  `TestQueryAllocatedHostUnreachableReportsWholeRange` (HotAdd and NBDSSL)
  and `TestQueryAllocatedHostMapUnchanged`. The first two failed on 0.7.6's
  code with the simulated vCenter's too-small map (1 MiB reported of 16 MiB
  and of 8 MiB); the third passed before and after.
