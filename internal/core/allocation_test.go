// Copyright 2026 Andrija Panic and the OpenVDDK contributors
// SPDX-License-Identifier: Apache-2.0

package core

import (
	"errors"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vmware/govmomi/simulator"
	"github.com/vmware/govmomi/vim25/methods"
	"github.com/vmware/govmomi/vim25/mo"
	"github.com/vmware/govmomi/vim25/soap"
	"github.com/vmware/govmomi/vim25/types"

	"github.com/openvddk/openvddk/internal/transport"
)

const mib = 2048 // sectors

// cbtDefect answers vCenter's QueryChangedDiskAreas the way a disk with a
// changed block tracking defect can (for example Broadcom KB 313038): a
// map smaller than the data, here only the first MiB in use. It counts
// the calls. The library must never ask for it (issue #14, D-0056).
type cbtDefect struct {
	self     types.ManagedObjectReference
	capacity int64
	calls    *atomic.Int32
}

func (c *cbtDefect) Reference() types.ManagedObjectReference { return c.self }

func (c *cbtDefect) QueryChangedDiskAreas(req *types.QueryChangedDiskAreas) soap.HasFault {
	c.calls.Add(1)
	return &methods.QueryChangedDiskAreasBody{Res: &types.QueryChangedDiskAreasResponse{Returnval: types.DiskChangeInfo{
		StartOffset: req.StartOffset,
		Length:      c.capacity - req.StartOffset,
		ChangedArea: []types.DiskChangeExtent{{Start: 0, Length: 1 << 20}},
	}}}
}

// vcenter records the calls a simulated vCenter received.
type vcenter struct {
	mu    sync.Mutex
	names map[string]int
	cbt   atomic.Int32 // QueryChangedDiskAreas calls
}

func (v *vcenter) saw(name string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.names[name]
}

// allocDisk registers a disk handle of the given size on a simulated
// vCenter whose QueryChangedDiskAreas answers with a map that is too small.
// The VM is not in the simulator's inventory, so the session's own view of
// the inventory does not take the call from cbtDefect.
func allocDisk(t *testing.T, mode transport.Mode, sectors uint64) (uint64, *vcenter) {
	t.Helper()
	m := simulator.VPX()
	p := simParams(t, m)
	const vm = "vm-src"
	vc := &vcenter{names: map[string]int{}}
	m.Map().Handler = func(_ *simulator.Context, meth *simulator.Method) (mo.Reference, types.BaseMethodFault) {
		vc.mu.Lock()
		vc.names[meth.Name]++
		vc.mu.Unlock()
		if meth.Name == "QueryChangedDiskAreas" {
			return &cbtDefect{self: meth.This, capacity: int64(sectors) * 512, calls: &vc.cbt}, nil
		}
		return nil, nil
	}
	c := &Connection{params: p, vm: vm, disks: map[uint64]*Disk{}, connected: time.Now()}
	d := &Disk{conn: c, mode: mode, path: "[LocalDS_0] src/src.vmdk", sectors: sectors, vm: vm,
		readOnly: true, opened: time.Now()}
	h, err := disks.Add(d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		disks.Remove(h)
		c.logout()
	})
	return h, vc
}

func query(t *testing.T, h, start, count, chunk uint64) []Block {
	t.Helper()
	bs, err := QueryAllocated(h, start, count, chunk)
	if err != nil {
		t.Fatalf("QueryAllocated(%d, %d, %d): %v", start, count, chunk, err)
	}
	return bs
}

func linesWith(lines []string, s string) []string {
	var out []string
	for _, l := range lines {
		if strings.Contains(l, s) {
			out = append(out, l)
		}
	}
	return out
}

const noHostMap = "the ESXi host's allocation map is not available over NFC"

