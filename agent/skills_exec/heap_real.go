package skills_exec

import (
	"fmt"
	"runtime"
	"unsafe"
)

// HeapSequenceReal performs a local allocation spray and returns real addresses.
// Safe: only touches process heap, no target exploitation.
func HeapSequenceReal(count int) (addrs []string, evidence string) {
	if count <= 0 || count > 64 {
		count = 8
	}
	var ptrs []unsafe.Pointer
	for i := 0; i < count; i++ {
		b := make([]byte, 64)
		ptrs = append(ptrs, unsafe.Pointer(&b[0]))
		runtime.KeepAlive(b)
	}
	for _, p := range ptrs {
		addrs = append(addrs, fmt.Sprintf("%p", p))
	}
	evidence = fmt.Sprintf("heap_real sprayed=%d first=%s", len(addrs), addrs[0])
	return
}
