package player

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"sync"

	"github.com/mewkiz/flac"
	"github.com/mewkiz/flac/frame"
	"github.com/mewkiz/flac/meta"
)

// flacStream decodes a FLAC download for package audio: the lossless and
// Hi-Res streams. Its frames stand alone, borrowing nothing from those
// before, so a seek lands on the very sample: decoding from the frame that
// holds it, found by its header near where the bytes say it is.
type flacStream struct {
	dl      *download
	ctx     context.Context
	info    *meta.StreamInfo
	start   int64 // the first frame's byte, after the metadata
	r       *bufio.Reader
	probe   *bufio.Reader
	pos     int64      // the frame Read returns next
	skip    int64      // frames to drop before it, after a seek
	pend    []float32  // decoded, and not yet read: stereo
	pcm     []float32  // base of pend, retained as its samples are consumed
	samples [8][]int32 // the FLAC decoder's temporary PCM, one buffer per channel
	spec    *spectrum
	drop    func() // lets the download go, as the stream closes
	once    sync.Once
}

func openFLACStream(dl *download, measure bool) (*flacStream, error) {
	return openFLACStreamCtx(nil, dl, measure)
}

func openFLACStreamCtx(ctx context.Context, dl *download, measure bool) (*flacStream, error) {
	start, err := flacDataStartCtx(ctx, dl)
	if err != nil {
		return nil, err
	}
	from, err := id3SizeCtx(ctx, dl)
	if err != nil {
		return nil, err
	}
	st, err := flac.New(bytes.NewReader(dl.peek(from, int(start-from))))
	if err != nil {
		return nil, err
	}
	s := &flacStream{dl: dl, ctx: ctx, info: st.Info, start: start, drop: dl.Close}
	if s.info.NChannels == 0 || s.info.SampleRate == 0 {
		return nil, errors.New("flac: no stream info")
	}
	if measure {
		s.spec = newSpectrum(int(s.info.SampleRate))
	}
	s.r = bufio.NewReaderSize(&downloadReader{d: dl, pos: start, ctx: ctx}, 64<<10)
	return s, nil
}

// flacDataStart returns where a FLAC file's first frame starts, after its
// ID3 tag, if any, and its metadata blocks.
func flacDataStart(dl *download) (int64, error) {
	return flacDataStartCtx(nil, dl)
}

func flacDataStartCtx(ctx context.Context, dl *download) (int64, error) {
	off, err := id3SizeCtx(ctx, dl)
	if err != nil {
		return 0, err
	}
	n, err := dl.waitForCtx(ctx, off+4)
	if err != nil {
		return 0, err
	}
	if n < off+4 || string(dl.peek(off, 4)) != "fLaC" {
		return 0, errors.New("flac: not a FLAC file")
	}
	off += 4
	for {
		n, err := dl.waitForCtx(ctx, off+4)
		if err != nil {
			return 0, err
		}
		if n < off+4 {
			return 0, io.ErrUnexpectedEOF
		}
		h := dl.peek(off, 4)
		last := h[0]&0x80 != 0
		off += 4 + (int64(h[1])<<16 | int64(h[2])<<8 | int64(h[3]))
		if last {
			n, err := dl.waitForCtx(ctx, off)
			if err != nil {
				return 0, err
			}
			if n < off {
				return 0, io.ErrUnexpectedEOF
			}
			return off, nil
		}
	}
}

func (s *flacStream) SampleRate() int { return int(s.info.SampleRate) }
func (s *flacStream) Channels() int   { return 2 }

func (s *flacStream) Len() int64 {
	if s.info.NSamples == 0 {
		return -1
	}
	return int64(s.info.NSamples)
}

// parse parses the frame r is at: its header, then its samples, taking
// what the header leaves to the stream info from there.
func (s *flacStream) parse(r io.Reader, samples [][]int32) (*frame.Frame, error) {
	f, err := frame.New(r)
	if err != nil {
		return nil, err
	}
	if f.BitsPerSample == 0 {
		f.BitsPerSample = s.info.BitsPerSample
	}
	if f.SampleRate == 0 {
		f.SampleRate = s.info.SampleRate
	}
	if err := f.ParseWithSampleBuffers(samples); err != nil {
		return nil, err
	}
	return f, nil
}

func (s *flacStream) Read(dst []float32) (int, error) {
	for len(s.pend) == 0 {
		// QQ FLAC files can carry tags after their audio frames. Once the
		// declared samples are consumed, those bytes are not another frame.
		if s.info.NSamples > 0 && s.pos >= int64(s.info.NSamples) {
			return 0, io.EOF
		}
		f, err := s.parse(s.r, s.samples[:])
		if err != nil {
			if s.ctx != nil && s.ctx.Err() != nil {
				return 0, s.ctx.Err()
			}
			if err == io.ErrUnexpectedEOF {
				err = io.EOF
			}
			return 0, err
		}
		s.decode(f)
	}
	n := copy(dst[:len(dst)/2*2], s.pend)
	s.pend = s.pend[n:]
	s.spec.feed(s.pos, dst[:n])
	s.pos += int64(n / 2)
	return n, nil
}

