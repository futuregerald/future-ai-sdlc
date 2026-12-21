package syncbundle

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"golang.org/x/crypto/argon2"
)

const (
	Magic               = "SDLCSYNC"
	FormatVersion       = uint16(1)
	KDFArgon2id         = uint8(1)
	HeaderSize          = 68
	SaltSize            = 32
	BaseNonceSize       = 12
	FrameHeaderSize     = 13
	GCMTagSize          = 16
	FlagData            = uint8(0x00)
	FlagFinal           = uint8(0x01)
	MinArgonTime        = uint32(1)
	MaxArgonTime        = uint32(32)
	DefaultArgonTime    = uint32(3)
	MinArgonMemKiB      = uint32(64)
	MaxArgonMemKiB      = uint32(1048576)
	DefaultArgonMemKiB  = uint32(65536)
	MinArgonThreads     = uint8(1)
	MaxArgonThreads     = uint8(32)
	DefaultArgonThreads = uint8(4)
	MinChunkSize        = uint32(1024)
	MaxChunkSize        = uint32(16 * 1024 * 1024)
	DefaultChunkSize    = uint32(1024 * 1024)
)

var (
	ErrInvalidMagic       = errors.New("invalid bundle magic")
	ErrUnsupportedVersion = errors.New("unsupported bundle version")
	ErrUnsupportedKDF     = errors.New("unsupported bundle kdf")
	ErrInvalidHeader      = errors.New("invalid bundle header")
	ErrEmptyPassword      = errors.New("empty encryption password")
	ErrAuthFailed         = errors.New("bundle authentication failed")
	ErrTruncatedStream    = errors.New("truncated encrypted stream")
	ErrTrailingData       = errors.New("unexpected trailing data after final chunk")
	ErrChunkTooLarge      = errors.New("chunk size exceeds maximum allowed")
)

type KDFParams struct {
	Time      uint32
	MemoryKiB uint32
	Threads   uint8
	ChunkSize uint32
}

type Header struct {
	Version      uint16
	KDF          uint8
	ArgonTime    uint32
	ArgonMemKiB  uint32
	ArgonThreads uint8
	Salt         [SaltSize]byte
	BaseNonce    [BaseNonceSize]byte
	ChunkSize    uint32
}

func DefaultKDFParams() KDFParams {
	return KDFParams{
		Time:      DefaultArgonTime,
		MemoryKiB: DefaultArgonMemKiB,
		Threads:   DefaultArgonThreads,
		ChunkSize: DefaultChunkSize,
	}
}

func validateHeaderParams(kdf uint8, argonTime, argonMemKiB uint32, argonThreads uint8, chunkSize uint32) error {
	if kdf != KDFArgon2id {
		return fmt.Errorf("%w: %d", ErrUnsupportedKDF, kdf)
	}
	if argonTime < MinArgonTime || argonTime > MaxArgonTime {
		return fmt.Errorf("%w: argon time %d out of bounds [%d..%d]", ErrInvalidHeader, argonTime, MinArgonTime, MaxArgonTime)
	}
	if argonThreads < MinArgonThreads || argonThreads > MaxArgonThreads {
		return fmt.Errorf("%w: argon threads %d out of bounds [%d..%d]", ErrInvalidHeader, argonThreads, MinArgonThreads, MaxArgonThreads)
	}
	minMem := MinArgonMemKiB
	if laneMin := 8 * uint32(argonThreads); laneMin > minMem {
		minMem = laneMin
	}
	if argonMemKiB < minMem || argonMemKiB > MaxArgonMemKiB {
		return fmt.Errorf("%w: argon memory %d KiB out of bounds [%d..%d]", ErrInvalidHeader, argonMemKiB, minMem, MaxArgonMemKiB)
	}
	if chunkSize > MaxChunkSize {
		return fmt.Errorf("%w: %d > %d", ErrChunkTooLarge, chunkSize, MaxChunkSize)
	}
	if chunkSize < MinChunkSize {
		return fmt.Errorf("%w: chunk size %d below minimum %d", ErrInvalidHeader, chunkSize, MinChunkSize)
	}
	return nil
}

