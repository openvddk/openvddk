// Copyright 2026 Andrija Panic and the OpenVDDK contributors
// SPDX-License-Identifier: Apache-2.0

// gohost is a consumer written in Go (issue #5). Go preempts a goroutine that
// runs without function calls only through SIGURG. When the library's own Go
// runtime started at InitEx, it took SIGURG over, the consumer's preemption
// requests were lost, and the consumer's garbage collector waited forever for
// such a goroutine.
//
//	gohost
//
// It starts one goroutine per processor in a loop without calls, calls
// VixDiskLib_InitEx, then asks for three garbage collections and makes one
// more library call. A C watchdog thread ends the process with status 1 if
// that does not finish in time; it keeps running while the Go side is stuck.
// Exit status 0 means the consumer's runtime could still stop its goroutines.
//
// It is its own module so that `go vet ./...` and `go test ./...` of the
// library, which have no library to link against, leave it alone.
package main

/*
#cgo LDFLAGS: -ldl -lpthread
#define _GNU_SOURCE
#include <dlfcn.h>
#include <pthread.h>
#include <signal.h>
#include <stdio.h>
#include <string.h>
#include <unistd.h>

#include "openvix/vixdisklib_abi.h"

static const char *sigurg_owner(void)
{
	struct sigaction sa;
	Dl_info info;
	memset(&sa, 0, sizeof sa);
	sigaction(SIGURG, NULL, &sa);
	if (sa.sa_handler == SIG_DFL) return "SIG_DFL";
	if (sa.sa_handler == SIG_IGN) return "SIG_IGN";
	if (dladdr((void *)sa.sa_sigaction, &info) == 0 || info.dli_fname == NULL) return "unknown";
	return info.dli_fname;
}

static unsigned watchdog_seconds;

static void *watchdog(void *arg)
{
	(void)arg;
	sleep(watchdog_seconds);
	fprintf(stderr, "gohost: FAIL: no progress within %u s; the consumer's garbage "
		"collector could not stop its goroutines (SIGURG handler in %s)\n",
		watchdog_seconds, sigurg_owner());
	_exit(1);
	return NULL;
}

static void start_watchdog(unsigned seconds)
{
	pthread_t t;
	watchdog_seconds = seconds;
	pthread_create(&t, NULL, watchdog, NULL);
	pthread_detach(t);
}

static VixError init_lib(void)
{
	return VixDiskLib_InitEx(8, 0, NULL, NULL, NULL, NULL, NULL);
}
*/
import "C"

import (
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"time"
)

func main() {
	C.start_watchdog(30)
	n := runtime.GOMAXPROCS(0)
	fmt.Printf("gohost: %d goroutines without preemption points; SIGURG handler before InitEx in %s\n",
		n, C.GoString(C.sigurg_owner()))

	// Half of them run while InitEx starts the library's runtime, so the
	// consumer is preempting goroutines around that moment.
	var stop atomic.Bool
	spin := func() {
		for !stop.Load() {
		}
	}
	for i := 0; i < n/2; i++ {
		go spin()
	}
	if rc := C.init_lib(); rc != C.VIX_OK {
		fmt.Fprintf(os.Stderr, "gohost: FAIL: InitEx = %d\n", uint64(rc))
		os.Exit(1)
	}
	fmt.Printf("gohost: InitEx ok; SIGURG handler now in %s\n", C.GoString(C.sigurg_owner()))
	for i := n / 2; i < n; i++ {
		go spin()
	}
	time.Sleep(100 * time.Millisecond)

	for i := 1; i <= 3; i++ {
		t := time.Now()
		runtime.GC()
		fmt.Printf("gohost: GC %d took %s\n", i, time.Since(t).Round(time.Microsecond))
	}
	modes := C.GoString(C.VixDiskLib_ListTransportModes())
	stop.Store(true)
	C.VixDiskLib_Exit()
	fmt.Printf("gohost: ok, transports %q\n", modes)
}
