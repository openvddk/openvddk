# NBD-0036 — Release checks of 0.7.6-rc1

- **Why:** 0.7.6 changes one thing: the library's start-up (`go_start` in
  `cabi/shim.c`) shares SIGURG with a Go program that loads the library
  (openvddk/openvddk#5). A program without a SIGURG handler of its own, such
  as nbdkit, virt-v2v or `vixcopy`, takes the same path as in 0.7.5; the Go
  code of the library is unchanged. The checks therefore run the Go host
  test, then the whole reads and virt-v2v of the 0.7.5 release checks
  (NBD-0035) on physical vSphere 8.0.3, to show that C programs see no
  change.
- **Candidate:** 0.7.6-rc1, branch `release-0.7.6` `c1be78c`, built in the
  clean clone. The full check (with the new Go host test) passed and three
  builds were identical (library `b04e3406ea7795ea…`).
- **Reference:** VMware VDDK 8.0.3 (`afa97c62…`), the only reference
  (D-0046).
- **Date:** 2026-12-07.
- **Evidence:** (evidence kept privately).

## Results

| Check | What ran | Outcome |
|---|---|---|
| Go program (`make gohost-test`, part of `make check`) | 20 goroutines in loops without function calls, a SIGURG handler installed before `InitEx`, then three garbage collections under a 30 s watchdog | after `InitEx` the SIGURG handler is the library's; the three collections took 32, 43 and 62 ms; passed |
| C programs | the full `make check` | all pass, as in 0.7.5 |
| Go program on the reader VM (glibc 2.34) | the same test program, built in the builder, against rc1 and, as a control, against 0.7.5-rc1 | rc1: passed, collections 20 to 40 ms; 0.7.5-rc1: no progress, stopped by its 30 s watchdog |
| Whole reads, 8.0.3, physical hosts, through vCenter | NFS and VMFS fixtures over HotAdd, NBDSSL and NBD, VMware's library alongside, NFC version 11 | VMware's library: 6 of 6 golden. rc1: 5 of 6 golden in the first run; the sixth (VMFS over NBDSSL) stopped with 14009 on an I/O error of the host's datastore, which also stopped VMware's library in a re-run; rc1 was golden in three re-runs (see "The failed read") |
| virt-v2v `-o null` of the NFS fixture | over NBDSSL and NBD, with VMware's library and with rc1 | 4 of 4 succeeded; every connection on the transport asked for; the guest was inspected (Debian) |
| After the runs | | no port 902 rules left; the reader had only its own disk; the HotAdd journal was empty |

## The failed read

In the first run, rc1's whole read of the VMFS fixture over NBDSSL stopped
after about 14 GiB of 20 GiB: `VixDiskLib_Read` returned **14009** with
`nfc: unexpected reply from the host: bad frame magic 0x4163664e`. VMware's
library had read the same disk golden just before.

The same read was then run seven more times in a row, at the same snapshot
(evidence kept privately): rc1 and 0.7.5-rc1 three
times each, alternately, then VMware's library once. The six OpenVDDK reads
returned the golden hash. VMware's library failed after about 16.6 GiB with
**1**; its log shows the host's own error, four times:
`An IO operation failed: DiskLib error 393225: No such device or address`.
The host could not read its datastore at that moment.

So the cause is on the host's side: a passing I/O error on the datastore
(we assume on the iSCSI path to the storage; not examined further). 0.7.6 is
not involved: VMware's library failed the same way, and the 0.7.6 change
runs only at start-up and only when a SIGURG handler already exists, which
is not the case for `vixcopy`.

The two libraries report such an error differently. `0x4163664e` is the
text `NfcA`, very likely the start of the host's error text
(`NfcAioProcessSrvOpIoCallback: …`). OpenVDDK did not read it as an error
message and answered 14009 with a protocol error; VMware's library answered
1 and logged the host's text. Both failed safely: an error, no wrong data.
OpenVDDK's NFC code is the same as in 0.7.5, so 0.7.5 answers the same way;
0.7.6 does not change it.

## Not covered

- vSphere 9.1.1, 7.0 and 6.7: not run for this release; 0.7.6 changes no
  transport or read code.
- The handling of the host's error message described above (14009 and a
  protocol error, where VMware's library answers 1 with the host's text):
  left for a later release, tracked in openvddk/openvddk#11.
- The release build from the public repository's tag, and its check: they
  follow the merge.
- The read rates in the evidence are not a speed comparison.
