# HOTADD-0060 — QueryAllocatedBlocks when the host refuses NFC: VMware's library, 0.7.6 and the issue 14 fix

- **Why:** openvddk/openvddk#14 (D-0056). When the host's map cannot be obtained
  over NFC, OpenVDDK 0.7.4 to 0.7.6 answered from vCenter's changed block
  tracking map; the fix reports the whole requested range instead. This
  record shows, on a real vCenter, that the fix gives the host's map
  unchanged when the host answers, the whole range when it refuses, and
  never asks vCenter. It also measures what VMware's library answers in the
  same case, which no earlier record did (NET-0002, HOTADD-0040: only
  successful queries; HOTADD-0031, HOTADD-0042: OpenVDDK only).
- **Environment:** the vSphere 7.0 lab B: vCenter 7.0.3 b19234570, ESXi
  7.0.3 Update 3c b19193900. The reader, a VM with AlmaLinux 9.8, on
  the same host as the sources.
- **Sources (read only, not changed):**
  - the VMFS fixture at a snapshot: its base disk on the host's local VMFS
    datastore, 20 GiB, changed block tracking off;
  - a Windows Server 2016 test VM: its first disk on a VMFS datastore,
    40 GiB, changed block tracking on, the VM powered off and without a
    snapshot, read through the powered-off path (D-0031). The only VM of
    this vCenter with tracking on, on VMFS.
- **Libraries:** VMware VDDK 8.0.3 (`afa97c62…`); OpenVDDK 0.7.6, the
  release (`0ee1984a…`); the fix (`c281a7bb…`).
- **Consumer:** `vixcopy --transport hotadd --query-allocated --no-read
  --qab-chunk N` (`64fa8170…`), chunks 128 and 2048 sectors. With 128-sector
  chunks a 40 GiB disk takes two queries (32 GiB each at most).
- **Fault:** port 902 refused on the reader only (`iptables -I OUTPUT -p
  tcp --dport 902 -j REJECT --reject-with tcp-reset`, every destination, so
  a vSphere Backup NFC address would be covered too). `vixcopy --qab-wait`
  paused after Open; the rule went in, the query ran, `--hold` paused, the
  rule came out, then Close. VMware's library opens a HotAdd disk with NFC
  calls of its own, so the rule had to start after Open. The script's exit
  trap removes the rule in every case.
- **Date:** 2026-12-23.
- **Evidence:** evidence and lab scripts kept privately.

## Results

Port 902 open (the control):

| Source | VMware 8.0.3 | 0.7.6 | Fix |
|---|---|---|---|
| VMFS fixture, chunk 128 and 2048 | 110 blocks, 38,217,728 sectors (18.2 of 20 GiB) | the same block list | the same block list |
| Windows test VM, chunk 128 and 2048 | 55 blocks, 20,424,704 sectors (9.7 of 40 GiB) | the same block list | the same block list |

The six lists of each source (three libraries, two chunk sizes; twelve in
all) were identical (SHA-256 `673f6a89…` for the
fixture, `a9485f18…` for the Windows test VM, at both chunk sizes).
OpenVDDK's log named the source: "(the ESXi host's map over NFC)".

Port 902 refused after Open:

| Source | VMware 8.0.3 | 0.7.6 | Fix |
|---|---|---|---|
| VMFS fixture (tracking off), chunk 128 | **error 1** (`VIX_E_FAIL`), no blocks | asked vCenter, which refused (no tracking); the whole disk, 1 block | the whole disk, 1 block; vCenter not asked |
| VMFS fixture, chunk 2048 | **error 16017** (`VIX_E_DISK_NOKEY`), no blocks | the same as chunk 128 | the same as chunk 128 |
| Windows test VM (tracking on), chunk 128 | **error 1**, no blocks | **answered from vCenter's map**: "1 area(s), 83886080 of 83886080 sectors in use"; the whole disk, 2 blocks (two queries) | the whole disk, 2 blocks; vCenter not asked |
| Windows test VM, chunk 2048 | **error 1**, no blocks | vCenter's map; the whole disk, 1 block | the whole disk, 1 block; vCenter not asked |

- 0.7.6 and the fix returned identical block lists in each refused case
  (`a5643280…`, `2abc3226…`, `689fd05b…`), but by different paths: 0.7.6
  logged "using vCenter's map" and, on the Windows test VM, took vCenter's
  answer; the fix logged once per disk "…not available over NFC
  (…connection refused); every query on this disk reports the whole
  requested range as allocated" and then "(the whole range: no map from
  the ESXi host)" per query.
- On the Windows test VM vCenter's map said the whole 40 GiB disk was in
  use, against the host's 9.7 GiB, so 0.7.6 would have read more, not less.
  Why the map covers the whole disk here was not examined; D-0036 saw the
  same on clones that inherited tracking. A map smaller than the data needs
  a tracking defect, which the lab cannot produce; the unit tests cover
  that case (D-0056).
- VMware's library logged the refused connection, then "Backup Failure
  Function: VixDiskLib_QueryAllocatedBlocks". Its Open and Close
  succeeded, and no disk was left attached. One of the four refused runs
  returned 16017 instead of 1, with the same log lines; the case was not
  repeated.

## After the runs

- Port 902 rules on the reader: none after every run and at the end.
- Reader: only its own disk; no `vixcopy` left; VMware's working
  directory empty; the HotAdd journal directory held one entry (its name
  was not listed; between runs it holds only the slot lock file).
- Both sources unchanged: powered off, tracking as before, the same
  configuration version before and after, the fixture with its one
  snapshot, the Windows test VM with none, folder listings identical.
- The Windows test VM's disk was not left locked: a new read-only open
  after the runs returned the same 55 blocks.
- The reader was powered off when found, and powered off again at the
  end.

## What follows

- The fix gives VMware's answer when the host answers, and the whole range
  when it refuses; vCenter's map is not used (D-0056).
- **Known difference:** when the host refuses NFC, VMware's library fails
  `QueryAllocatedBlocks` (1, once 16017) and OpenVDDK reports the whole
  range without an error. An error stops a copier that does not handle
  it; the whole range cannot be smaller than the data. KNOWN-DIFFERENCES lists it.
- Not covered: a host that drops port 902 silently (only refusal was
  tested), NBDSSL and NBD (a unit test covers HotAdd and NBDSSL;
  NBD uses the NBDSSL code and has no case of its own), other vSphere versions, and a
  real changed block tracking defect.
