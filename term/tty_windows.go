//go:build windows

package term

import (
	"errors"
	"os"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

type platformTTY struct {
	in  *os.File
	out *os.File

	mu           sync.Mutex
	rawActive    bool
	savedInMode  uint32
	savedOutMode uint32
}

func newPlatformTTY(in, out *os.File) *platformTTY {
	return &platformTTY{in: in, out: out}
}

func (p *platformTTY) isTTY() bool {
	if p == nil || p.in == nil || p.out == nil {
		return false
	}
	var inMode, outMode uint32
	if err := windows.GetConsoleMode(windows.Handle(p.in.Fd()), &inMode); err != nil {
		return false
	}
	if err := windows.GetConsoleMode(windows.Handle(p.out.Fd()), &outMode); err != nil {
		return false
	}
	return true
}

func (p *platformTTY) enterRaw() error {
	if p == nil || p.in == nil || p.out == nil {
		return nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.rawActive {
		return nil
	}

	inHandle := windows.Handle(p.in.Fd())
	outHandle := windows.Handle(p.out.Fd())

	var inMode, outMode uint32
	if err := windows.GetConsoleMode(inHandle, &inMode); err != nil {
		return nil // Not a console; allow headless/piped usage cleanly.
	}
	if err := windows.GetConsoleMode(outHandle, &outMode); err != nil {
		return nil
	}

	rawIn := inMode
	rawIn &^= windows.ENABLE_ECHO_INPUT |
		windows.ENABLE_LINE_INPUT |
		windows.ENABLE_PROCESSED_INPUT |
		windows.ENABLE_QUICK_EDIT_MODE
	rawIn |= windows.ENABLE_EXTENDED_FLAGS |
		windows.ENABLE_WINDOW_INPUT |
		windows.ENABLE_VIRTUAL_TERMINAL_INPUT

	if err := windows.SetConsoleMode(inHandle, rawIn); err != nil {
		return err
	}

	rawOut := outMode |
		windows.ENABLE_PROCESSED_OUTPUT |
		windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING |
		windows.DISABLE_NEWLINE_AUTO_RETURN

	if err := windows.SetConsoleMode(outHandle, rawOut); err != nil {
		_ = windows.SetConsoleMode(inHandle, inMode)
		return err
	}

	p.savedInMode = inMode
	p.savedOutMode = outMode
	p.rawActive = true
	return nil
}

func (p *platformTTY) restore() error {
	if p == nil || p.in == nil || p.out == nil {
		return nil
	}

	p.mu.Lock()
	if !p.rawActive {
		p.mu.Unlock()
		return nil
	}
	inMode := p.savedInMode
	outMode := p.savedOutMode
	p.rawActive = false
	p.mu.Unlock()

	errIn := windows.SetConsoleMode(windows.Handle(p.in.Fd()), inMode)
	errOut := windows.SetConsoleMode(windows.Handle(p.out.Fd()), outMode)
	return errors.Join(errIn, errOut)
}

func (p *platformTTY) size() (int, int, error) {
	if p == nil || p.out == nil {
		return 0, 0, errors.New("term: no console output handle")
	}
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(p.out.Fd()), &info); err != nil {
		return 0, 0, err
	}
	w := int(info.Window.Right - info.Window.Left + 1)
	h := int(info.Window.Bottom - info.Window.Top + 1)
	if w <= 0 || h <= 0 {
		return 0, 0, errors.New("term: invalid console window dimensions")
	}
	return w, h, nil
}

func (p *platformTTY) watchResize(notify func(ResizeEvent), done <-chan struct{}) {
	if p == nil || notify == nil {
		return
	}
	lastW, lastH, _ := p.size()
	ticker := time.NewTicker(100 * time.Millisecond)

	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				w, h, err := p.size()
				if err == nil && w > 0 && h > 0 && (w != lastW || h != lastH) {
					lastW, lastH = w, h
					notify(ResizeEvent{Width: w, Height: h})
				}
			}
		}
	}()
}
