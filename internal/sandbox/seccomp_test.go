package sandbox

import "testing"

// verdict runs the filter on one system call, for the architectures the test machine is not.
func verdict(t *testing.T, arch, nr, arg0 uint32) uint32 {
	var a uint32
	for pc := 0; pc < len(filter); pc++ {
		i, cond := filter[pc], false
		switch i.code {
		case 0x20:
			a = map[uint32]uint32{0: nr, 4: arch, 16: arg0}[i.k]
			continue
		case 0x54:
			a &= i.k
			continue
		case 0x05:
			pc += int(i.k)
			continue
		case 0x06:
			return i.k
		case 0x15:
			cond = a == i.k
		case 0x25:
			cond = a > i.k
		case 0x35:
			cond = a >= i.k
		case 0x45:
			cond = a&i.k != 0
		default:
			t.Fatalf("unknown instruction %#x", i.code)
		}
		if cond {
			pc += int(i.jt)
		} else {
			pc += int(i.jf)
		}
	}
	t.Fatal("the program ran off its end")
	return 0
}

func TestFilter(t *testing.T) {
	const allow, enosys, eperm, kill = 0x7fff0000, 0x00050026, 0x00050001, 0x80000000
	const untraced, sigchld = 0x00800000, 17
	for arch, clone := range map[uint32]uint32{0xc000003e: 56, 0xc00000b7: 220, 0x40000003: 120, 0x40000028: 120} {
		for _, c := range []struct{ nr, arg0, want uint32 }{
			{clone, sigchld, allow}, {clone, untraced | sigchld, eperm}, {435, 0, enosys},
			{424, 0, allow}, {425, 0, enosys}, {427, 0, enosys}, {428, 0, allow}, {1, untraced, allow},
		} {
			if got := verdict(t, arch, c.nr, c.arg0); got != c.want {
				t.Errorf("arch %#x call %d arg %#x: got %#x want %#x", arch, c.nr, c.arg0, got, c.want)
			}
		}
	}
	if got := verdict(t, 0xc00000f3, 56, 0); got != kill {
		t.Errorf("unknown architecture: got %#x", got)
	}
}
