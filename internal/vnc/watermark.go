package vnc

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"runtime"
	"sync"
	"time"
)

// Linux has no console-agent PID check on its loopback socket. A per-process
// token passed to the child keeps other local users from supplying labels.
var watermarkToken = sync.OnceValue(func() string { return rand.Text()[:26] })

// Watermark is one desktop's rendered text and layout. The zero value removes it.
type Watermark struct {
	Text, Position        string
	Opacity, FontSize     byte
	RGB                   uint32
	Width, Height, Rotate uint16
}

// The private header follows the optional confirmation byte. Updates use a
// separate short-lived connection, never the active viewer's RFB byte stream.
func writeWatermark(dest io.Writer, op byte, key string, w Watermark) error {
	if len(key) != 26 {
		return errors.New("invalid watermark session")
	}
	if len(w.Text) > 2048 || len(w.Position) > 12 || w.Opacity > 100 || w.FontSize > 100 || w.RGB > 0xffffff ||
		(w.Opacity == 0) != (w.Text == "") || (w.Opacity == 0) != (w.Position == "") {
		return errors.New("invalid desktop watermark")
	}
	var buf []byte
	if runtime.GOOS == "linux" {
		buf = append(buf, watermarkToken()...)
	}
	// Keep the original preamble for default, disabled and Core watermarks.
	styled := w.Opacity != 0 && w.Position != "core" && (w.RGB != 0xffffff || w.FontSize != 0)
	if styled {
		op |= 0x80
	}
	buf = append(buf, 'W', 'M', op, w.Opacity, byte(len(w.Position)))
	buf = binary.BigEndian.AppendUint16(buf, uint16(len(w.Text)))
	buf = append(buf, key...)
	buf = append(buf, w.Position...)
	if styled || w.Position == "core" {
		buf = append(buf, byte(w.RGB>>16), byte(w.RGB>>8), byte(w.RGB), w.FontSize)
	}
	if w.Position == "core" {
		buf = binary.BigEndian.AppendUint16(buf, w.Width)
		buf = binary.BigEndian.AppendUint16(buf, w.Height)
		buf = binary.BigEndian.AppendUint16(buf, w.Rotate)
	}
	buf = append(buf, w.Text...)
	_, err := dest.Write(buf)
	return err
}

func (d Desktop) StartWatermark(key string, w Watermark) error {
	return writeWatermark(d.TCPConn, 1, key, w)
}

func (d Desktop) UpdateWatermark(key string, w Watermark) error {
	if err := d.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return err
	}
	if err := writeWatermark(d.TCPConn, 2, key, w); err != nil {
		return err
	}
	// LibVNCServer sends its 12-byte greeting before the new-client hook.
	var reply [13]byte
	if _, err := io.ReadFull(d.TCPConn, reply[:]); err != nil {
		return err
	}
	if string(reply[:4]) != "RFB " || reply[12] != 'Y' {
		return errors.New("desktop did not apply watermark")
	}
	return nil
}
