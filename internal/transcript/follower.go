// Copyright 2026-2027 ALDG Advisory B.V.
// SPDX-License-Identifier: Apache-2.0

package transcript

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
)

// maxLine is the longest line read. A longer line (a large tool result, say) holds nothing the
// summary needs and is skipped without being kept in memory.
const maxLine = 16 << 20

// Follower reads a transcript as it grows: each Update reads only the lines added since the last
// one. When the file is replaced or shrinks, it starts again from the top.
type Follower struct {
	path        string
	file        os.FileInfo
	offset      int64
	partial     []byte // the start of a line not yet ended
	skipping    bool   // inside a line longer than maxLine
	accumulator Accumulator
}

// NewFollower follows the transcript at path. Nothing is read until Update.
func NewFollower(path string) *Follower {
	return &Follower{path: path}
}

// Update reads the lines added since the last call and returns the summary of the whole
// transcript.
func (follower *Follower) Update() (Summary, error) {
	file, err := os.Open(follower.path)
	if err != nil {
		return follower.accumulator.Summary(), fmt.Errorf("open transcript: %w", err)
	}
	defer func() { _ = file.Close() }() // read-only: closing cannot lose data
	info, err := file.Stat()
	if err != nil {
		return follower.accumulator.Summary(), fmt.Errorf("read transcript: %w", err)
	}
	if follower.file == nil || !os.SameFile(follower.file, info) || info.Size() < follower.offset {
		*follower = Follower{path: follower.path}
	}
	follower.file = info
	if _, err := file.Seek(follower.offset, io.SeekStart); err != nil {
		return follower.accumulator.Summary(), fmt.Errorf("read transcript: %w", err)
	}
	if err := follower.read(bufio.NewReaderSize(file, 64<<10)); err != nil {
		return follower.accumulator.Summary(), fmt.Errorf("read transcript: %w", err)
	}
	return follower.accumulator.Summary(), nil
}

// read feeds every complete line from reader to the accumulator, and keeps the start of an
// unfinished last line for the next call.
func (follower *Follower) read(reader *bufio.Reader) error {
	for {
		chunk, err := reader.ReadSlice('\n')
		follower.offset += int64(len(chunk))
		ended := err == nil
		switch {
		case follower.skipping:
			follower.skipping = !ended
		case len(follower.partial)+len(chunk) > maxLine:
			follower.partial = follower.partial[:0]
			follower.skipping = !ended
		default:
			follower.partial = append(follower.partial, chunk...)
			if ended {
				follower.accumulator.Add(follower.partial)
				follower.partial = follower.partial[:0]
			}
		}
		switch {
		case err == nil, errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return nil
		default:
			return err
		}
	}
}
