# NBD-0038 — Wider release checks of 0.7.7-rc1, with the public runtime kit

- **Why:** NBD-0037 checked 0.7.7-rc1 over HotAdd and NBDSSL only, and
  asked for allocated blocks over HotAdd only. The 0.7.6 release checks
  (NBD-0036) also covered NBD and virt-v2v, and 0.7.7 changes the
  allocated-blocks answer on every transport. These checks close that gap
  before the release, on the runtime kit as it would be downloaded.
- **Candidate:** 0.7.7-rc1 built from this repository's tree at the fix
  (`make VERSION=0.7.7-rc1 runtime`, three identical builds): runtime kit
  `28b602d0…`, library `8be7fd5b…`. The kit was unpacked on each reader,
  its own `SHA256SUMS` checked, and used as it is (the test program with its
  `lib64` directory, virt-v2v with the kit directory as `vddk-libdir`).
- **Reference:** VMware VDDK 8.0.3 (`afa97c62…`), the only reference
  (D-0046).
- **Labs (read only):**
  - The vSphere 7.0 lab B: vCenter 7.0.3 b19234570, ESXi 7.0.3 Update 3c;
    an AlmaLinux 9.8 reader VM with virt-v2v 2.7.1; sources: the NFS and the
    VMFS fixture, 20 GiB each, each at a snapshot.
  - A vSphere 8.0.3 lab with three ESXi 8.0.3 hosts: an AlmaLinux 9.8 reader
    VM; source: an Ubuntu 24.04 test VM's 20 GiB disk on a VMFS datastore,
    powered off, no snapshot, read through the powered-off path (D-0031).
    This lab has no NFS datastore and no virt-v2v on its reader.
- **Date:** 2026-12-23.
- **Evidence:** evidence and build records kept privately.

## Results

| Check | What ran | Outcome |
|---|---|---|
| Whole reads, 7.0 | the NFS and VMFS fixtures; VMware's library over NBDSSL, rc1 over HotAdd, NBDSSL and NBD | 8 of 8 the same SHA-256 (`9b01192b…`, the fixtures' known hash); NFC version 9 |
| Whole reads, 8.0.3 | the Ubuntu test VM; VMware's library over NBDSSL, rc1 over HotAdd, NBDSSL and NBD | 4 of 4 the same SHA-256 (`e99b369f…`); NFC version 11 |
| Allocated blocks, 7.0, port 902 open | chunk 128, both libraries, over HotAdd, NBDSSL and NBD, both fixtures | VMFS: the same list from all six, 110 blocks (`673f6a89…`); NFS: the same from all six, one block covering the whole disk (`a5643280…`), as the host reports NFS disks |
| Allocated blocks, 8.0.3, port 902 open | the same six queries on the Ubuntu test VM | the same list from all six, 106 blocks (`9c637cfe…`) |
| virt-v2v, 7.0 | `virt-v2v -o null` of the NFS fixture with the rc1 kit, over NBDSSL and over NBD | both succeeded; every disk connection used the transport asked for; the guest was inspected (Debian) |

virt-v2v printed one warning in both runs ("could not determine a way to
update the configuration of Grub2"); its 0.7.5 runs on the same fixture
(NBD-0035) printed the same warning.

## After the runs

- 7.0 reader: no port-902 rules; only its own disk (block devices and
  vCenter); the HotAdd journal held only `slots.lock`; `/tmp/vmware-root`
  empty; powered off when found, powered off again.
- 8.0.3 reader: the same; powered on when found and left on. No `vixcopy`,
  `nbdkit` or `virt-v2v` process left.
- vCenter's recent tasks: only the readers' reconfigurations (HotAdd attach
  and detach) and the 7.0 reader's guest shutdown.
- Sources unchanged: power state, tracking, `config.changeVersion` and
  snapshots the same before and after; folder listings identical.

## What follows

- The 0.7.7-rc1 runtime kit, used as it is, reads the same bytes as
  VMware's library over HotAdd, NBDSSL and NBD on NFS and VMFS disks, gives
  the same allocated blocks on all three transports, and works under
  virt-v2v over NBDSSL and NBD.
- At release, the final files need only a check that their code is rc1's
  (their version, commit and build data differ) and a short read.
- Not covered: vSphere 9.1.1 and 6.7; NFS and virt-v2v on vSphere 8.0.3
  (that lab has neither); a real changed block tracking defect.
