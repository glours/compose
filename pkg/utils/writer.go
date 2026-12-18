/*
   Copyright 2020 Docker Compose CLI authors

   Licensed under the Apache License, Version 2.0 (the "License");
   you may not use this file except in compliance with the License.
   You may obtain a copy of the License at

       http://www.apache.org/licenses/LICENSE-2.0

   Unless required by applicable law or agreed to in writing, software
   distributed under the License is distributed on an "AS IS" BASIS,
   WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
   See the License for the specific language governing permissions and
   limitations under the License.
*/

package utils

import (
	"bytes"
	"io"
)

// GetWriter creates an io.Writer that will actually split by line and format by LogConsumer
func GetWriter(consumer func(string)) io.WriteCloser {
	return &splitWriter{
		buffer:   bytes.Buffer{},
		consumer: consumer,
	}
}

type splitWriter struct {
	buffer   bytes.Buffer
	consumer func(string)
}

// maxLineSize bounds the bytes held for a line without a newline, such as a
// progress bar redrawn with '\r'. A longer line is passed on in chunks of this
// size. It is the default line limit of bufio.Scanner (bufio.MaxScanTokenSize).
const maxLineSize = 64 * 1024

// Write implements io.Writer. joins all input, splits on the separator and yields each chunk.
// The buffer only ever holds a partial line, so each byte is searched once.
func (s *splitWriter) Write(b []byte) (int, error) {
	n := len(b)
	for len(b) > 0 {
		room := maxLineSize - s.buffer.Len()
		i := bytes.IndexByte(b, '\n')
		switch {
		case i >= 0 && i <= room: // the line ends within the limit
			s.buffer.Write(b[:i])
			b = b[i+1:]
		case i < 0 && len(b) <= room: // no line end yet
			s.buffer.Write(b)
			return n, nil
		default: // the line reaches the limit
			s.buffer.Write(b[:room])
			b = b[room:]
		}
		s.flush()
	}
	return n, nil
}

func (s *splitWriter) flush() {
	s.consumer(s.buffer.String())
	s.buffer.Reset()
}

func (s *splitWriter) Close() error {
	if s.buffer.Len() > 0 {
		s.flush()
	}
	return nil
}
