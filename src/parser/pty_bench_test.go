package parser

import (
	"bytes"
	"slices"
	"testing"
)

// PTYs with ONLCR expand LF to CRLF, and Darwin delivers roughly 1 KiB per
// read. These change the grid work and how often sequences cross chunks.
func BenchmarkPTY(b *testing.B) {
	for _, c := range []struct {
		name string
		data []byte
	}{{"plain", corpusPlain(100000)}, {"sgr", corpusSGR(50000)}, {"cursor", corpusCursor(30000)}} {
		b.Run(c.name, func(b *testing.B) {
			data := bytes.ReplaceAll(c.data, []byte("\n"), []byte("\r\n"))
			term := NewTerminal(74, 22)
			term.Process(data)
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			b.ResetTimer()
			for range b.N {
				for chunk := range slices.Chunk(data, 1024) {
					term.Process(chunk)
				}
			}
		})
	}
}
