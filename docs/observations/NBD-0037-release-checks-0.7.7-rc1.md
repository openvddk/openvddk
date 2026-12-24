# NBD-0037 — Release checks of 0.7.7-rc1

- **Why:** 0.7.7 changes one thing: `QueryAllocatedBlocks` reports the
  whole requested range when the host's map cannot be obtained over NFC, and
  never answers from vCenter's changed block tracking map
  (openvddk/openvddk#14, D-0056, HOTADD-0060). These checks ran on the release
  candidate's library, not only on the branch.
- **Candidate:** 0.7.7-rc1, the merge of the fix into the development
  tree, built with `make VERSION=0.7.7-rc1 runtime`. The full
  check passed and three builds were identical (library `b3c75f45…`;
  runtime kit `7b8b5d11…`). The final 0.7.7 is built from the same
  code; its version, commit and build data differ, so its library has
  another SHA-256.
- **Reference:** VMware VDDK 8.0.3 (`afa97c62…`), the only reference
  (D-0046).
- **Labs (read only):**
  - The vSphere 7.0 lab B: vCenter 7.0.3 b19234570, ESXi 7.0.3 Update 3c;
    an AlmaLinux 9.8 reader VM; sources: the VMFS fixture at a snapshot, and
    a Windows Server 2016 test VM with a 40 GiB disk (powered off, no
    snapshot).
  - A vSphere 8.0.3 lab with three ESXi 8.0.3 hosts: an AlmaLinux 9.8 reader
    VM on a vSAN datastore; source: an Ubuntu 24.04 test VM's 20 GiB disk on
    a VMFS datastore, powered off, no snapshot, read through the powered-off
    path (D-0031).
  - vSphere 9.1.1: not re-tested; the nested 9.1.1 lab was removed on
    2026-12-09. The changed code does not depend on the vSphere version.
- **Date:** 2026-12-23.
- **Evidence:** evidence and build records kept privately.

## Results

| Check | What ran | Outcome |
|---|---|---|
| Build | `make runtime`: the full `make check` (with `gohost-test`), `make repro`, env-report, admin | passed; three identical libraries |
| Public tree | export scan of the staged public tree; `public-modes` against a fresh clone of the public repository; the public copies | scan clean; modes: no difference |
| Whole reads, 7.0 | the VMFS fixture, 20 GiB, over HotAdd and NBDSSL, VMware's library and rc1 | 4 of 4 the same SHA-256 (`9b01192b…`, the fixture's known hash) |
| Whole reads, 8.0.3 | the Ubuntu test VM, 20 GiB, over HotAdd and NBDSSL, VMware's library and rc1 | 4 of 4 the same SHA-256 (`e99b369f…`) |
| Allocated blocks, port 902 open, 7.0 | the VMFS fixture: chunk 128 with both libraries, chunk 2048 with rc1 | the same list: 110 blocks, 38,217,728 sectors (`673f6a89…`) |
| Allocated blocks, port 902 open, 8.0.3 | the Ubuntu test VM: the same three queries | the same list: 106 blocks, 5,687,296 sectors (`9c637cfe…`) |
| Port 902 silently dropped after Open, 7.0, rc1 | the VMFS fixture (one query) and the Windows test VM (40 GiB: two queries at chunk 128); `iptables` DROP of port 902 both ways on the reader only | the first query waited for the library's 10-second connection timeout ("dial tcp …:902: i/o timeout"), then reported the whole range; the second query on the same handle answered at once (the same millisecond); one log line per disk; no hang; Close succeeded |

## After the runs

- 7.0 reader: port-902 rules none after every run and at the end; only its
  own disk (block devices and vCenter); no `vixcopy` left; the HotAdd
  journal held only `slots.lock`; `/tmp/vmware-root` empty; powered off
  when found and powered off again.
- 8.0.3 reader: no fault rules were used (the reader has no `iptables`);
  only its own disk; no `vixcopy` left; the journal held only `slots.lock`;
  powered on when found and left on. vCenter's recent tasks showed only the
  reader's reconfigurations (HotAdd attach and detach).
- Sources unchanged: power state, tracking, `config.changeVersion` and
  snapshots (the fixture its one, the two test VMs none) the same before
  and after; folder listings identical.

## What follows

- 0.7.7-rc1 reads the same bytes and gives the same allocated blocks as
  VMware's library on vSphere 7.0 and 8.0.3, and a host that drops port 902
  costs one wait for the connection timeout per disk, after which the whole
  range is reported.
- Not covered by these checks: vSphere 9.1.1 and 6.7, NBD (clear text), and
  the silent drop over NBDSSL.
