package main

import (
	"bytes"
	"os"
)

const (
	serviceLogMaxBytes  = 2 << 20
	serviceLogMaxEvents = 500
)

func readServiceLog(path string) ([]serviceLogEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	// Include the preceding byte so a record starting exactly at the limit survives.
	offset := max(0, info.Size()-serviceLogMaxBytes-1)
	data := make([]byte, info.Size()-offset)
	if _, err := f.ReadAt(data, offset); err != nil {
		return nil, err
	}
	if info.Size() > serviceLogMaxBytes {
		_, data, _ = bytes.Cut(data, []byte{'\n'})
	}
	var events []serviceLogEvent
	for len(data) > 0 && len(events) < serviceLogMaxEvents {
		start := bytes.LastIndexByte(data, '\n') + 1
		if line := bytes.TrimSpace(data[start:]); len(line) > 0 {
			events = append(events, parseServiceEvent(line))
		}
		data = data[:max(0, start-1)]
	}
	return events, nil
}
