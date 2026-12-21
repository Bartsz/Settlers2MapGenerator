package internalmapmanipulation

import (
	"encoding/binary"
	"fmt"
)

func validateSWDDimensions(b []byte, expectedW, expectedH int) error {
	s, e := parseSwd(b)
	if e != nil {
		return e
	}
	if s.width != expectedW || s.height != expectedH {
		return fmt.Errorf("SWD has %dx%d, wanted %dx%d", s.width, s.height, expectedW, expectedH)
	}
	for _, o := range []int{0x1e, 0x92c} {
		if int(binary.LittleEndian.Uint16(b[o:])) != expectedW {
			return fmt.Errorf("incorrect width in SWD header at 0x%x", o)
		}
	}
	for _, o := range []int{0x20, 0x92e} {
		if int(binary.LittleEndian.Uint16(b[o:])) != expectedH {
			return fmt.Errorf("incorrect height in SWD header at 0x%x", o)
		}
	}
	return nil
}