// When the host's map cannot be had over NFC (here the simulated vCenter
// refuses the NFC ticket), every query reports the whole requested range,
// clipped to the disk, and vCenter's changed block map is never asked for:
// a changed block tracking defect cannot make a copier skip data (issue
// #14). One line says so, once per disk.
func TestQueryAllocatedNoHostMapReportsWholeRange(t *testing.T) {
	logs := captureLog(t)
	const sectors = 16 * mib
	h, vc := allocDisk(t, transport.HotAdd, sectors)

	if got, want := query(t, h, 0, sectors, 128), []Block{{0, sectors}}; !reflect.DeepEqual(got, want) {
		t.Errorf("whole disk: got %v, want %v", got, want)
	}
	if got, want := query(t, h, 4*mib, 4*mib, 2048), []Block{{4 * mib, 4 * mib}}; !reflect.DeepEqual(got, want) {
		t.Errorf("a range inside the disk: got %v, want %v", got, want)
	}
	// A range that crosses the end of the disk is clipped to it.
	if got, want := query(t, h, sectors-2048, 4096, 2048), []Block{{sectors - 2048, 2048}}; !reflect.DeepEqual(got, want) {
		t.Errorf("a range crossing the end: got %v, want %v", got, want)
	}

	if vc.saw("RetrieveInternalContent") == 0 {
		t.Error("the host's map was not asked for (no NFC ticket request reached vCenter)")
	}
	if n := vc.cbt.Load(); n != 0 {
		t.Errorf("vCenter's QueryChangedDiskAreas was called %d time(s)", n)
	}
	notes := linesWith(*logs, noHostMap)
	if len(notes) != 1 {
		t.Fatalf("%d lines say the host's map is not available, want 1: %q", len(notes), *logs)
	}
	if !strings.Contains(notes[0], "whole requested range") || strings.Contains(notes[0], "vCenter") {
		t.Errorf("the line does not say the whole range is reported: %q", notes[0])
	}
}

// With the host out of reach (port 902 refused) the first query tries NFC
// once; that disk's later queries do not wait for it again. Every answer
// is the whole range, over HotAdd and over NBDSSL (whose own NFC session
// answers the query), and vCenter's changed block map is never asked for.
func TestQueryAllocatedHostUnreachableReportsWholeRange(t *testing.T) {
	for _, mode := range []transport.Mode{transport.HotAdd, transport.NBDSSL} {
		t.Run(string(mode), func(t *testing.T) {
			logs := captureLog(t)
			var tries atomic.Int32
			saved := hostMap
			hostMap = func(*Disk, uint64, uint64, uint64) ([]Block, error) {
				tries.Add(1)
				return nil, errors.New("nfc: connect host.example:902: connection refused")
			}
			t.Cleanup(func() { hostMap = saved })
			const sectors = 8 * mib
			h, vc := allocDisk(t, mode, sectors)

			// The last query's 64 MiB chunk is larger than the disk: the
			// range is clipped to the disk's end.
			for _, q := range []struct{ start, count, chunk uint64 }{{0, sectors, 128}, {mib, 2 * mib, 2048}, {0, 131072, 131072}} {
				want := []Block{{q.start, min(q.count, sectors-q.start)}}
				if got := query(t, h, q.start, q.count, q.chunk); !reflect.DeepEqual(got, want) {
					t.Errorf("%+v: got %v, want %v", q, got, want)
				}
			}
			if n := tries.Load(); n != 1 {
				t.Errorf("NFC tried %d times, want 1", n)
			}
			if n := vc.cbt.Load(); n != 0 {
				t.Errorf("vCenter's QueryChangedDiskAreas was called %d time(s)", n)
			}
			if vc.saw("Login") != 0 {
				t.Error("a vCenter session was opened for the allocation map")
			}
			if notes := linesWith(*logs, noHostMap); len(notes) != 1 || !strings.Contains(notes[0], "connection refused") {
				t.Errorf("want one line with the reason, got %q", notes)
			}
		})
	}
}

// When the host answers, its map is the answer, unchanged: every query asks
// the host (one NFC session per query, as the reference), the blocks are
// returned as the host gave them, and vCenter is not asked.
func TestQueryAllocatedHostMapUnchanged(t *testing.T) {
	logs := captureLog(t)
	host := []Block{{0, 2048}, {4096, 2048}, {8 * 2048, 4096}}
	var tries atomic.Int32
	saved := hostMap
	hostMap = func(_ *Disk, start, end, chunk uint64) ([]Block, error) {
		tries.Add(1)
		return host, nil
	}
	t.Cleanup(func() { hostMap = saved })
	h, vc := allocDisk(t, transport.HotAdd, 16*mib)

	for i := 0; i < 3; i++ {
		if got := query(t, h, 0, 16*mib, 2048); !reflect.DeepEqual(got, host) {
			t.Errorf("query %d: got %v, want the host's map %v", i, got, host)
		}
	}
	if n := tries.Load(); n != 3 {
		t.Errorf("the host was asked %d times, want 3", n)
	}
	if n := vc.cbt.Load(); n != 0 {
		t.Errorf("vCenter's QueryChangedDiskAreas was called %d time(s)", n)
	}
	if len(linesWith(*logs, "(the ESXi host's map over NFC)")) != 3 || len(linesWith(*logs, noHostMap)) != 0 {
		t.Errorf("log: %q", *logs)
	}
}