func encodeHeader(h Header) [HeaderSize]byte {
	var buf [HeaderSize]byte
	copy(buf[0:8], Magic)
	binary.BigEndian.PutUint16(buf[8:10], h.Version)
	buf[10] = h.KDF
	binary.BigEndian.PutUint32(buf[11:15], h.ArgonTime)
	binary.BigEndian.PutUint32(buf[15:19], h.ArgonMemKiB)
	buf[19] = h.ArgonThreads
	copy(buf[20:52], h.Salt[:])
	copy(buf[52:64], h.BaseNonce[:])
	binary.BigEndian.PutUint32(buf[64:68], h.ChunkSize)
	return buf
}

func decodeHeader(buf [HeaderSize]byte) (Header, error) {
	if string(buf[0:8]) != Magic {
		return Header{}, ErrInvalidMagic
	}
	version := binary.BigEndian.Uint16(buf[8:10])
	if version != FormatVersion {
		return Header{}, fmt.Errorf("%w: %d", ErrUnsupportedVersion, version)
	}
	h := Header{
		Version:      version,
		KDF:          buf[10],
		ArgonTime:    binary.BigEndian.Uint32(buf[11:15]),
		ArgonMemKiB:  binary.BigEndian.Uint32(buf[15:19]),
		ArgonThreads: buf[19],
		ChunkSize:    binary.BigEndian.Uint32(buf[64:68]),
	}
	copy(h.Salt[:], buf[20:52])
	copy(h.BaseNonce[:], buf[52:64])
	if err := validateHeaderParams(h.KDF, h.ArgonTime, h.ArgonMemKiB, h.ArgonThreads, h.ChunkSize); err != nil {
		return Header{}, err
	}
	return h, nil
}

