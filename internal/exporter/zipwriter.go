package exporter

import (
	"archive/zip"
	"compress/flate"
	"io"
	"sync"
)

// Emails are mostly base64 attachments, which deflate's harder levels barely
// shrink further: on 387 MB of mock mail the default level took 8.0 s for
// 286 MB of output and BestSpeed 1.4 s for 288 MB. Since an export is bound
// by that one compressing core, the fastest level makes it about 5x faster
// for a zip under 1% bigger.
const zipLevel = flate.BestSpeed

// flateWriters reuses compressors across entries: each one allocates
// several hundred KB, and a library export writes one entry per email.
var flateWriters sync.Pool

type pooledFlate struct{ *flate.Writer }

func (p pooledFlate) Close() error {
	err := p.Writer.Close()
	flateWriters.Put(p.Writer)
	return err
}

func fastDeflate(w io.Writer) (io.WriteCloser, error) {
	if fw, ok := flateWriters.Get().(*flate.Writer); ok {
		fw.Reset(w)
		return pooledFlate{fw}, nil
	}
	fw, err := flate.NewWriter(w, zipLevel)
	if err != nil {
		return nil, err
	}
	return pooledFlate{fw}, nil
}

// newZipWriter is zip.NewWriter with the fast deflate level.
func newZipWriter(w io.Writer) *zip.Writer {
	zw := zip.NewWriter(w)
	zw.RegisterCompressor(zip.Deflate, fastDeflate)
	return zw
}
