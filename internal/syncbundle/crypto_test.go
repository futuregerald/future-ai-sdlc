package syncbundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
)

func testKDFParams(chunkSize uint32) KDFParams {
	return KDFParams{
		Time:      1,
		MemoryKiB: 64,
		Threads:   1,
		ChunkSize: chunkSize,
	}
}

func encryptToBytes(t *testing.T, plaintext, password []byte, params KDFParams) []byte {
	t.Helper()
	var buf bytes.Buffer
	ew, err := NewEncryptWriter(&buf, password, params)
	if err != nil {
		t.Fatalf("NewEncryptWriter error: %v", err)
	}
	if len(plaintext) > 0 {
		if _, err := ew.Write(plaintext); err != nil {
			t.Fatalf("Write error: %v", err)
		}
	}
	if err := ew.Close(); err != nil {
		t.Fatalf("Close error: %v", err)
	}
	if err := ew.Close(); err != nil {
		t.Fatalf("second Close must be idempotent, got: %v", err)
	}
	return buf.Bytes()
}

func decryptFromBytes(ciphertext, password []byte) ([]byte, Header, error) {
	dr, hdr, err := NewDecryptReader(bytes.NewReader(ciphertext), password)
	if err != nil {
		return nil, Header{}, err
	}
	plain, err := io.ReadAll(dr)
	return plain, hdr, err
}

func TestCryptoRoundTrips(t *testing.T) {
	password := []byte("correct-horse-battery-staple")
	chunkSize := uint32(1024)
	params := testKDFParams(chunkSize)

	cases := []struct {
		name string
		data []byte
	}{
		{name: "empty", data: nil},
		{name: "one_byte", data: []byte("A")},
		{name: "exact_single_chunk", data: bytes.Repeat([]byte("x"), int(chunkSize))},
		{name: "exact_two_chunks", data: bytes.Repeat([]byte("y"), int(2*chunkSize))},
		{name: "multi_chunk_partial", data: bytes.Repeat([]byte("0123456789abcdef"), 200)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ct := encryptToBytes(t, tc.data, password, params)
			got, hdr, err := decryptFromBytes(ct, password)
			if err != nil {
				t.Fatalf("decrypt error: %v", err)
			}
			if hdr.Version != FormatVersion || hdr.KDF != KDFArgon2id || hdr.ChunkSize != chunkSize {
				t.Fatalf("unexpected header: %+v", hdr)
			}
			if !bytes.Equal(got, tc.data) {
				t.Fatalf("plaintext mismatch: got %d bytes, want %d bytes", len(got), len(tc.data))
			}
		})
	}
}

