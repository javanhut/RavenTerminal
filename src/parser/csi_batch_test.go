package parser

import (
	"reflect"
	"strings"
	"testing"
)

func TestBatchCSIMatchesFragmentedInput(t *testing.T) {
	for _, seq := range []string{
		"hi\x1b[31mred\x1b[0m\x1b[2;3Hxyz\x1b[K",
		"\x1b[38:2::1:2:3mxyz\x1b[?7l\x1b[1;4m1234567890",
		"\x1b[1\x18ab\x1b[1\n;2Habc\x1b[4\x1b[3mdef",
		"\x1b[" + strings.Repeat("1", maxCSILen) + "mtest",
		"\x1b[?1049hxyz\x1b[?1049lreturned",
	} {
		fast, slow := NewTerminal(9, 4), NewTerminal(9, 4)
		data := []byte(seq)
		fast.Process(data)
		for i := range data {
			slow.Process(data[i : i+1])
		}
		clear(data)
		for _, term := range []*Terminal{fast, slow} {
			term.Process([]byte("\x1b[3"))
			term.Process([]byte("2m!"))
		}
		if fast.state != slow.state || fast.Grid.CursorCol != slow.Grid.CursorCol || fast.Grid.CursorRow != slow.Grid.CursorRow {
			t.Fatal("parser state mismatch")
		}
		for y := range 4 {
			for x := range 9 {
				if !reflect.DeepEqual(fast.Grid.GetCell(x, y), slow.Grid.GetCell(x, y)) {
					t.Fatalf("different cell at %d,%d for %.50q", x, y, seq)
				}
			}
		}
	}
}

func TestPrintableRunBoundaries(t *testing.T) {
	for offset := range 8 {
		for b := range 256 {
			data := []byte(strings.Repeat("a", offset+1) + string([]byte{byte(b)}) + "abcdefghijk\r\nend")
			fast, slow := NewTerminal(24, 2), NewTerminal(24, 2)
			fast.Process(data)
			for i := range data {
				slow.Process(data[i : i+1])
			}
			if fast.state != slow.state || fast.utf8Remaining != slow.utf8Remaining || !reflect.DeepEqual(fast.Grid.Snapshot(nil), slow.Grid.Snapshot(nil)) {
				t.Fatalf("byte %#x at offset %d changed batch behavior", b, offset)
			}
		}
	}
}