// decode adds a frame's samples to those pending, in stereo, but those to
// skip.
func (s *flacStream) decode(f *frame.Frame) {
	n := int64(f.BlockSize)
	from := min(s.skip, n)
	s.skip -= from
	if from == n {
		return
	}
	left, right := f.Subframes[0].Samples, f.Subframes[0].Samples
	if len(f.Subframes) > 1 {
		right = f.Subframes[1].Samples
	}
	scale := float32(1 / math.Exp2(float64(f.BitsPerSample-1)))
	count := int(n - from)
	if cap(s.pcm) < count*2 {
		s.pcm = make([]float32, count*2)
	}
	out := s.pcm[:count*2]
	for i := range count {
		idx := from + int64(i)
		out[2*i] = float32(left[idx]) * scale
		out[2*i+1] = float32(right[idx]) * scale
	}
	s.pend = out
}

// SetPosition goes to frame: to the frame of FLAC holding it, then drops
// what comes before it there. It finds that frame by the secant method,
// guessing where in the bytes it is from the frames found on either side,
// until one is found less than a second before it.
func (s *flacStream) SetPosition(target int64) error {
	if target < 0 {
		target = 0
	}
	total := int64(s.info.NSamples)
	size := s.dl.size
	if size <= 0 {
		var err error
		size, err = s.dl.waitForCtx(s.ctx, math.MaxInt64)
		if err != nil {
			return err
		}
	}
	// Probe before the estimated frame: scanning forwards from inside the
	// target frame can find its successor, then miss every header before
	// that upper bound and fall back to decoding the entire song prefix.
	frameBytes := int64(s.info.FrameSizeMax)
	if frameBytes == 0 {
		frameBytes = int64(s.info.BlockSizeMax)*int64(s.info.NChannels)*int64((s.info.BitsPerSample+7)/8) + 64
	}
	loOff, lo := s.start, int64(0)
	hiOff, hi := size, total
	for tries := 0; tries < 8 && target-lo > int64(s.info.SampleRate) && hi > lo; tries++ {
		guess := loOff + int64(float64(hiOff-loOff)*float64(target-lo)/float64(hi-lo)) - frameBytes
		off, at, ok := s.frameAfter(max(guess, loOff+1), hiOff)
		if !ok {
			if s.ctx != nil && s.ctx.Err() != nil {
				return s.ctx.Err()
			}
			break
		}
		if at > target {
			hiOff, hi = off, at
		} else {
			loOff, lo = off, at
		}
	}
	if s.ctx != nil && s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	if s.r == nil {
		s.r = bufio.NewReaderSize(&downloadReader{d: s.dl, pos: loOff, ctx: s.ctx}, 64<<10)
	} else {
		s.r.Reset(&downloadReader{d: s.dl, pos: loOff, ctx: s.ctx})
	}
	s.pos, s.skip, s.pend = target, target-lo, s.pend[:0]
	s.spec.seek()
	return nil
}

// frameAfter returns where the first whole frame at or after off and
// before end starts, and the frame of sound it starts with. Bytes that
// only look like a frame's header within the audio fail its checksums.
func (s *flacStream) frameAfter(off, end int64) (int64, int64, bool) {
	w := window{dl: s.dl, ctx: s.ctx}
	for ; off+2 < end; off++ {
		if !w.ensure(off + 2) {
			return 0, 0, false
		}
		b := w.at(off, 2)
		if len(b) < 2 {
			return 0, 0, false
		}
		if b[0] != 0xff || b[1]&0xfe != 0xf8 {
			continue
		}
		if at, ok := s.frameAt(off); ok {
			return off, at, true
		}
		if s.ctx != nil && s.ctx.Err() != nil {
			return 0, 0, false
		}
	}
	return 0, 0, false
}

// frameAt returns the frame of sound the frame of FLAC at off starts with,
// if a whole one is there. The decoder may panic on bytes that only
// passed the header's checksum.
func (s *flacStream) frameAt(off int64) (at int64, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	if s.probe == nil {
		s.probe = bufio.NewReaderSize(&downloadReader{d: s.dl, pos: off, ctx: s.ctx}, 16<<10)
	} else {
		s.probe.Reset(&downloadReader{d: s.dl, pos: off, ctx: s.ctx})
	}
	f, err := s.parse(s.probe, s.samples[:])
	if err != nil || f.Channels.Count() != int(s.info.NChannels) {
		return 0, false
	}
	// Fixed-blocksize FLAC codes the frame index; the final frame may be shorter
	// than BlockSizeMin, so mewkiz/flac's Frame.SampleNumber underestimates it.
	if f.HasFixedBlockSize && s.info.BlockSizeMin > 0 {
		return int64(f.Num * uint64(s.info.BlockSizeMin)), true
	}
	return int64(f.SampleNumber()), true
}

func (s *flacStream) Close() error {
	s.once.Do(s.drop)
	return nil
}

func (s *flacStream) source() (*download, *spectrum) { return s.dl, s.spec }
