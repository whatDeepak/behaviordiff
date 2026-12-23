package sandbox

import "encoding/binary"

// Filter is a seccomp program that makes io_uring_setup, io_uring_enter and io_uring_register fail
// with ENOSYS, as on a kernel without them, and allows everything else. Work done through io_uring
// is not a system call, so strace cannot see it.
//
// The three numbers, 425 to 427, are the same on every architecture, so the program does not check
// which one made the call. Clearing bit 30 covers the x32 forms.
func Filter() []byte {
	var b []byte
	for _, i := range []struct {
		code   uint16
		jt, jf uint8
		k      uint32
	}{
		{0x20, 0, 0, 0},               // load the system call number
		{0x54, 0, 0, 0xbfffffff},      // clear the x32 bit
		{0x35, 0, 2, 425},             // below 425: allow
		{0x25, 1, 0, 427},             // above 427: allow
		{0x06, 0, 0, 0x00050000 | 38}, // return ENOSYS
		{0x06, 0, 0, 0x7fff0000},      // allow
	} {
		b = binary.LittleEndian.AppendUint16(b, i.code)
		b = append(b, i.jt, i.jf)
		b = binary.LittleEndian.AppendUint32(b, i.k)
	}
	return b
}