func TestCryptoWriteAfterCloseAndDoubleClose(t *testing.T) {
	var buf bytes.Buffer
	ew, err := NewEncryptWriter(&buf, []byte("pw"), testKDFParams(1024))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ew.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := ew.Close(); err != nil {
		t.Fatal(err)
	}
	if err := ew.Close(); err != nil {
		t.Fatalf("double close failed: %v", err)
	}
	if _, err := ew.Write([]byte("more")); err == nil {
		t.Fatalf("expected error on write after close")
	}
	got, _, err := decryptFromBytes(buf.Bytes(), []byte("pw"))
	if err != nil {
		t.Fatalf("decrypt error after double close: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("got %q, want hello", string(got))
	}
}

func TestCrypto50MiBBoundedMemoryStream(t *testing.T) {
	const totalBytes = 50 * 1024 * 1024
	password := []byte("stream-secret")
	params := testKDFParams(DefaultChunkSize)

	pr, pw := io.Pipe()
	srcHash := sha256.New()
	writeErrCh := make(chan error, 1)

	go func() {
		ew, err := NewEncryptWriter(pw, password, params)
		if err != nil {
			_ = pw.CloseWithError(err)
			writeErrCh <- err
			return
		}
		block := bytes.Repeat([]byte("abcdefgh12345678"), 4096)
		remaining := totalBytes
		for remaining > 0 {
			n := len(block)
			if n > remaining {
				n = remaining
			}
			_, _ = srcHash.Write(block[:n])
			if _, err := ew.Write(block[:n]); err != nil {
				_ = pw.CloseWithError(err)
				writeErrCh <- err
				return
			}
			remaining -= n
		}
		if err := ew.Close(); err != nil {
			_ = pw.CloseWithError(err)
			writeErrCh <- err
			return
		}
		_ = pw.Close()
		writeErrCh <- nil
	}()

	dr, _, err := NewDecryptReader(pr, password)
	if err != nil {
		t.Fatalf("NewDecryptReader error: %v", err)
	}
	dstHash := sha256.New()
	copied, err := io.Copy(dstHash, dr)
	if err != nil {
		t.Fatalf("stream decrypt copy error: %v", err)
	}
	if wErr := <-writeErrCh; wErr != nil {
		t.Fatalf("stream encrypt error: %v", wErr)
	}
	if copied != totalBytes {
		t.Fatalf("copied %d bytes, want %d", copied, totalBytes)
	}
	if !bytes.Equal(srcHash.Sum(nil), dstHash.Sum(nil)) {
		t.Fatalf("50 MiB stream SHA-256 mismatch")
	}
}

func TestCryptoTamperTruncationTrailingAndReorder(t *testing.T) {
	password := []byte("super-secret")
	params := testKDFParams(1024)
	plain := bytes.Repeat([]byte("payload-block-"), 200)
	ct := encryptToBytes(t, plain, password, params)

	if _, _, err := decryptFromBytes(ct, []byte("wrong-password")); !errors.Is(err, ErrAuthFailed) {
		t.Errorf("wrong password error = %v, want ErrAuthFailed", err)
	}

	flipBit := func(in []byte, pos int) []byte {
		out := append([]byte(nil), in...)
		out[pos] ^= 0x01
		return out
	}

	if _, _, err := decryptFromBytes(flipBit(ct, 0), password); !errors.Is(err, ErrInvalidMagic) {
		t.Errorf("magic flip error = %v, want ErrInvalidMagic", err)
	}
	if _, _, err := decryptFromBytes(flipBit(ct, 9), password); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("version flip error = %v, want ErrUnsupportedVersion", err)
	}
	if _, _, err := decryptFromBytes(flipBit(ct, 10), password); !errors.Is(err, ErrUnsupportedKDF) {
		t.Errorf("kdf flip error = %v, want ErrUnsupportedKDF", err)
	}
	if _, _, err := decryptFromBytes(flipBit(ct, 25), password); !errors.Is(err, ErrAuthFailed) {
		t.Errorf("salt flip error = %v, want ErrAuthFailed", err)
	}
	if _, _, err := decryptFromBytes(flipBit(ct, 55), password); !errors.Is(err, ErrAuthFailed) {
		t.Errorf("nonce flip error = %v, want ErrAuthFailed", err)
	}
	if _, _, err := decryptFromBytes(flipBit(ct, HeaderSize+FrameHeaderSize+5), password); !errors.Is(err, ErrAuthFailed) {
		t.Errorf("ciphertext flip error = %v, want ErrAuthFailed", err)
	}
	if _, _, err := decryptFromBytes(flipBit(ct, len(ct)-1), password); !errors.Is(err, ErrAuthFailed) {
		t.Errorf("tag flip error = %v, want ErrAuthFailed", err)
	}

	if _, _, err := decryptFromBytes(ct[:10], password); !errors.Is(err, ErrTruncatedStream) {
		t.Errorf("truncated header error = %v, want ErrTruncatedStream", err)
	}
	if _, _, err := decryptFromBytes(ct[:HeaderSize], password); !errors.Is(err, ErrTruncatedStream) {
		t.Errorf("header-only stream error = %v, want ErrTruncatedStream", err)
	}
	chunk0End := HeaderSize + FrameHeaderSize + 1024 + GCMTagSize
	if _, _, err := decryptFromBytes(ct[:chunk0End], password); !errors.Is(err, ErrTruncatedStream) {
		t.Errorf("missing final chunk error = %v, want ErrTruncatedStream", err)
	}
	if _, _, err := decryptFromBytes(ct[:len(ct)-5], password); !errors.Is(err, ErrTruncatedStream) {
		t.Errorf("truncated tag error = %v, want ErrTruncatedStream", err)
	}

	withTrailing := append(append([]byte(nil), ct...), 0x42)
	if _, _, err := decryptFromBytes(withTrailing, password); !errors.Is(err, ErrTrailingData) {
		t.Errorf("trailing byte error = %v, want ErrTrailingData", err)
	}

	chunk1Start := chunk0End
	chunk1End := chunk1Start + FrameHeaderSize + 1024 + GCMTagSize
	reordered := make([]byte, 0, len(ct))
	reordered = append(reordered, ct[:HeaderSize]...)
	reordered = append(reordered, ct[chunk1Start:chunk1End]...)
	reordered = append(reordered, ct[HeaderSize:chunk0End]...)
	reordered = append(reordered, ct[chunk1End:]...)
	if _, _, err := decryptFromBytes(reordered, password); !errors.Is(err, ErrAuthFailed) {
		t.Errorf("reordered chunks error = %v, want ErrAuthFailed", err)
	}
}