func deriveAEAD(password []byte, h Header) (cipher.AEAD, error) {
	key := argon2.IDKey(password, h.Salt[:], h.ArgonTime, h.ArgonMemKiB, h.ArgonThreads, 32)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func buildChunkNonce(base [BaseNonceSize]byte, chunkIndex uint64) [BaseNonceSize]byte {
	var nonce [BaseNonceSize]byte
	copy(nonce[:], base[:])
	v := binary.BigEndian.Uint64(nonce[4:12]) ^ chunkIndex
	binary.BigEndian.PutUint64(nonce[4:12], v)
	return nonce
}

func buildChunkAAD(headerBytes [HeaderSize]byte, chunkIndex uint64, flags uint8, plainLen uint32) [HeaderSize + FrameHeaderSize]byte {
	var aad [HeaderSize + FrameHeaderSize]byte
	copy(aad[:HeaderSize], headerBytes[:])
	binary.BigEndian.PutUint64(aad[HeaderSize:HeaderSize+8], chunkIndex)
	aad[HeaderSize+8] = flags
	binary.BigEndian.PutUint32(aad[HeaderSize+9:HeaderSize+13], plainLen)
	return aad
}

type encryptWriter struct {
	w           io.Writer
	header      Header
	headerBytes [HeaderSize]byte
	aead        cipher.AEAD
	chunkIndex  uint64
	buf         []byte
	cipherBuf   []byte
	closed      bool
	closeErr    error
	writeErr    error
}

func NewEncryptWriter(w io.Writer, password []byte, params KDFParams) (io.WriteCloser, error) {
	if len(password) == 0 {
		return nil, ErrEmptyPassword
	}
	if err := validateHeaderParams(KDFArgon2id, params.Time, params.MemoryKiB, params.Threads, params.ChunkSize); err != nil {
		return nil, err
	}
	h := Header{
		Version:      FormatVersion,
		KDF:          KDFArgon2id,
		ArgonTime:    params.Time,
		ArgonMemKiB:  params.MemoryKiB,
		ArgonThreads: params.Threads,
		ChunkSize:    params.ChunkSize,
	}
	if _, err := io.ReadFull(rand.Reader, h.Salt[:]); err != nil {
		return nil, fmt.Errorf("generating salt: %w", err)
	}
	if _, err := io.ReadFull(rand.Reader, h.BaseNonce[:]); err != nil {
		return nil, fmt.Errorf("generating base nonce: %w", err)
	}
	headerBytes := encodeHeader(h)
	aead, err := deriveAEAD(password, h)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(headerBytes[:]); err != nil {
		return nil, err
	}
	return &encryptWriter{
		w:           w,
		header:      h,
		headerBytes: headerBytes,
		aead:        aead,
		buf:         make([]byte, 0, h.ChunkSize),
		cipherBuf:   make([]byte, 0, FrameHeaderSize+int(h.ChunkSize)+GCMTagSize),
	}, nil
}

func (ew *encryptWriter) fail(err error) error {
	if ew.writeErr == nil {
		ew.writeErr = err
	}
	clear(ew.buf)
	ew.buf = ew.buf[:0]
	clear(ew.cipherBuf)
	ew.cipherBuf = ew.cipherBuf[:0]
	return ew.writeErr
}

func (ew *encryptWriter) flushChunk(flags uint8) error {
	if ew.writeErr != nil {
		return ew.writeErr
	}
	if flags == FlagData {
		if len(ew.buf) == 0 {
			return ew.fail(ErrInvalidHeader)
		}
		if ew.chunkIndex == math.MaxUint64 {
			return ew.fail(errors.New("chunk index overflow"))
		}
	}
	plainLen := uint32(len(ew.buf))
	nonce := buildChunkNonce(ew.header.BaseNonce, ew.chunkIndex)
	aad := buildChunkAAD(ew.headerBytes, ew.chunkIndex, flags, plainLen)

	ew.cipherBuf = ew.cipherBuf[:FrameHeaderSize]
	binary.BigEndian.PutUint64(ew.cipherBuf[0:8], ew.chunkIndex)
	ew.cipherBuf[8] = flags
	binary.BigEndian.PutUint32(ew.cipherBuf[9:13], plainLen)
	ew.cipherBuf = ew.aead.Seal(ew.cipherBuf, nonce[:], ew.buf, aad[:])

	if _, err := ew.w.Write(ew.cipherBuf); err != nil {
		return ew.fail(err)
	}
	clear(ew.buf)
	ew.buf = ew.buf[:0]
	if flags == FlagData {
		ew.chunkIndex++
	}
	return nil
}

func (ew *encryptWriter) Write(p []byte) (int, error) {
	if ew.writeErr != nil {
		return 0, ew.writeErr
	}
	if ew.closed {
		return 0, errors.New("encrypt writer already closed")
	}
	written := 0
	chunkCap := int(ew.header.ChunkSize)
	for len(p) > 0 {
		if len(ew.buf) == chunkCap {
			if err := ew.flushChunk(FlagData); err != nil {
				return written, err
			}
		}
		space := chunkCap - len(ew.buf)
		take := len(p)
		if take > space {
			take = space
		}
		ew.buf = append(ew.buf, p[:take]...)
		p = p[take:]
		written += take
	}
	return written, nil
}

func (ew *encryptWriter) Close() error {
	if ew.closed {
		return ew.closeErr
	}
	ew.closed = true
	if ew.writeErr != nil {
		clear(ew.buf)
		ew.buf = nil
		clear(ew.cipherBuf)
		ew.cipherBuf = nil
		ew.closeErr = ew.writeErr
		return ew.closeErr
	}
	ew.closeErr = ew.flushChunk(FlagFinal)
	clear(ew.buf)
	ew.buf = nil
	clear(ew.cipherBuf)
	ew.cipherBuf = nil
	return ew.closeErr
}

type decryptReader struct {
	r             io.Reader
	header        Header
	headerBytes   [HeaderSize]byte
	aead          cipher.AEAD
	expectedIndex uint64
	plain         []byte
	plainBuf      []byte
	cipherBuf     []byte
	done          bool
	err           error
}

func NewDecryptReader(r io.Reader, password []byte) (io.Reader, Header, error) {
	if len(password) == 0 {
		return nil, Header{}, ErrEmptyPassword
	}
	var headerBytes [HeaderSize]byte
	if _, err := io.ReadFull(r, headerBytes[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, Header{}, ErrTruncatedStream
		}
		return nil, Header{}, err
	}
	h, err := decodeHeader(headerBytes)
	if err != nil {
		return nil, Header{}, err
	}
	aead, err := deriveAEAD(password, h)
	if err != nil {
		return nil, Header{}, err
	}
	return &decryptReader{
		r:           r,
		header:      h,
		headerBytes: headerBytes,
		aead:        aead,
	}, h, nil
}

func (dr *decryptReader) Read(p []byte) (int, error) {
	if dr.err != nil {
		return 0, dr.err
	}
	for {
		if len(dr.plain) > 0 {
			n := copy(p, dr.plain)
			dr.plain = dr.plain[n:]
			return n, nil
		}
		if dr.done {
			return 0, io.EOF
		}

		var frameHdr [FrameHeaderSize]byte
		if _, err := io.ReadFull(dr.r, frameHdr[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				dr.err = ErrTruncatedStream
				return 0, dr.err
			}
			dr.err = err
			return 0, dr.err
		}

		chunkIndex := binary.BigEndian.Uint64(frameHdr[0:8])
		flags := frameHdr[8]
		plainLen := binary.BigEndian.Uint32(frameHdr[9:13])

		if flags != FlagData && flags != FlagFinal {
			dr.err = fmt.Errorf("%w: unknown chunk flags 0x%02x", ErrInvalidHeader, flags)
			return 0, dr.err
		}
		if flags == FlagData && plainLen == 0 {
			dr.err = fmt.Errorf("%w: empty non-final chunk", ErrInvalidHeader)
			return 0, dr.err
		}
		if flags == FlagData && chunkIndex == math.MaxUint64 {
			dr.err = fmt.Errorf("%w: non-final chunk index overflow", ErrInvalidHeader)
			return 0, dr.err
		}
		if plainLen > dr.header.ChunkSize {
			dr.err = fmt.Errorf("%w: frame length %d > %d", ErrChunkTooLarge, plainLen, dr.header.ChunkSize)
			return 0, dr.err
		}
		if chunkIndex != dr.expectedIndex {
			dr.err = ErrAuthFailed
			return 0, dr.err
		}

		cipherLen := int(plainLen) + GCMTagSize
		if cap(dr.cipherBuf) < cipherLen {
			dr.cipherBuf = make([]byte, cipherLen)
		} else {
			dr.cipherBuf = dr.cipherBuf[:cipherLen]
		}
		if _, err := io.ReadFull(dr.r, dr.cipherBuf); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				dr.err = ErrTruncatedStream
				return 0, dr.err
			}
			dr.err = err
			return 0, dr.err
		}

		nonce := buildChunkNonce(dr.header.BaseNonce, chunkIndex)
		aad := buildChunkAAD(dr.headerBytes, chunkIndex, flags, plainLen)
		plain, err := dr.aead.Open(dr.plainBuf[:0], nonce[:], dr.cipherBuf, aad[:])
		if err != nil {
			dr.err = ErrAuthFailed
			return 0, dr.err
		}
		dr.plainBuf = plain
		dr.plain = plain

		if flags == FlagFinal {
			var trail [1]byte
			n, tErr := io.ReadFull(dr.r, trail[:])
			if n > 0 {
				dr.err = ErrTrailingData
				return 0, dr.err
			}
			if tErr != nil && !errors.Is(tErr, io.EOF) {
				dr.err = tErr
				return 0, dr.err
			}
			dr.done = true
			if len(dr.plain) == 0 {
				return 0, io.EOF
			}
		} else {
			dr.expectedIndex++
		}
	}
}
