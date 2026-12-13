package ui

import (
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// hiss's colours are picked for dark terminals. Most are the terminal's own
// ANSI colours, which a light theme already adapts; the ones below are not,
// and are hard to read on a light background, so they have light variants.

var previewBackground = color.NewRGBColor(0x20, 0x2a, 0x32)

// UseLightTheme switches to colours for a light terminal background. Call
// it before drawing.
func UseLightTheme() {
	previewBackground = color.NewRGBColor(0xeb, 0xf2, 0xfa)
	styleSel = tcell.StyleDefault.Background(tcell.NewRGBColor(0xc6, 0xdb, 0xf7))
	styleMatch = tcell.StyleDefault.Background(tcell.NewRGBColor(0xff, 0xe0, 0x8a)).Foreground(color.Black)
	styleMenu = tcell.StyleDefault.Background(tcell.NewRGBColor(0xe4, 0xe4, 0xe4)).Foreground(color.Black)
	styleMenuKey = styleMenu.Bold(true).Foreground(tcell.NewRGBColor(0x1d, 0x4e, 0xd8))
	styleYourNote = tcell.StyleDefault.Foreground(tcell.NewRGBColor(0x9a, 0x67, 0x00))
	styleWarning = styleYourNote // terminal yellow is unreadable on white
}

// LightBackground reports whether the terminal has a light background.
// HISS_THEME=light or dark decides if set; otherwise the terminal is asked
// for its background colour. Terminals that don't say count as dark.
// It must run before the screen takes over the terminal.
func LightBackground() bool {
	switch os.Getenv("HISS_THEME") {
	case "light":
		return true
	case "dark":
		return false
	}
	light, _ := isLight(queryBackground(100 * time.Millisecond))
	return light
}

var (
	osc11 = regexp.MustCompile(`\x1b\]11;rgb:([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})/([0-9a-fA-F]{1,4})(?:\a|\x1b\\)`)
	da1   = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
)

// queryBackground asks the terminal for its background colour (OSC 11) and
// returns what it sent back. It follows with a device attributes query,
// so a terminal that only answers the second query can still return early.
func queryBackground(timeout time.Duration) []byte {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil
	}
	defer tty.Close()
	fd := int(tty.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return nil
	}
	defer term.Restore(fd, state)

	query := []byte("\x1b]11;?\x1b\\\x1b[c")
	if n, err := unix.Write(fd, query); err != nil || n != len(query) {
		return nil
	}
	deadline := time.Now().Add(timeout)
	var got []byte
	var buf [256]byte
	// The controlling terminal device does not support polling on macOS.
	for len(got) < 4096 && time.Now().Before(deadline) {
		n, err := unix.Read(fd, buf[:])
		if err == unix.EINTR {
			continue
		}
		if err == unix.EAGAIN {
			time.Sleep(min(5*time.Millisecond, time.Until(deadline)))
			continue
		}
		if err != nil || n == 0 {
			break
		}
		got = append(got, buf[:n]...)
		if da1.Match(got) {
			break
		}
	}
	return got
}

// isLight reads an OSC 11 reply and reports whether the colour is light.
func isLight(reply []byte) (light, ok bool) {
	m := osc11.FindSubmatch(reply)
	if m == nil {
		return false, false
	}
	var c [3]float64
	for i, hex := range m[1:] {
		v, _ := strconv.ParseUint(string(hex), 16, 16)
		c[i] = float64(v) / float64(uint64(1)<<(4*len(hex))-1) // 1 to 4 hex digits per channel
	}
	return 0.2126*c[0]+0.7152*c[1]+0.0722*c[2] > 0.5, true
}