func TestCryptoFrameAndHeaderValidation(t *testing.T) {
	password := []byte("pw")
	if _, err := NewEncryptWriter(io.Discard, nil, DefaultKDFParams()); !errors.Is(err, ErrEmptyPassword) {
		t.Errorf("empty password encrypt = %v, want ErrEmptyPassword", err)
	}
	if _, _, err := NewDecryptReader(bytes.NewReader(nil), nil); !errors.Is(err, ErrEmptyPassword) {
		t.Errorf("empty password decrypt = %v, want ErrEmptyPassword", err)
	}

	badParams := []struct {
		name string
		p    KDFParams
		want error
	}{
		{"time_zero", KDFParams{Time: 0, MemoryKiB: 64, Threads: 1, ChunkSize: 1024}, ErrInvalidHeader},
		{"time_high", KDFParams{Time: 33, MemoryKiB: 64, Threads: 1, ChunkSize: 1024}, ErrInvalidHeader},
		{"threads_zero", KDFParams{Time: 1, MemoryKiB: 64, Threads: 0, ChunkSize: 1024}, ErrInvalidHeader},
		{"threads_high", KDFParams{Time: 1, MemoryKiB: 512, Threads: 33, ChunkSize: 1024}, ErrInvalidHeader},
		{"mem_low", KDFParams{Time: 1, MemoryKiB: 32, Threads: 1, ChunkSize: 1024}, ErrInvalidHeader},
		{"mem_below_lanes", KDFParams{Time: 1, MemoryKiB: 64, Threads: 16, ChunkSize: 1024}, ErrInvalidHeader},
		{"mem_high", KDFParams{Time: 1, MemoryKiB: MaxArgonMemKiB + 1, Threads: 1, ChunkSize: 1024}, ErrInvalidHeader},
		{"chunk_low", KDFParams{Time: 1, MemoryKiB: 64, Threads: 1, ChunkSize: 512}, ErrInvalidHeader},
		{"chunk_high", KDFParams{Time: 1, MemoryKiB: 64, Threads: 1, ChunkSize: MaxChunkSize + 1}, ErrChunkTooLarge},
	}

	for _, tc := range badParams {
		t.Run("encrypt_"+tc.name, func(t *testing.T) {
			if _, err := NewEncryptWriter(io.Discard, password, tc.p); !errors.Is(err, tc.want) {
				t.Errorf("NewEncryptWriter(%s) = %v, want %v", tc.name, err, tc.want)
			}
		})
		t.Run("decrypt_"+tc.name, func(t *testing.T) {
			rawHdr := encodeHeader(Header{
				Version:      FormatVersion,
				KDF:          KDFArgon2id,
				ArgonTime:    tc.p.Time,
				ArgonMemKiB:  tc.p.MemoryKiB,
				ArgonThreads: tc.p.Threads,
				ChunkSize:    tc.p.ChunkSize,
			})
			if _, _, err := NewDecryptReader(bytes.NewReader(rawHdr[:]), password); !errors.Is(err, tc.want) {
				t.Errorf("NewDecryptReader(%s) = %v, want %v", tc.name, err, tc.want)
			}
		})
	}

	validHdr := encodeHeader(Header{
		Version:      FormatVersion,
		KDF:          KDFArgon2id,
		ArgonTime:    1,
		ArgonMemKiB:  64,
		ArgonThreads: 1,
		ChunkSize:    1024,
	})

	craftFrame := func(idx uint64, flags uint8, plainLen uint32) []byte {
		out := make([]byte, HeaderSize+FrameHeaderSize+GCMTagSize)
		copy(out[:HeaderSize], validHdr[:])
		binary.BigEndian.PutUint64(out[HeaderSize:HeaderSize+8], idx)
		out[HeaderSize+8] = flags
		binary.BigEndian.PutUint32(out[HeaderSize+9:HeaderSize+13], plainLen)
		return out
	}

	if _, _, err := decryptFromBytes(craftFrame(0, 0x02, 10), password); !errors.Is(err, ErrInvalidHeader) {
		t.Errorf("invalid flags error = %v, want ErrInvalidHeader", err)
	}
	if _, _, err := decryptFromBytes(craftFrame(0, FlagData, 0), password); !errors.Is(err, ErrInvalidHeader) {
		t.Errorf("empty non-final chunk error = %v, want ErrInvalidHeader", err)
	}
	if _, _, err := decryptFromBytes(craftFrame(math.MaxUint64, FlagData, 10), password); !errors.Is(err, ErrInvalidHeader) {
		t.Errorf("maxuint64 non-final chunk error = %v, want ErrInvalidHeader", err)
	}
	if _, _, err := decryptFromBytes(craftFrame(0, FlagFinal, 2048), password); !errors.Is(err, ErrChunkTooLarge) {
		t.Errorf("oversized frame error = %v, want ErrChunkTooLarge", err)
	}
}

