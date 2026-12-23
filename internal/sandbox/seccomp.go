package sandbox

import "encoding/binary"

type instruction struct {
	code   uint16
	jt, jf uint8
	k      uint32
}

// filter closes ways around the trace. io_uring (calls 425 to 427) does file work that is not a
// system call, and strace does not follow a child cloned with CLONE_UNTRACED. clone3 takes its flags
// by pointer, which a filter cannot read, so it fails with ENOSYS and libc falls back to clone.
// clone has a different number on each architecture; the others do not. Jumps count the
// instructions they skip.
var filter = []instruction{
	{0x20, 0, 0, 4},               //  0: load the architecture
	{0x15, 4, 0, 0xc000003e},      //  1: x86-64 -> 6
	{0x15, 7, 0, 0xc00000b7},      //  2: arm64 -> 10
	{0x15, 9, 0, 0x40000003},      //  3: i386 -> 13
	{0x15, 8, 0, 0x40000028},      //  4: arm -> 13
	{0x06, 0, 0, 0x80000000},      //  5: any other: kill the process
	{0x20, 0, 0, 0},               //  6: x86-64: load the call number
	{0x54, 0, 0, 0xbfffffff},      //  7: clear the x32 bit
	{0x15, 11, 0, 56},             //  8: clone -> 20
	{0x05, 0, 0, 5},               //  9: -> 15
	{0x20, 0, 0, 0},               // 10: arm64: load the call number
	{0x15, 8, 0, 220},             // 11: clone -> 20
	{0x05, 0, 0, 2},               // 12: -> 15
	{0x20, 0, 0, 0},               // 13: 32-bit: load the call number
	{0x15, 5, 0, 120},             // 14: clone -> 20
	{0x15, 2, 0, 435},             // 15: clone3 -> 18
	{0x35, 0, 2, 425},             // 16: below 425 -> 19
	{0x25, 1, 0, 427},             // 17: above 427 -> 19
	{0x06, 0, 0, 0x00050000 | 38}, // 18: return ENOSYS
	{0x06, 0, 0, 0x7fff0000},      // 19: allow
	{0x20, 0, 0, 16},              // 20: clone: load the flags
	{0x45, 0, 1, 0x00800000},      // 21: without CLONE_UNTRACED -> 23
	{0x06, 0, 0, 0x00050000 | 1},  // 22: return EPERM
	{0x06, 0, 0, 0x7fff0000},      // 23: allow
}

// Filter is the seccomp program in the form bwrap reads.
func Filter() []byte {
	var b []byte
	for _, i := range filter {
		b = binary.LittleEndian.AppendUint16(b, i.code)
		b = append(b, i.jt, i.jf)
		b = binary.LittleEndian.AppendUint32(b, i.k)
	}
	return b
}