type failAfterNthWriter struct {
	failAt int
	calls  int
	err    error
}

func (w *failAfterNthWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls >= w.failAt {
		return 0, w.err
	}
	return len(p), nil
}

func TestCryptoEncryptWriterLatchesWriteErrorWithoutResealing(t *testing.T) {
	sentinel := errors.New("disk full")
	fw := &failAfterNthWriter{failAt: 2, err: sentinel}
	ew, err := NewEncryptWriter(fw, []byte("pw"), testKDFParams(1024))
	if err != nil {
		t.Fatalf("NewEncryptWriter error: %v", err)
	}
	chunk := bytes.Repeat([]byte("A"), 1024)
	if _, err := ew.Write(chunk); err != nil {
		t.Fatalf("first buffered Write should succeed: %v", err)
	}
	if _, err := ew.Write([]byte("B")); !errors.Is(err, sentinel) {
		t.Fatalf("flush Write error = %v, want %v", err, sentinel)
	}
	callsAfterFail := fw.calls
	if _, err := ew.Write([]byte("C")); !errors.Is(err, sentinel) {
		t.Fatalf("subsequent Write error = %v, want %v", err, sentinel)
	}
	if err := ew.Close(); !errors.Is(err, sentinel) {
		t.Fatalf("Close after write failure = %v, want %v", err, sentinel)
	}
	if err := ew.Close(); !errors.Is(err, sentinel) {
		t.Fatalf("second Close after write failure = %v, want %v", err, sentinel)
	}
	if fw.calls != callsAfterFail {
		t.Fatalf("underlying writer called %d times after failure (was %d); must not re-seal or write again", fw.calls, callsAfterFail)
	}
}
